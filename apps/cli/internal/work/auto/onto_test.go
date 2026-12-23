package auto

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// cloned is a clone of a new repository with one commit on main; git runs a command in it.
func cloned(t *testing.T) (dir string, git func(args ...string) string) {
	t.Helper()
	root := t.TempDir()
	dir = filepath.Join(root, "work")
	run := func(in string, args ...string) string {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = in
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run(root, "init", "-q", "--bare", "-b", "main", "origin.git")
	run(root, "clone", "-q", filepath.Join(root, "origin.git"), "work")
	git = func(args ...string) string { t.Helper(); return run(dir, args...) }
	git("checkout", "-q", "-B", "main")
	git("commit", "-q", "--allow-empty", "-m", "first")
	git("push", "-q", "origin", "main")
	return dir, git
}

// A change to an open pull request is built on a branch of its own that starts there, and then moves
// the pull request on.
func TestAChangeGoesOnTheOpenPullRequest(t *testing.T) {
	home(t)
	dir, git := cloned(t)
	git("checkout", "-q", "-b", "idea/shop-1")
	git("commit", "-q", "--allow-empty", "-m", "the shop")
	git("push", "-q", "origin", "idea/shop-1")
	shop := git("rev-parse", "HEAD")
	i := planned(t)
	if err := update(func(st *State) error {
		st.Ideas[i.ID].PRs = append(st.Ideas[i.ID].PRs, IdeaPR{Branch: "idea/change-1", From: "idea/shop-1"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if from := branchFrom("idea/change-1") + branchFrom("idea/shop-1") + branchFrom("idea/none"); from != "idea/shop-1" {
		t.Fatalf("starts at %q", from)
	}
	if err := startBranch(dir, "idea/change-1", branchFrom("idea/change-1")); err != nil {
		t.Fatal(err)
	}
	if got := git("rev-parse", "origin/idea/change-1"); got != shop {
		t.Fatalf("starts at %s, not at the pull request's %s", got, shop)
	}
	git("checkout", "-q", "-B", "change", "origin/idea/change-1")
	git("commit", "-q", "--allow-empty", "-m", "darker")
	git("push", "-q", "origin", "change:idea/change-1")
	darker := git("rev-parse", "HEAD")
	if err := startBranch(dir, "idea/change-1", "idea/shop-1"); err != nil || git("rev-parse", "origin/idea/change-1") != darker {
		t.Fatalf("a branch that exists was started again: %v", err)
	}
	sv := &Server{Opt: ServeOptions{Cwd: dir}, Log: func(string) {}}
	if err := sv.pushOnto("idea/change-1", "idea/shop-1"); err != nil {
		t.Fatal(err)
	}
	if got := git("ls-remote", "origin", "refs/heads/idea/shop-1"); !strings.HasPrefix(got, darker) {
		t.Fatalf("the pull request is at %s, not at %s", got, darker)
	}

	// Someone else's commit there is never overwritten.
	git("checkout", "-q", "-B", "other", shop)
	git("commit", "-q", "--allow-empty", "-m", "by a person")
	git("push", "-q", "-f", "origin", "other:idea/shop-1")
	person := git("rev-parse", "HEAD")
	if err := sv.pushOnto("idea/change-1", "idea/shop-1"); err == nil {
		t.Error("it was pushed over a person's commit")
	}
	if got := git("ls-remote", "origin", "refs/heads/idea/shop-1"); !strings.HasPrefix(got, person) {
		t.Errorf("a person's commit is gone: %s", got)
	}
}

// After a merge the project folder follows, but never over what someone works on there.
func TestTheProjectFollowsAMerge(t *testing.T) {
	home(t)
	dir, git := cloned(t)
	first := git("rev-parse", "HEAD")
	git("commit", "-q", "--allow-empty", "-m", "merged")
	git("push", "-q", "origin", "main")
	merged := git("rev-parse", "HEAD")
	git("reset", "-q", "--hard", first)
	sv := &Server{Opt: ServeOptions{Cwd: dir}, Log: func(string) {}}
	git("checkout", "-q", "-b", "mine")
	if sv.followMain(); git("rev-parse", "HEAD") != first {
		t.Error("a person's branch was moved")
	}
	git("checkout", "-q", "main")
	if sv.followMain(); git("rev-parse", "HEAD") != merged {
		t.Error("main did not follow the merge")
	}
}

func TestAChangedPullRequestIsShownAgain(t *testing.T) {
	c := onShow(t, "manual")
	if WasShown("idea-1") {
		t.Error("shown before it was")
	}
	c.cycle()
	if !WasShown("idea-1") || c.runs != 1 {
		t.Fatalf("not shown: %d runs", c.runs)
	}
	c.sv.showAgain("https://pr/9")
	if x := Shown("https://pr/9"); x == nil || x.Done {
		t.Fatalf("still counts as shown: %+v", x)
	}
	if c.cycle(); c.runs != 2 {
		t.Errorf("%d runs, want another one", c.runs)
	}
}

func TestOldShowsAreDeleted(t *testing.T) {
	home(t)
	for _, d := range []string{"old", "new"} {
		if err := os.MkdirAll(filepath.Join(showDir(), d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	then := time.Now().Add(-15 * 24 * time.Hour)
	if err := os.Chtimes(filepath.Join(showDir(), "old"), then, then); err != nil {
		t.Fatal(err)
	}
	sweepShows(time.Now())
	es, _ := os.ReadDir(showDir())
	if len(es) != 1 || es[0].Name() != "new" {
		t.Errorf("left: %v", es)
	}
}
