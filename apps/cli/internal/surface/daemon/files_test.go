package daemon

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// bestOf3 is the shortest of three runs of f, for timing checks on a shared machine.
func bestOf3(f func()) time.Duration {
	best := time.Duration(1 << 62)
	for range 3 {
		start := time.Now()
		f()
		best = min(best, time.Since(start))
	}
	return best
}

// filesTest starts a session in a fresh folder and returns the daemon URL, the session id and the folder.
func filesTest(t *testing.T) (string, string, string) {
	t.Helper()
	t.Setenv("SMITHY_MD", "off")
	dir := t.TempDir()
	_, u, _ := sessionTest(t, func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) { return "ok", nil })
	code, m := post(t, u+"/v1/sessions", `{"agent":"claude","dir":"`+dir+`"}`)
	if code != 201 && code != 200 {
		t.Fatalf("start: %d %v", code, m)
	}
	real, _ := filepath.EvalSymlinks(dir)
	return u, m["id"].(string), real
}

func getJSONAt(t *testing.T, u string, v any) int {
	t.Helper()
	res := do(t, "GET", u, "", auth)
	defer res.Body.Close()
	if v != nil && res.StatusCode == 200 {
		if err := json.NewDecoder(res.Body).Decode(v); err != nil {
			t.Fatal(err)
		}
	}
	return res.StatusCode
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFilesListsOneLevel(t *testing.T) {
	u, id, dir := filesTest(t)
	write(t, filepath.Join(dir, "b.txt"), "b")
	write(t, filepath.Join(dir, "a", "deep", "x.go"), "package x")
	write(t, filepath.Join(dir, ".git", "HEAD"), "ref")
	var l FileList
	if c := getJSONAt(t, u+"/v1/sessions/"+id+"/files", &l); c != 200 {
		t.Fatalf("code %d", c)
	}
	if len(l.Entries) != 2 || l.Entries[0].Name != "a" || !l.Entries[0].Dir || l.Entries[1].Name != "b.txt" || l.Entries[1].Size != 1 {
		t.Fatalf("root: %+v", l.Entries)
	}
	if c := getJSONAt(t, u+"/v1/sessions/"+id+"/files?path=a", &l); c != 200 || len(l.Entries) != 1 || l.Entries[0].Name != "deep" {
		t.Fatalf("a: %d %+v", c, l.Entries)
	}
	if err := os.Mkdir(filepath.Join(dir, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if c := getJSONAt(t, u+"/v1/sessions/"+id+"/files?path=empty", &l); c != 200 || len(l.Entries) != 0 {
		t.Fatalf("empty: %d %+v", c, l.Entries)
	}
	if c := getJSONAt(t, u+"/v1/sessions/"+id+"/files?path=b.txt", nil); c != 400 {
		t.Fatalf("a file is not a folder: %d", c)
	}
	for i := range 5 {
		write(t, filepath.Join(dir, "wide", strconv.Itoa(i)), "")
	}
	old := MaxDirEntries
	MaxDirEntries = 3
	t.Cleanup(func() { MaxDirEntries = old })
	if getJSONAt(t, u+"/v1/sessions/"+id+"/files?path=wide", &l); len(l.Entries) != 3 || !l.Truncated {
		t.Fatalf("wide: %+v", l)
	}
}

func TestFilesRejectsPathsOutsideTheWorktree(t *testing.T) {
	u, id, dir := filesTest(t)
	outside := t.TempDir()
	write(t, filepath.Join(outside, "secret"), "s")
	if err := os.Symlink(outside, filepath.Join(dir, "out")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret"), filepath.Join(dir, "s")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"..", "../x", "a/../../x", "/etc/passwd", outside, "out", "out/secret", "s", "x\x00y"} {
		for _, ep := range []string{"files", "file", "files/diff"} {
			if c := getJSONAt(t, u+"/v1/sessions/"+id+"/"+ep+"?path="+url.QueryEscape(p), nil); c != 400 && c != 404 {
				t.Errorf("%s %q: code %d, want 400 or 404", ep, p, c)
			}
		}
	}
}

func TestFilesAreReadOnly(t *testing.T) {
	u, id, dir := filesTest(t)
	write(t, filepath.Join(dir, "a.txt"), "a")
	for _, ep := range []string{"files", "file", "files/diff", "files/marks", "files/find"} {
		for _, m := range []string{"POST", "PUT", "PATCH", "DELETE"} {
			res := do(t, m, u+"/v1/sessions/"+id+"/"+ep+"?path=a.txt", "{}", auth)
			res.Body.Close()
			if res.StatusCode != http.StatusMethodNotAllowed && res.StatusCode != 404 {
				t.Errorf("%s %s: %d", m, ep, res.StatusCode)
			}
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "a" {
		t.Fatal("file changed")
	}
}

func TestFileOpensAWindow(t *testing.T) {
	u, id, dir := filesTest(t)
	var b strings.Builder
	for i := range 400_000 {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	write(t, filepath.Join(dir, "big.txt"), b.String())
	write(t, filepath.Join(dir, "small.txt"), "one\ntwo")
	var f FileWindow
	// The window may cost a few times one plain read of the file's lines, which it needs for the
	// total; the 500ms floor holds on an idle machine. -race slows the handler more than the read.
	took := bestOf3(func() {
		if c := getJSONAt(t, u+"/v1/sessions/"+id+"/file?path=big.txt&offset=0&limit=100", &f); c != 200 {
			t.Fatalf("code %d", c)
		}
	})
	scan := bestOf3(func() {
		fh, err := os.Open(filepath.Join(dir, "big.txt"))
		if err != nil {
			t.Fatal(err)
		}
		defer fh.Close()
		br := bufio.NewReaderSize(fh, 64<<10)
		for {
			if _, err := br.ReadSlice('\n'); err != nil && err != bufio.ErrBufferFull {
				break
			}
		}
	})
	if limit := max(500*time.Millisecond, 3*scan) * raceSlowdown; took > limit {
		t.Errorf("big file took %v, over %v (one read of its lines: %v)", took, limit, scan)
	}
	if len(f.Lines) != 100 || f.Lines[99] != "line 99" || f.Total != 400_000 {
		t.Fatalf("window: %d lines, total %d", len(f.Lines), f.Total)
	}
	getJSONAt(t, u+"/v1/sessions/"+id+"/file?path=big.txt&offset=399998&limit=100", &f)
	if len(f.Lines) != 2 || f.Lines[1] != "line 399999" || f.Offset != 399998 {
		t.Fatalf("tail window: %+v", f.Lines)
	}
	getJSONAt(t, u+"/v1/sessions/"+id+"/file?path=small.txt", &f)
	if len(f.Lines) != 2 || f.Lines[1] != "two" || f.Total != 2 {
		t.Fatalf("small: %+v", f)
	}
}

func TestFileBinaryAndOverCapShowANotice(t *testing.T) {
	u, id, dir := filesTest(t)
	write(t, filepath.Join(dir, "bin"), "ab\x00cd")
	var f FileWindow
	getJSONAt(t, u+"/v1/sessions/"+id+"/file?path=bin", &f)
	if !f.Binary || f.Notice == "" || len(f.Lines) != 0 {
		t.Fatalf("binary: %+v", f)
	}
	old := MaxFileBytes
	MaxFileBytes = 10
	t.Cleanup(func() { MaxFileBytes = old })
	write(t, filepath.Join(dir, "big"), strings.Repeat("x", 11))
	getJSONAt(t, u+"/v1/sessions/"+id+"/file?path=big", &f)
	if !f.TooBig || f.Notice == "" || len(f.Lines) != 0 {
		t.Fatalf("too big: %+v", f)
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=t@t", "-c", "user.name=t", "-c", "commit.gpgsign=false"}, args...)...)
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}

func TestFileMarksAndDiff(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	u, id, dir := filesTest(t)
	git(t, dir, "init", "-q")
	write(t, filepath.Join(dir, "m.txt"), "one\n")
	write(t, filepath.Join(dir, "d.txt"), "gone\n")
	write(t, filepath.Join(dir, "r.txt"), "rename me please, a long enough line\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-qm", "init")
	write(t, filepath.Join(dir, "m.txt"), "two\n")
	os.Remove(filepath.Join(dir, "d.txt"))
	write(t, filepath.Join(dir, "sub", "u.txt"), "new\n")
	write(t, filepath.Join(dir, "a.txt"), "added\n")
	git(t, dir, "add", "a.txt")
	git(t, dir, "mv", "r.txt", "r2.txt")
	var m FileMarks
	if c := getJSONAt(t, u+"/v1/sessions/"+id+"/files/marks", &m); c != 200 {
		t.Fatalf("code %d", c)
	}
	want := map[string]string{"m.txt": "M", "d.txt": "D", "sub/u.txt": "U", "a.txt": "A", "r2.txt": "R"}
	for p, w := range want {
		if m.Marks[p] != w {
			t.Errorf("%s: %q, want %q (%v)", p, m.Marks[p], w, m.Marks)
		}
	}
	var d FileDiff
	getJSONAt(t, u+"/v1/sessions/"+id+"/files/diff?path=m.txt", &d)
	if !strings.Contains(d.Diff, "-one") || !strings.Contains(d.Diff, "+two") {
		t.Fatalf("diff: %q", d.Diff)
	}
	getJSONAt(t, u+"/v1/sessions/"+id+"/files/diff?path=sub/u.txt", &d)
	if !strings.Contains(d.Diff, "+new") {
		t.Fatalf("untracked diff: %q", d.Diff)
	}
}

func TestFileHighlightsOrFallsBackToPlain(t *testing.T) {
	u, id, dir := filesTest(t)
	write(t, filepath.Join(dir, "a.go"), "package a\nvar x\n")
	bin := filepath.Join(t.TempDir(), "smithy-md")
	write(t, bin, "#!/bin/sh\ncat >/dev/null\necho '[[[\"k\",\"package\"],[\"\",\" a\"]],[[\"k\",\"var\"],[\"\",\" x\"]]]'\n")
	if err := os.Chmod(bin, 0o755); err != nil { // #nosec G302 -- test helper must be executable
		t.Fatal(err)
	}
	t.Setenv("SMITHY_MD", bin)
	var f FileWindow
	getJSONAt(t, u+"/v1/sessions/"+id+"/file?path=a.go&hl=1", &f)
	if len(f.Spans) != 2 || f.Spans[1][0] != [2]string{"k", "var"} {
		t.Fatalf("spans: %+v", f.Spans)
	}
	write(t, bin, "#!/bin/sh\nexit 3\n")
	f = FileWindow{}
	getJSONAt(t, u+"/v1/sessions/"+id+"/file?path=a.go&hl=1", &f)
	if f.Spans != nil || len(f.Lines) != 2 {
		t.Fatalf("fallback: %+v", f)
	}
}

func TestSensitiveFilesListButHideContent(t *testing.T) {
	u, id, dir := filesTest(t)
	names := []string{".env", ".env.local", "server.pem", "tls.key", "id_ed25519", ".ssh/id_rsa", "credentials.json", ".aws/credentials", ".netrc", ".git-credentials"}
	for _, n := range names {
		write(t, filepath.Join(dir, n), "hunter2\n")
	}
	write(t, filepath.Join(dir, "config.go"), "package x\nconst token = \"ghp_"+strings.Repeat("a", 36)+"\"\n")
	write(t, filepath.Join(dir, "plain.go"), "package x\n")
	var l FileList
	getJSONAt(t, u+"/v1/sessions/"+id+"/files", &l)
	listed := map[string]bool{}
	for _, e := range l.Entries {
		listed[e.Name] = true
	}
	if !listed[".env"] || !listed["server.pem"] {
		t.Fatalf("sensitive files stay in the tree: %+v", l.Entries)
	}
	for _, n := range append(names, "config.go") {
		var f FileWindow
		getJSONAt(t, u+"/v1/sessions/"+id+"/file?path="+url.QueryEscape(n), &f)
		if !f.Hidden || f.Notice == "" || len(f.Lines) != 0 || f.Spans != nil {
			t.Errorf("%s: content shown: %+v", n, f)
		}
		var d FileDiff
		getJSONAt(t, u+"/v1/sessions/"+id+"/files/diff?path="+url.QueryEscape(n), &d)
		if d.Diff != "" || !d.Hidden {
			t.Errorf("%s: diff shown: %+v", n, d)
		}
	}
	var f FileWindow
	getJSONAt(t, u+"/v1/sessions/"+id+"/file?path=plain.go", &f)
	if f.Hidden || len(f.Lines) != 1 {
		t.Fatalf("plain file hidden: %+v", f)
	}
	if config.Secret("files.show_sensitive") {
		t.Fatal("the setting is a switch, not a secret value: Settings must show it")
	}
	if err := config.Set(config.UserFile(), "files.show_sensitive", "true"); err != nil {
		t.Fatal(err)
	}
	f = FileWindow{}
	getJSONAt(t, u+"/v1/sessions/"+id+"/file?path=.env", &f)
	if f.Hidden || len(f.Lines) != 1 || f.Lines[0] != "hunter2" {
		t.Fatalf("files.show_sensitive true shows them: %+v", f)
	}
}

func TestFilesFindMatchesPaths(t *testing.T) {
	u, id, dir := filesTest(t)
	write(t, filepath.Join(dir, "internal", "daemon", "files.go"), "x")
	write(t, filepath.Join(dir, "README.md"), "x")
	var f FileFind
	getJSONAt(t, u+"/v1/sessions/"+id+"/files/find?q=dfiles", &f)
	if len(f.Paths) != 1 || f.Paths[0] != "internal/daemon/files.go" {
		t.Fatalf("find: %+v", f.Paths)
	}
	getJSONAt(t, u+"/v1/sessions/"+id+"/files/find?q=", &f)
	if len(f.Paths) != 2 || f.Paths[0] != "README.md" {
		t.Fatalf("empty query lists every file, shortest first: %+v", f.Paths)
	}
}

func TestSearchFilesFindsLinesAndHidesSecrets(t *testing.T) {
	u, id, dir := filesTest(t)
	write(t, filepath.Join(dir, "a.go"), "package a\n// needle here\n")
	write(t, filepath.Join(dir, "sub", "b.txt"), "x\nNeedle again\n")
	write(t, filepath.Join(dir, "id_rsa"), "needle in a key\n")
	var s FileSearch
	if c := getJSONAt(t, u+"/v1/sessions/"+id+"/files/search?q=needle", &s); c != 200 {
		t.Fatalf("code %d", c)
	}
	if len(s.Hits) != 2 || s.Hits[0].Path != "a.go" || s.Hits[0].Line != 2 || s.Hits[1].Path != "sub/b.txt" || s.Hits[1].Line != 2 || s.Hidden != 1 {
		t.Fatalf("hits %+v", s)
	}
	if getJSONAt(t, u+"/v1/sessions/"+id+"/files/search?q=Needle", &s); len(s.Hits) != 1 || s.Hits[0].Path != "sub/b.txt" {
		t.Fatalf("a capital makes it case-sensitive: %+v", s)
	}
	if getJSONAt(t, u+"/v1/sessions/"+id+"/files/search?q=", &s); len(s.Hits) != 0 {
		t.Fatalf("empty query: %+v", s)
	}
	if getJSONAt(t, u+"/v1/sessions/"+id+"/files/search?q=(", &s); len(s.Hits) != 0 {
		t.Fatalf("the query is literal text: %+v", s)
	}
}
