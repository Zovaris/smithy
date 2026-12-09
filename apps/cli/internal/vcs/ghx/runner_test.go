package ghx

import (
	"runtime"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx/ghxtest"
)

func TestGitTrimsAndRecords(t *testing.T) {
	t.Parallel()
	f := &ghxtest.Fake{Replies: map[string]ghxtest.Reply{"git branch --show-current": {Out: " main\n"}}}
	if got, err := Git(f, "/r", "branch", "--show-current"); err != nil || got != "main" {
		t.Fatalf("Git = %q, %v", got, err)
	}
	if GitOK(f, "/r", "status") {
		t.Fatal("GitOK with no reply = true")
	}
	if c := f.Calls(); len(c) != 2 || c[1] != "git status" {
		t.Fatalf("calls = %q", c)
	}
}

func TestExecRunsInDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, err := Git(Exec{}, dir, "init", "-q"); err != nil {
		t.Fatal(err)
	}
	if !GitOK(Exec{}, dir, "rev-parse", "--git-dir") {
		t.Fatal("rev-parse in a fresh repo failed")
	}
}

// Not parallel: it shortens the shared Timeout while no other test runs.
func TestRunsStopAtTheTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sleep")
	}
	old := Timeout
	Timeout = 200 * time.Millisecond
	t.Cleanup(func() { Timeout = old })
	start := time.Now()
	if _, err := (Exec{}).Output("", "sleep", "30"); err == nil {
		t.Fatal("Exec: a hung run succeeded")
	}
	if _, err := Run("sleep", "30"); err == nil {
		t.Fatal("Run: a hung run succeeded")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("two hung runs took %v", d)
	}
}
