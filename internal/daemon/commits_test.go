package daemon

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The log of the PR test clone: feat (HEAD) has two commits on origin/main's one.
func TestCommitsLogGraphRefsAndPaging(t *testing.T) {
	u, id, dir, _ := prTest(t, nil)
	git(t, dir, "tag", "v1", "HEAD~1")
	s := u + "/v1/sessions/" + id
	var lg CommitLog
	if c := getJSONAt(t, s+"/commits", &lg); c != 200 {
		t.Fatalf("code %d", c)
	}
	if len(lg.Commits) != 3 || lg.More || lg.Commits[0].Subject != "rename and key" || lg.Commits[2].Subject != "init" {
		t.Fatalf("log %+v", lg)
	}
	top := lg.Commits[0]
	if !strings.HasPrefix(top.Graph, "*") || len(top.SHA) != 40 || top.Short == "" || top.Author != "t" || top.Date == "" || len(top.Parents) != 1 {
		t.Fatalf("row %+v", top)
	}
	if !slices.Contains(top.Refs, "HEAD -> feat") || !slices.Contains(lg.Commits[1].Refs, "tag: v1") || !slices.Contains(lg.Commits[2].Refs, "origin/main") {
		t.Fatalf("refs %+v", lg.Commits)
	}
	getJSONAt(t, s+"/commits?limit=1&skip=1", &lg)
	if len(lg.Commits) != 1 || !lg.More || lg.Skip != 1 || lg.Commits[0].Subject != "call B" {
		t.Fatalf("page %+v", lg)
	}
	getJSONAt(t, s+"/commits?path=a.go", &lg)
	if len(lg.Commits) != 2 || lg.Commits[0].Subject != "call B" {
		t.Fatalf("path %+v", lg.Commits)
	}
	getJSONAt(t, s+"/commits?q=RENAME", &lg)
	if len(lg.Commits) != 1 || lg.Commits[0].Subject != "rename and key" {
		t.Fatalf("text %+v", lg.Commits)
	}
	getJSONAt(t, s+"/commits?ref=origin/main", &lg)
	if len(lg.Commits) != 1 || lg.Ref != "origin/main" {
		t.Fatalf("ref %+v", lg)
	}
	var refs CommitRefs
	getJSONAt(t, s+"/commits/refs", &refs)
	if refs.Head != "feat" || !slices.Contains(refs.Local, "feat") || !slices.Contains(refs.Remote, "origin/main") || !slices.Equal(refs.Tags, []string{"v1"}) {
		t.Fatalf("refs %+v", refs)
	}
}

// Every query that could reach outside the session, or slip an option into git, is refused.
func TestCommitsRefuseOptionsAndOutsidePaths(t *testing.T) {
	u, id, _, _ := prTest(t, nil)
	s := u + "/v1/sessions/" + id
	for _, q := range []string{"/commits?ref=--output=/tmp/x", "/commits?ref=nope", "/commits?path=../x", "/commits?path=/etc",
		"/commit?sha=HEAD", "/commit?sha=--all", "/commit?sha=" + strings.Repeat("a", 40)} {
		var m map[string]any
		if c := getJSONAt(t, s+q, &m); c != 400 && c != 404 {
			t.Errorf("%s: %d %v", q, c, m)
		}
	}
	var m map[string]any
	if c := getJSONAt(t, u+"/v1/sessions/nope/commits", &m); c != 404 {
		t.Fatalf("no session: %d", c)
	}
}

func TestCommitDetailMessageFilesAndPR(t *testing.T) {
	u, id, dir, sv := prTest(t, nil)
	write(t, filepath.Join(dir, "a.go"), "package a\n\nfunc A() { C() }\n")
	git(t, dir, "commit", "-q", "-am", "Use C (#12)\n\nLonger body\nsecond line")
	sha := headOf(t, dir)
	sv.mu.Lock()
	sv.sessions[id].changes = &SessionChanges{Branch: "feat", PR: &ChangePR{Number: 12, URL: "https://github.com/o/r/pull/12"}}
	sv.mu.Unlock()
	var d CommitDetail
	if c := getJSONAt(t, u+"/v1/sessions/"+id+"/commit?sha="+sha, &d); c != 200 {
		t.Fatalf("code %d", c)
	}
	if d.SHA != sha || d.Subject != "Use C (#12)" || !strings.Contains(d.Body, "second line") || d.Author != "t" || len(d.Parents) != 1 {
		t.Fatalf("detail %+v", d)
	}
	if len(d.Files) != 1 || d.Files[0].Path != "a.go" || d.Files[0].Added != 1 || d.Files[0].Removed != 1 {
		t.Fatalf("files %+v", d.Files)
	}
	if d.PR != 12 || d.PRURL != "https://github.com/o/r/pull/12" || !d.SessionPR {
		t.Fatalf("pr %+v", d)
	}
	var page PRDiffPage
	getJSONAt(t, u+"/v1/sessions/"+id+"/pr/diff?"+url.Values{"base": {sha}, "head": {sha}, "commit": {sha}}.Encode(), &page)
	if len(page.Files) != 1 || !strings.Contains(page.Files[0].Diff, "+func A() { C() }") {
		t.Fatalf("diff %+v", page)
	}
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "Merge pull request #7 from o/x")
	sha = headOf(t, dir)
	d = CommitDetail{}
	getJSONAt(t, u+"/v1/sessions/"+id+"/commit?sha="+sha, &d)
	if d.PR != 7 || d.PRURL != "https://github.com/o/r/pull/7" || d.SessionPR {
		t.Fatalf("merge pr %+v", d)
	}
}

func headOf(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// Without a session PR, a PR the message names links through origin's GitHub repo.
func TestCommitDetailLinksThePRThroughOrigin(t *testing.T) {
	u, id, dir, _ := prTest(t, nil)
	git(t, dir, "remote", "set-url", "origin", "git@github.com:o/r.git")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "Squashed (#9)")
	var d CommitDetail
	getJSONAt(t, u+"/v1/sessions/"+id+"/commit?sha="+headOf(t, dir), &d)
	if d.PR != 9 || d.PRURL != "https://github.com/o/r/pull/9" || d.SessionPR {
		t.Fatalf("pr %+v", d)
	}
}

// A commit is on the session's PR when it is between the PR's own base and HEAD, not origin/HEAD.
func TestCommitOnTheSessionPRUsesThePRBase(t *testing.T) {
	u, id, dir, sv := prTest(t, func(d, branch, known string) (*PRInfo, error) {
		return &PRInfo{Number: 5, URL: "https://github.com/o/r/pull/5", Base: "rel", Head: branch}, nil
	})
	git(t, dir, "branch", "rel", "HEAD~1")
	git(t, dir, "update-ref", "refs/remotes/origin/rel", "HEAD~1")
	sv.mu.Lock()
	sv.sessions[id].changes = &SessionChanges{Branch: "feat", PR: &ChangePR{Number: 5, URL: "https://github.com/o/r/pull/5"}}
	sv.mu.Unlock()
	var lg CommitLog
	getJSONAt(t, u+"/v1/sessions/"+id+"/commits", &lg)
	var d CommitDetail
	getJSONAt(t, u+"/v1/sessions/"+id+"/commit?sha="+lg.Commits[0].SHA, &d)
	if !d.SessionPR || d.PR != 5 {
		t.Fatalf("top commit is on the PR: %+v", d)
	}
	d = CommitDetail{}
	getJSONAt(t, u+"/v1/sessions/"+id+"/commit?sha="+lg.Commits[1].SHA, &d)
	if d.SessionPR {
		t.Fatalf("the base's own commit is not (origin/HEAD would say it is): %+v", d)
	}
}

// A repo of 10k commits opens its first page in under 300 ms.
func TestCommitsFirstPageOfALargeRepoIsFast(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a 10k-commit repo")
	}
	u, id, dir, _ := prTest(t, nil)
	var b strings.Builder
	b.WriteString("reset refs/heads/big\nfrom HEAD\n")
	for i := range 10_000 {
		fmt.Fprintf(&b, "commit refs/heads/big\ncommitter t <t@t> %d +0000\ndata %d\nc%05d\nM 644 inline f.txt\ndata 6\n%05d\n\n", 1_700_000_000+i, 6, i, i)
	}
	c := exec.Command("git", "fast-import", "--quiet")
	c.Dir, c.Stdin = dir, strings.NewReader(b.String())
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("fast-import: %v %s", err, out)
	}
	git(t, dir, "checkout", "-q", "big")
	if _, err := os.Stat(filepath.Join(dir, "f.txt")); err != nil {
		t.Fatal(err)
	}
	var lg CommitLog
	getJSONAt(t, u+"/v1/sessions/"+id+"/commits", &lg)
	// The page may cost a few times the one git log it needs, never per-commit work. Each side
	// is the best of three, and the 300ms floor holds on an idle machine; a loaded one slows the
	// git baseline as much as the request, so load alone does not fail the test.
	best := func(f func()) time.Duration {
		m := time.Duration(1 << 62)
		for range 3 {
			start := time.Now()
			f()
			m = min(m, time.Since(start))
		}
		return m
	}
	page := best(func() { getJSONAt(t, u+"/v1/sessions/"+id+"/commits", &lg) })
	gitLog := best(func() {
		c := exec.Command("git", "log", "--graph", "--no-color", "-n", fmt.Sprint(commitPage+1),
			"--format=%x1e%H%x1f%h%x1f%P%x1f%s%x1f%an%x1f%cI%x1f%D", "HEAD", "--")
		c.Dir = dir
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git log: %v %s", err, out)
		}
	})
	if limit := max(300*time.Millisecond, 3*gitLog); page > limit {
		t.Fatalf("first page took %v, over %v (one git log of the page: %v)", page, limit, gitLog)
	}
	if len(lg.Commits) != commitPage || !lg.More || lg.Commits[0].Subject != "c09999" {
		t.Fatalf("page %d %v %+v", len(lg.Commits), lg.More, lg.Commits[0])
	}
}
