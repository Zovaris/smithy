package daemon

import (
	"context"
	"errors"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// prTest starts a session in a clone whose branch feat adds two commits on origin/main, with a
// fake GitHub that answers review. It returns the daemon URL, the session id, the clone and the
// server.
func prTest(t *testing.T, review func(dir, branch, known string) (*PRInfo, error)) (string, string, string, *Server) {
	t.Helper()
	t.Setenv("SMITHY_MD", "off")
	origin := t.TempDir()
	git(t, origin, "init", "-q", "--bare", "-b", "main")
	seed := t.TempDir()
	git(t, seed, "init", "-q", "-b", "main")
	write(t, filepath.Join(seed, "a.go"), "package a\n\nfunc A() {}\n")
	write(t, filepath.Join(seed, "old.txt"), "one\ntwo\nthree\nfour\n")
	git(t, seed, "add", "-A")
	git(t, seed, "commit", "-q", "-m", "init")
	git(t, seed, "remote", "add", "origin", origin)
	git(t, seed, "push", "-q", "origin", "main")
	dir := t.TempDir()
	git(t, dir, "clone", "-q", origin, ".")
	git(t, dir, "checkout", "-q", "-b", "feat")
	write(t, filepath.Join(dir, "a.go"), "package a\n\nfunc A() { B() }\n")
	git(t, dir, "commit", "-q", "-am", "call B")
	git(t, dir, "mv", "old.txt", "new.txt")
	write(t, filepath.Join(dir, "server.pem"), "-----BEGIN PRIVATE KEY-----\nabc\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "rename and key")
	sv, u, _ := sessionTest(t, func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) { return "ok", nil })
	if review != nil {
		sv.Changes = &Changes{Review: review, GHEvery: time.Minute, GHGap: 10 * time.Second}
	}
	code, m := post(t, u+"/v1/sessions", `{"agent":"claude","dir":"`+dir+`"}`)
	if code != 201 && code != 200 {
		t.Fatalf("start: %d %v", code, m)
	}
	return u, m["id"].(string), dir, sv
}

func TestPRViewBranchCommitsFilesAndPR(t *testing.T) {
	var calls atomic.Int32
	u, id, dir, _ := prTest(t, func(d, branch, known string) (*PRInfo, error) {
		calls.Add(1)
		if branch != "feat" {
			t.Errorf("branch %q", branch)
		}
		return &PRInfo{Number: 4, Title: "Feat", URL: "https://github.com/o/r/pull/4", State: "OPEN", Base: "main", Head: "feat",
			Checks: []PRCheck{{Name: "go", State: "fail", URL: "https://x"}}, Threads: []PRThread{{Path: "a.go", Line: 3, Side: "RIGHT", Comments: []PRComment{{Author: "rev", Body: "why"}}}}}, nil
	})
	var v PRView
	if c := getJSONAt(t, u+"/v1/sessions/"+id+"/pr", &v); c != 200 {
		t.Fatalf("code %d", c)
	}
	if v.Branch != "feat" || v.Base != "origin/main" || v.Ahead != 2 || v.Behind != 0 || v.BaseSHA == "" || v.Head == "" || v.GitHub != "" {
		t.Fatalf("view %+v", v)
	}
	if len(v.Commits) != 2 || v.Commits[0].Subject != "rename and key" || v.Commits[1].Subject != "call B" || v.Commits[0].Author != "t" {
		t.Fatalf("commits %+v", v.Commits)
	}
	got := map[string]PRFile{}
	for _, f := range v.Files {
		got[f.Path] = f
	}
	if len(v.Files) != 3 || got["a.go"].Status != "M" || got["a.go"].Added != 1 || got["a.go"].Removed != 1 ||
		got["new.txt"].Status != "R" || got["new.txt"].Old != "old.txt" || got["server.pem"].Status != "A" {
		t.Fatalf("files %+v", v.Files)
	}
	if v.PR == nil || v.PR.Number != 4 || len(v.PR.Checks) != 1 || len(v.PR.Threads) != 1 {
		t.Fatalf("pr %+v", v.PR)
	}
	getJSONAt(t, u+"/v1/sessions/"+id+"/pr", &v)
	getJSONAt(t, u+"/v1/sessions/"+id+"/pr?refresh=1", &v)
	if n := calls.Load(); n != 1 {
		t.Fatalf("GitHub is asked once per GHEvery, and refresh waits GHGap: %d calls", n)
	}

	git(t, dir, "checkout", "-q", "main")
	write(t, filepath.Join(dir, "main.txt"), "m")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "main moves")
	git(t, dir, "push", "-q", "origin", "main")
	git(t, dir, "checkout", "-q", "feat")
	getJSONAt(t, u+"/v1/sessions/"+id+"/pr", &v)
	if v.Ahead != 2 || v.Behind != 1 || len(v.Files) != 3 {
		t.Fatalf("behind: %+v", v)
	}
}

func TestPRDiffPagesHidesSecretsAndFiltersByCommit(t *testing.T) {
	u, id, _, _ := prTest(t, func(string, string, string) (*PRInfo, error) { return nil, nil })
	var v PRView
	getJSONAt(t, u+"/v1/sessions/"+id+"/pr", &v)
	if v.PR != nil {
		t.Fatalf("no PR: %+v", v.PR)
	}
	page := func(q url.Values) PRDiffPage {
		t.Helper()
		var p PRDiffPage
		if c := getJSONAt(t, u+"/v1/sessions/"+id+"/pr/diff?"+q.Encode(), &p); c != 200 {
			t.Fatalf("%v: %d", q, c)
		}
		return p
	}
	q := url.Values{"base": {v.BaseSHA}, "head": {v.Head}, "offset": {"0"}, "limit": {"2"}}
	p := page(q)
	if p.Total != 3 || len(p.Files) != 2 || p.Files[0].Path != v.Files[0].Path || !strings.Contains(p.Files[0].Diff+p.Files[1].Diff, "+func A() { B() }") {
		t.Fatalf("page 1: %+v", p)
	}
	q.Set("offset", "2")
	p2 := page(q)
	all := append(append([]PRFileDiff{}, p.Files...), p2.Files...)
	for _, f := range all {
		if f.Path == "server.pem" && (!f.Hidden || f.Diff != "" || f.Notice == "") {
			t.Fatalf("a key's diff is hidden: %+v", f)
		}
		if f.Path == "new.txt" && !strings.Contains(f.Diff, "rename from old.txt") {
			t.Fatalf("a rename diffs against its old path: %+v", f)
		}
	}
	q = url.Values{"base": {v.BaseSHA}, "head": {v.Head}, "commit": {v.Commits[1].SHA}}
	if p := page(q); p.Total != 1 || p.Files[0].Path != "a.go" {
		t.Fatalf("one commit's files: %+v", p)
	}
	var one PRView
	getJSONAt(t, u+"/v1/sessions/"+id+"/pr?commit="+v.Commits[1].SHA, &one)
	if len(one.Files) != 1 || one.Files[0].Path != "a.go" || len(one.Commits) != 2 {
		t.Fatalf("the view filtered to one commit keeps every commit: %+v", one)
	}
	for _, bad := range []url.Values{{"base": {"--output=x"}, "head": {v.Head}}, {"base": {v.BaseSHA}, "head": {"HEAD~1"}}, {"base": {v.BaseSHA}, "head": {v.Head}, "commit": {"-p"}}} {
		if c := getJSONAt(t, u+"/v1/sessions/"+id+"/pr/diff?"+bad.Encode(), nil); c != 400 {
			t.Fatalf("%v: %d", bad, c)
		}
	}
}

func TestPRViewWithoutGitHubSaysWhy(t *testing.T) {
	u, id, _, _ := prTest(t, func(string, string, string) (*PRInfo, error) {
		return nil, errors.New("needs the GitHub CLI or GH_TOKEN (or GITHUB_TOKEN)")
	})
	var v PRView
	getJSONAt(t, u+"/v1/sessions/"+id+"/pr", &v)
	if v.PR != nil || !strings.Contains(v.GitHub, "GH_TOKEN") || len(v.Files) != 3 {
		t.Fatalf("git still shows, GitHub says why: %+v", v)
	}
}

func TestPRViewOutsideGit(t *testing.T) {
	u, id, _ := filesTest(t)
	var v PRView
	if c := getJSONAt(t, u+"/v1/sessions/"+id+"/pr", &v); c != 200 || v.Notice == "" || v.Files == nil {
		t.Fatalf("%d %+v", c, v)
	}
}

func TestPRViewMergedPRDiffsFromBeforeTheMerge(t *testing.T) {
	merge := ""
	u, id, dir, _ := prTest(t, func(string, string, string) (*PRInfo, error) {
		return &PRInfo{Number: 1, State: "MERGED", Base: "main", Head: "feat", MergeCommit: merge}, nil
	})
	git(t, dir, "push", "-q", "origin", "feat")
	git(t, dir, "checkout", "-q", "main")
	git(t, dir, "merge", "-q", "--no-ff", "-m", "Merge feat", "feat")
	git(t, dir, "push", "-q", "origin", "main")
	out, _ := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	merge = strings.TrimSpace(string(out))
	git(t, dir, "checkout", "-q", "feat")
	git(t, dir, "fetch", "-q", "origin")
	var v PRView
	getJSONAt(t, u+"/v1/sessions/"+id+"/pr", &v)
	if v.PR == nil || v.PR.State != "MERGED" || len(v.Files) != 3 || len(v.Commits) != 2 {
		t.Fatalf("a merged PR still shows what it changed: %+v", v)
	}
}

func TestCheckState(t *testing.T) {
	for in, want := range map[string]string{"SUCCESS": "pass", "NEUTRAL": "pass", "skipped": "skip", "FAILURE": "fail", "TIMED_OUT": "fail", "ERROR": "fail", "": "pending", "PENDING": "pending", "EXPECTED": "pending"} {
		if got := checkState(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
