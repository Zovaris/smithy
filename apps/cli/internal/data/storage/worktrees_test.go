package storage

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t", "GIT_CONFIG_GLOBAL=/dev/null")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

type fixture struct {
	repo, wts string
	lister    Lister
	prs       map[string]api.StoragePR
	busy      map[string]bool
}

func (f *fixture) path(branch string) string {
	return filepath.Join(f.wts, "repo-"+strings.ReplaceAll(branch, "/", "-"))
}

func (f *fixture) add(t *testing.T, branch, at string, commit bool) string {
	t.Helper()
	if at == "" {
		at = f.path(branch)
	}
	git(t, f.repo, "worktree", "add", "-q", "-b", branch, at, "origin/main")
	if commit {
		write(t, filepath.Join(at, strings.ReplaceAll(branch, "/", "-")+".txt"), 3000)
		git(t, at, "add", ".")
		git(t, at, "commit", "-qm", branch)
	}
	return at
}

func newFixture(t *testing.T) *fixture {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	origin := filepath.Join(root, "origin.git")
	git(t, root, "init", "-q", "--bare", "-b", "main", origin)
	repo := filepath.Join(root, "repo")
	git(t, root, "clone", "-q", origin, repo)
	write(t, filepath.Join(repo, "README"), 10)
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-qm", "init")
	git(t, repo, "push", "-q", "origin", "HEAD:main")
	git(t, repo, "fetch", "-q")
	git(t, repo, "remote", "set-head", "origin", "main")
	f := &fixture{repo: repo, wts: filepath.Join(root, "worktrees"), prs: map[string]api.StoragePR{}, busy: map[string]bool{}}
	f.lister = Lister{
		Run:      gitEnv{},
		PRs:      func(string) (map[string]api.StoragePR, error) { return f.prs, nil },
		Busy:     func(p string) bool { return f.busy[p] },
		Template: func(_, branch string) string { return f.path(branch) },
	}
	return f
}

// gitEnv runs git without the user's config, so a global hook or signing key cannot get in.
type gitEnv struct{}

func (gitEnv) Output(dir, name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	return cmd.Output()
}

var _ ghx.Runner = gitEnv{}

func find(r api.StorageRepo, path string) *api.StorageWorktree {
	for i := range r.Worktrees {
		if r.Worktrees[i].Path == path {
			return &r.Worktrees[i]
		}
	}
	return nil
}

func TestListWorktrees(t *testing.T) {
	f := newFixture(t)
	ff := f.add(t, "feat/ff", "", true)
	git(t, ff, "push", "-q", "origin", "HEAD:main")
	git(t, f.repo, "fetch", "-q")
	sq := f.add(t, "feat/squashed", "", true)
	f.prs["feat/squashed"] = api.StoragePR{Number: 7, State: "MERGED", URL: "https://x/pull/7"}
	open := f.add(t, "feat/open", "", true)
	f.prs["feat/open"] = api.StoragePR{Number: 8, State: "OPEN"}
	fresh := f.add(t, "feat/fresh", "", false)
	agent := f.add(t, "worktree-agent-1", filepath.Join(f.repo, ".claude", "worktrees", "agent-1"), true)
	dirty := f.add(t, "feat/dirty", "", true)
	f.prs["feat/dirty"] = api.StoragePR{Number: 9, State: "MERGED"}
	write(t, filepath.Join(dirty, "scratch.txt"), 10)

	r := f.lister.List(f.repo)
	if r.Error != "" || len(r.Worktrees) != 6 || r.Name != "repo" {
		t.Fatalf("list = %+v", r)
	}
	if find(r, f.repo) != nil {
		t.Fatal("the main checkout is listed")
	}
	cases := []struct {
		path, kind      string
		merged, dirtyWt bool
	}{
		{ff, "smithy", true, false}, {sq, "smithy", true, false}, {open, "smithy", false, false},
		{fresh, "smithy", false, false}, {agent, "agent", false, false}, {dirty, "smithy", true, true},
	}
	for _, c := range cases {
		w := find(r, c.path)
		if w == nil {
			t.Fatalf("%s not listed", c.path)
		}
		if w.Kind != c.kind || w.Merged != c.merged || w.Dirty != c.dirtyWt || w.Bytes <= 0 || w.Branch == "" {
			t.Errorf("%s = %+v, want kind %s merged %v dirty %v", filepath.Base(c.path), *w, c.kind, c.merged, c.dirtyWt)
		}
	}
	if w := find(r, sq); w.PR == nil || w.PR.Number != 7 {
		t.Errorf("squashed PR = %+v", w.PR)
	}
}

func TestRemoveRefusesWhatIsNotAListedWorktree(t *testing.T) {
	f := newFixture(t)
	wt := f.add(t, "feat/x", "", true)
	outside := t.TempDir()
	write(t, filepath.Join(outside, "keep"), 10)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(f.repo, link); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"", f.repo, f.repo + "/", wt + "/../../repo", outside, link, filepath.Dir(f.repo), "/", wt + "/sub"} {
		if _, err := f.lister.Remove(f.repo, p, true); err == nil {
			t.Fatalf("removed %q", p)
		}
	}
	if _, err := os.Stat(filepath.Join(outside, "keep")); err != nil {
		t.Fatal("touched a folder that is no worktree")
	}
	if _, err := os.Stat(filepath.Join(f.repo, "README")); err != nil {
		t.Fatal("touched the main checkout")
	}
	if _, err := f.lister.Remove(outside, wt, true); err == nil {
		t.Fatal("removed a worktree through a repo that is not its own")
	}
}

func TestRemoveDirtyNeedsForce(t *testing.T) {
	f := newFixture(t)
	wt := f.add(t, "feat/dirty", "", true)
	write(t, filepath.Join(wt, "wip.go"), 2000)
	if _, err := f.lister.Remove(f.repo, wt, false); !errors.Is(err, ErrDirty) {
		t.Fatalf("err = %v, want ErrDirty", err)
	}
	if _, err := os.Stat(filepath.Join(wt, "wip.go")); err != nil {
		t.Fatal("dirty worktree removed without force")
	}
	n, err := f.lister.Remove(f.repo, wt, true)
	if err != nil || n <= 0 {
		t.Fatalf("forced remove: %d, %v", n, err)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Fatal("worktree still there")
	}
}

func TestRemoveRefusesBusyAndLocked(t *testing.T) {
	f := newFixture(t)
	busy := f.add(t, "feat/busy", "", true)
	f.busy[busy] = true
	if _, err := f.lister.Remove(f.repo, busy, true); !errors.Is(err, ErrBusy) {
		t.Fatalf("busy: %v", err)
	}
	locked := f.add(t, "feat/locked", "", true)
	git(t, f.repo, "worktree", "lock", locked)
	if _, err := f.lister.Remove(f.repo, locked, true); !errors.Is(err, ErrLocked) {
		t.Fatalf("locked: %v", err)
	}
	here := f.add(t, "feat/here", "", true)
	f.lister.Here = filepath.Join(here, "sub")
	if _, err := f.lister.Remove(f.repo, here, true); !errors.Is(err, ErrBusy) {
		t.Fatalf("here: %v", err)
	}
}

// A worktree entry planted in .git/worktrees (an unpacked repo can carry one) whose folder's .git
// does not point back at it is never removed, even forced.
func TestRemoveRefusesAForgedWorktreeEntry(t *testing.T) {
	f := newFixture(t)
	victim := filepath.Join(filepath.Dir(f.repo), "victim")
	write(t, filepath.Join(victim, "precious.txt"), 100)
	meta := filepath.Join(f.repo, ".git", "worktrees", "evil")
	if err := os.MkdirAll(meta, 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(meta, "gitdir"), []byte(filepath.Join(victim, ".git")+"\n"), 0o600)
	os.WriteFile(filepath.Join(meta, "HEAD"), []byte(git(t, f.repo, "rev-parse", "HEAD")+"\n"), 0o600)
	os.WriteFile(filepath.Join(meta, "commondir"), []byte("../..\n"), 0o600)
	os.WriteFile(filepath.Join(victim, ".git"), []byte("gitdir: "+filepath.Join(f.repo, ".git", "worktrees", "other")+"\n"), 0o600)
	if _, err := f.lister.Remove(f.repo, victim, true); err == nil {
		t.Fatal("removed a folder whose .git does not point back at the entry")
	}
	if _, err := os.Stat(filepath.Join(victim, "precious.txt")); err != nil {
		t.Fatal("the forged entry's folder was deleted")
	}
	if !holdsTop("/", f.repo) || !holdsTop(filepath.Dir(f.repo), f.repo) || holdsTop(f.path("feat/x"), f.repo) {
		t.Fatal("holdsTop")
	}
}

// A merged PR of another commit (a fork's branch, or an old PR on a reused name) does not make a
// worktree merged; the unattended sweep also keeps one holding ignored files.
func TestMergedNeedsThePRsCommitAndStrictKeepsIgnored(t *testing.T) {
	f := newFixture(t)
	reused := f.add(t, "fix", "", true)
	f.prs["fix"] = api.StoragePR{Number: 3, State: "MERGED", Head: strings.Repeat("d", 40)}
	same := f.add(t, "feat/same", "", true)
	f.prs["feat/same"] = api.StoragePR{Number: 4, State: "MERGED", Head: git(t, same, "rev-parse", "HEAD")}
	env := f.add(t, "feat/env", "", true)
	write(t, filepath.Join(env, ".gitignore"), 0)
	os.WriteFile(filepath.Join(env, ".gitignore"), []byte(".env\n"), 0o600)
	git(t, env, "add", ".gitignore")
	git(t, env, "commit", "-qm", "ignore")
	write(t, filepath.Join(env, ".env"), 20)
	f.prs["feat/env"] = api.StoragePR{State: "MERGED"}
	r := f.lister.List(f.repo)
	if find(r, reused).Merged || !find(r, same).Merged || !find(r, env).Merged || find(r, env).Dirty {
		t.Fatalf("merged flags: %+v", r.Worktrees)
	}
	got := f.lister.RemoveMerged(f.repo, true)
	if got.Removed != 1 || len(got.Kept) != 1 || !strings.Contains(got.Kept[0], "ignored") {
		t.Fatalf("strict sweep = %+v", got)
	}
	if _, err := os.Stat(filepath.Join(env, ".env")); err != nil {
		t.Fatal("the sweep removed a worktree holding an ignored .env")
	}
}

func TestRemoveMergedKeepsDirtyLockedAndOpen(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, "feat/a", "", true)
	b := f.add(t, "feat/b", "", true)
	dirty := f.add(t, "feat/dirty", "", true)
	locked := f.add(t, "feat/locked", "", true)
	open := f.add(t, "feat/open", "", true)
	for _, br := range []string{"feat/a", "feat/b", "feat/dirty", "feat/locked"} {
		f.prs[br] = api.StoragePR{State: "MERGED"}
	}
	f.prs["feat/open"] = api.StoragePR{State: "OPEN"}
	write(t, filepath.Join(dirty, "wip"), 10)
	git(t, f.repo, "worktree", "lock", locked)
	got := f.lister.RemoveMerged(f.repo, false)
	if got.Removed != 2 || got.Freed <= 0 {
		t.Fatalf("RemoveMerged = %+v", got)
	}
	for _, p := range []string{a, b} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s kept", p)
		}
	}
	for _, p := range []string{dirty, locked, open} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("%s removed", p)
		}
	}
	if len(got.Kept) != 2 || !slices.ContainsFunc(got.Kept, func(s string) bool { return strings.Contains(s, "uncommitted") }) {
		t.Fatalf("kept = %q, want the dirty and the locked one with why", got.Kept)
	}
}
