package ghx

import (
	"testing"

	"github.com/Zovaris/smithy/internal/ghx/ghxtest"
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
