package daemon

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func storageCmd(t *testing.T, url string, in string, tty bool, args ...string) (int, string, string) {
	t.Helper()
	var out, errw bytes.Buffer
	code := StorageCmd(args, StorageEnv{
		Client: func() (*Client, error) { return &Client{Base: url, Token: testToken}, nil },
		In:     strings.NewReader(in), TTY: tty, Out: &out, Err: &errw,
	})
	return code, out.String(), errw.String()
}

func TestStorageCmdShowsTheBreakdown(t *testing.T) {
	_, url, home := storageHome(t)
	code, out, errs := storageCmd(t, url, "", false)
	if code != 0 || !strings.Contains(out, home) || !strings.Contains(out, "Archived sessions") || !strings.Contains(out, "1 older than 30 days") || !strings.Contains(out, "smithy storage clean sessions") {
		t.Fatalf("%d\n%s\n%s", code, out, errs)
	}
	if code, out, _ := storageCmd(t, url, "", false, "--json"); code != 0 || !strings.Contains(out, `"parts"`) {
		t.Fatalf("--json: %d %s", code, out)
	}
}

func TestStorageCmdCleanAsksOnce(t *testing.T) {
	sv, url, home := storageHome(t)
	if code, _, errs := storageCmd(t, url, "", false, "clean", "logs"); code != 1 || !strings.Contains(errs, "--yes") {
		t.Fatalf("no terminal, no --yes: %d %s", code, errs)
	}
	if code, out, _ := storageCmd(t, url, "n\n", true, "clean", "logs"); code != 0 || !strings.Contains(out, "kept") {
		t.Fatalf("answered no: %d %s", code, out)
	}
	if fi, _ := os.Stat(filepath.Join(home, "daemon.log")); fi.Size() == 0 {
		t.Fatal("cleared after a no")
	}
	code, out, errs := storageCmd(t, url, "y\n", true, "clean", "logs")
	if code != 0 || !strings.Contains(out, "[y/N]") || !strings.Contains(out, "freed") {
		t.Fatalf("answered yes: %d %s %s", code, out, errs)
	}
	if code, out, _ := storageCmd(t, url, "", false, "clean", "sessions", "--days", "0", "--yes"); code != 0 || !strings.Contains(out, "freed") {
		t.Fatalf("--yes: %d %s", code, out)
	}
	if _, ok := sv.session("s-0000000000a2"); ok {
		t.Fatal("--days 0 kept a recent archived session")
	}
	if code, _, _ := storageCmd(t, url, "", false, "clean", "everything", "--yes"); code != 2 {
		t.Fatalf("bad action: %d", code)
	}
}

func TestStorageCmdDirtyWorktreeNeedsASecondYes(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	sv, url, _ := storageHome(t)
	sv.StoragePRs = func(string) (map[string]api.StoragePR, error) { return nil, nil }
	root, _ := filepath.EvalSymlinks(t.TempDir())
	repo := filepath.Join(root, "repo")
	os.MkdirAll(repo, 0o700)
	storageGit(t, repo, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(repo, "README"), []byte("x"), 0o600)
	storageGit(t, repo, "add", ".")
	storageGit(t, repo, "commit", "-qm", "init")
	wip := filepath.Join(root, "worktrees", "repo-feat-wip")
	storageGit(t, repo, "worktree", "add", "-q", "-b", "feat/wip", wip)
	os.WriteFile(filepath.Join(wip, "wip.txt"), []byte("unsaved"), 0o600)
	if _, err := AddProject(repo, false); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := storageCmd(t, url, "", false, "worktrees"); code != 0 || !strings.Contains(out, "feat/wip") || !strings.Contains(out, "uncommitted") {
		t.Fatalf("list: %d %s", code, out)
	}
	if code, _, errs := storageCmd(t, url, "", false, "worktrees", "rm", wip, "--yes"); code != 1 || !strings.Contains(errs, "--force") {
		t.Fatalf("dirty with --yes alone: %d %s", code, errs)
	}
	if code, out, _ := storageCmd(t, url, "y\nn\n", true, "worktrees", "rm", wip); code != 0 || !strings.Contains(out, "Delete anyway") {
		t.Fatalf("second question answered no: %d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(wip, "wip.txt")); err != nil {
		t.Fatal("removed after the second no")
	}
	if code, out, errs := storageCmd(t, url, "y\ny\n", true, "worktrees", "rm", wip); code != 0 || !strings.Contains(out, "freed") {
		t.Fatalf("two yeses: %d %s %s", code, out, errs)
	}
	if _, err := os.Stat(wip); !os.IsNotExist(err) {
		t.Fatal("kept after two yeses")
	}
	if code, _, errs := storageCmd(t, url, "", false, "worktrees", "rm", root, "--yes", "--force"); code != 1 || !strings.Contains(errs, "not a listed worktree") {
		t.Fatalf("a folder that is no worktree: %d %s", code, errs)
	}
}
