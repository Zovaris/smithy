package daemon

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/work/tasktree"
)

func sessionStatus(sv *Server, id string) string {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if l := sv.sessions[id]; l != nil {
		return l.s.Status
	}
	return ""
}

func TestPickUpShowsSessionsOtherProcessesWrite(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	p := filepath.Join(t.TempDir(), "s.db")
	sv, _ := newTest(t, p)
	other, err := store.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	end := tasktree.Announce(other, tasktree.Start{ID: "t-1", Agent: "claude", Title: "Fix the login", Dir: t.TempDir()})
	if err := sv.PickUp(); err != nil {
		t.Fatal(err)
	}
	if got := sessionStatus(sv, "t-1"); got != StatusWorking {
		t.Fatalf("spawned session = %q", got)
	}
	sv.Append(KindSessionStatus, "nobody", map[string]string{"status": "done"})
	end(tasktree.StatusCancelled)
	if err := sv.PickUp(); err != nil {
		t.Fatal(err)
	}
	if got := sessionStatus(sv, "t-1"); got != tasktree.StatusCancelled {
		t.Fatalf("after cancel = %q", got)
	}
}

func TestRestartKeepsSessionsOfALiveRunner(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	p := filepath.Join(t.TempDir(), "s.db")
	st, err := store.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Skip("no true")
	}
	tasktree.Announce(st, tasktree.Start{ID: "t-live", Agent: "claude", PID: os.Getpid()})
	tasktree.Announce(st, tasktree.Start{ID: "t-dead", Agent: "claude", PID: gone.Process.Pid})
	st.Close()
	sv, _ := newTest(t, p)
	if got := sessionStatus(sv, "t-live"); got != StatusWorking {
		t.Errorf("a live runner's session = %q", got)
	}
	if got := sessionStatus(sv, "t-dead"); got != StatusFailed {
		t.Errorf("a dead runner's session = %q", got)
	}
}

func TestRestartFailsASessionWhosePidWasReused(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	p := filepath.Join(t.TempDir(), "s.db")
	st, err := store.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	tasktree.Announce(st, tasktree.Start{ID: "t-old", Agent: "claude", PID: os.Getpid(), Start: "Mon Jan  1 00:00:00 2001"})
	st.Close()
	sv, _ := newTest(t, p)
	if got := sessionStatus(sv, "t-old"); got != StatusFailed {
		t.Errorf("a reused pid kept the session = %q", got)
	}
}
