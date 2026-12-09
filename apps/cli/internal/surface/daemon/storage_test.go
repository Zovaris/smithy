package daemon

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func storageGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t", "GIT_CONFIG_GLOBAL=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func decodeBody[T any](t *testing.T, res *http.Response) T {
	t.Helper()
	defer res.Body.Close()
	var v T
	b, _ := io.ReadAll(res.Body)
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("%d %s: %v", res.StatusCode, b, err)
	}
	return v
}

// storageHome is a temp smithy home with two archived sessions (one old), one live session and
// their folders, a log and a cache.
func storageHome(t *testing.T) (*Server, string, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("SMITHY_HOME", home)
	t.Setenv("SMITHY_CONFIG", filepath.Join(home, "config.json"))
	st, err := store.Open(filepath.Join(home, "smithy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	first, err := New(st, testToken, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-90 * 24 * time.Hour)
	type seed struct {
		id       string
		archived bool
		at       time.Time
	}
	seeds := []seed{{"s-0000000000a1", true, old}, {"s-0000000000a2", true, time.Now()}, {"s-0000000000b1", false, old}}
	for _, s := range seeds {
		if _, err := first.Append(KindSessionStarted, s.id, Session{ID: s.id, Status: StatusDone}); err != nil {
			t.Fatal(err)
		}
		if _, err := first.Append(KindSessionMessage, s.id, map[string]string{"role": "user", "text": strings.Repeat("x", 8000)}); err != nil {
			t.Fatal(err)
		}
	}
	sv, err := New(st, testToken, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(sv.Handler())
	t.Cleanup(hs.Close)
	for _, s := range seeds {
		if s.archived {
			if _, err := sv.SetSessionArchived(s.id, true); err != nil {
				t.Fatal(err)
			}
		}
		sv.mu.Lock()
		sv.sessions[s.id].s.Updated, sv.sessions[s.id].s.Active = s.at, s.at
		sv.mu.Unlock()
		if err := os.MkdirAll(filepath.Join(home, "sessions", s.id), 0o700); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(home, "sessions", s.id, "turn.log"), make([]byte, 20000), 0o600)
	}
	os.WriteFile(filepath.Join(home, "daemon.log"), make([]byte, 30000), 0o600)
	os.MkdirAll(filepath.Join(home, "cache"), 0o700)
	os.WriteFile(filepath.Join(home, "cache", "peers.json"), make([]byte, 5000), 0o600)
	return sv, hs.URL, home
}

func TestStorageReport(t *testing.T) {
	_, url, home := storageHome(t)
	r := decodeBody[api.StorageReport](t, do(t, "GET", url+"/v1/storage", "", auth))
	if r.Home != home || r.Total <= 0 || r.Days != 30 || r.Prunable != 1 {
		t.Fatalf("report = %+v", r)
	}
	by := map[string]api.StoragePart{}
	for _, p := range r.Parts {
		by[p.Key] = p
	}
	if by["sessions_archived"].Count != 2 || by["sessions"].Count != 1 || by["logs"].Bytes < 30000 || by["caches"].Bytes < 5000 || by["db"].Bytes <= 0 {
		t.Fatalf("parts = %+v", r.Parts)
	}
	if r := decodeBody[api.StorageReport](t, do(t, "GET", url+"/v1/storage?days=0", "", auth)); r.Prunable != 2 || r.Days != 0 {
		t.Fatalf("days=0: %+v", r)
	}
}

func TestStorageCleanPrunesOldArchivedSessionsOnly(t *testing.T) {
	sv, url, home := storageHome(t)
	f := decodeBody[api.StorageFreed](t, do(t, "POST", url+"/v1/storage/clean", `{"action":"sessions","days":30}`, auth))
	if f.Removed != 1 || f.Freed < 20000 {
		t.Fatalf("freed = %+v", f)
	}
	if _, ok := sv.session("s-0000000000a1"); ok {
		t.Fatal("old archived session kept")
	}
	for _, id := range []string{"s-0000000000a2", "s-0000000000b1"} {
		if _, ok := sv.session(id); !ok {
			t.Fatalf("%s pruned", id)
		}
		if _, err := os.Stat(filepath.Join(home, "sessions", id)); err != nil {
			t.Fatalf("%s folder removed", id)
		}
	}
	if _, err := os.Stat(filepath.Join(home, "sessions", "s-0000000000a1")); !os.IsNotExist(err) {
		t.Fatal("old archived folder kept")
	}
	evs, _ := sv.st.Since(0)
	for _, e := range evs {
		if e.Session == "s-0000000000a1" {
			t.Fatalf("event of a pruned session kept: %+v", e)
		}
	}
	reopened, err := New(sv.st, testToken, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reopened.session("s-0000000000a1"); ok {
		t.Fatal("pruned session comes back on replay")
	}
}

func TestStorageCleanActions(t *testing.T) {
	_, url, home := storageHome(t)
	for _, c := range []struct{ body, action string }{
		{`{"action":"logs"}`, "logs"}, {`{"action":"caches"}`, "caches"}, {`{"action":"vacuum"}`, "vacuum"},
	} {
		f := decodeBody[api.StorageFreed](t, do(t, "POST", url+"/v1/storage/clean", c.body, auth))
		if f.Action != c.action || (c.action != "vacuum" && f.Freed <= 0) {
			t.Fatalf("%s: %+v", c.action, f)
		}
	}
	if fi, _ := os.Stat(filepath.Join(home, "daemon.log")); fi.Size() != 0 {
		t.Fatal("log kept")
	}
	for _, body := range []string{`{"action":"everything"}`, `{"action":"sessions","days":-1}`, `nope`} {
		res := do(t, "POST", url+"/v1/storage/clean", body, auth)
		res.Body.Close()
		if res.StatusCode != 400 {
			t.Fatalf("%s: %d", body, res.StatusCode)
		}
	}
}

func TestStorageNeedsAuthAndRefusesCrossSite(t *testing.T) {
	_, url, _ := storageHome(t)
	for _, p := range []string{"/v1/storage", "/v1/storage/worktrees"} {
		res := do(t, "GET", url+p, "", nil)
		res.Body.Close()
		if res.StatusCode != 401 {
			t.Fatalf("%s without a token: %d", p, res.StatusCode)
		}
	}
	res := do(t, "POST", url+"/v1/storage/clean", `{"action":"logs"}`, map[string]string{"Authorization": auth["Authorization"], "Sec-Fetch-Site": "cross-site"})
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatalf("cross-site clean: %d", res.StatusCode)
	}
}

func TestStorageWorktreesOnlyInKnownRepos(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	sv, url, _ := storageHome(t)
	sv.StoragePRs = func(string) (map[string]api.StoragePR, error) {
		return map[string]api.StoragePR{"feat/done": {Number: 3, State: "MERGED"}, "feat/wip": {Number: 4, State: "MERGED"}}, nil
	}
	root, _ := filepath.EvalSymlinks(t.TempDir())
	repo := filepath.Join(root, "repo")
	os.MkdirAll(repo, 0o700)
	storageGit(t, repo, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(repo, "README"), []byte("x"), 0o600)
	storageGit(t, repo, "add", ".")
	storageGit(t, repo, "commit", "-qm", "init")
	done, wip := filepath.Join(root, "worktrees", "repo-feat-done"), filepath.Join(root, "worktrees", "repo-feat-wip")
	storageGit(t, repo, "worktree", "add", "-q", "-b", "feat/done", done)
	storageGit(t, repo, "worktree", "add", "-q", "-b", "feat/wip", wip)
	os.WriteFile(filepath.Join(wip, "wip.txt"), []byte("unsaved"), 0o600)
	other := filepath.Join(root, "other")
	os.MkdirAll(other, 0o700)
	storageGit(t, other, "init", "-q", "-b", "main")

	rm := func(body string) (int, map[string]any) {
		res := do(t, "POST", url+"/v1/storage/worktrees/remove", body, auth)
		return res.StatusCode, decodeBody[map[string]any](t, res)
	}
	if code, _ := rm(`{"repo":"` + repo + `","path":"` + done + `"}`); code != 403 {
		t.Fatalf("a repo the daemon does not know: %d", code)
	}
	if _, err := AddProject(repo, false); err != nil {
		t.Fatal(err)
	}
	l := decodeBody[api.StorageWorktrees](t, do(t, "GET", url+"/v1/storage/worktrees", "", auth))
	if len(l.Repos) != 1 || len(l.Repos[0].Worktrees) != 2 || l.Auto {
		t.Fatalf("worktrees = %+v", l)
	}
	if code, m := rm(`{"repo":"` + repo + `","path":"` + repo + `"}`); code != 404 {
		t.Fatalf("the main checkout: %d %v", code, m)
	}
	if code, m := rm(`{"repo":"` + repo + `","path":"` + other + `"}`); code != 404 {
		t.Fatalf("a folder that is no worktree of repo: %d %v", code, m)
	}
	if code, m := rm(`{"repo":"` + repo + `","path":"` + wip + `"}`); code != 409 || m["dirty"] != true {
		t.Fatalf("dirty without force: %d %v", code, m)
	}
	code, m := rm(`{"repo":"` + repo + `","merged":true}`)
	if code != 200 || m["removed"].(float64) != 1 || m["freed"].(float64) <= 0 {
		t.Fatalf("merged: %d %v", code, m)
	}
	if _, err := os.Stat(done); !os.IsNotExist(err) {
		t.Fatal("merged clean worktree kept")
	}
	if _, err := os.Stat(filepath.Join(wip, "wip.txt")); err != nil {
		t.Fatal("dirty merged worktree removed by delete-all-merged")
	}
	if code, m := rm(`{"repo":"` + repo + `","path":"` + wip + `","force":true}`); code != 200 || m["removed"].(float64) != 1 {
		t.Fatalf("forced: %d %v", code, m)
	}
}

func TestSweepWorktreesOnlyWhenOn(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	sv, _, home := storageHome(t)
	sv.StoragePRs = func(string) (map[string]api.StoragePR, error) {
		return map[string]api.StoragePR{"feat/done": {State: "MERGED"}}, nil
	}
	root, _ := filepath.EvalSymlinks(t.TempDir())
	repo := filepath.Join(root, "repo")
	os.MkdirAll(repo, 0o700)
	storageGit(t, repo, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(repo, "README"), []byte("x"), 0o600)
	storageGit(t, repo, "add", ".")
	storageGit(t, repo, "commit", "-qm", "init")
	done := filepath.Join(root, "worktrees", "repo-feat-done")
	storageGit(t, repo, "worktree", "add", "-q", "-b", "feat/done", done)
	if _, err := AddProject(repo, false); err != nil {
		t.Fatal(err)
	}
	if n := sv.SweepWorktrees(); n != 0 {
		t.Fatalf("swept %d with git.worktree_auto_remove off", n)
	}
	os.WriteFile(filepath.Join(home, "config.json"), []byte(`{"git":{"worktree_auto_remove":"true"}}`), 0o600)
	if n := sv.SweepWorktrees(); n != 1 {
		t.Fatalf("swept %d, want 1", n)
	}
	if _, err := os.Stat(done); !os.IsNotExist(err) {
		t.Fatal("kept")
	}
}
