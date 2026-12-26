package auto

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The clock of a Docker machine is corrected while it runs, and the start time ps gives moves with it. The
// loop then took itself for dead and lost the reports it had to send.
func TestAStartDoesNotMoveWithTheClock(t *testing.T) {
	dir := t.TempDir()
	write := func(name, s string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("sys/kernel/random/boot_id", "b00t\n")
	write("7/stat", "7 (a) b) (c) S 1 7 7 0 -1 4194560 1 0 0 0 1 2 3 4 20 0 9 0 681838 100 200\n")
	write("8/stat", "8 (cut)\n")
	if got := bootStart(dir, 7); got != "boot:b00t:681838" {
		t.Errorf("start %q", got)
	}
	if got := bootStart(dir, 8) + bootStart(dir, 9); got != "" {
		t.Errorf("a start from nothing: %q", got)
	}
}

func TestAliveAsKnowsAProcessAgain(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no start time there")
	}
	pid := os.Getpid()
	if s := procStart(pid); s == "" || runtime.GOOS == "linux" && !strings.HasPrefix(s, ticksPrefix) || !AliveAs(pid, s) {
		t.Errorf("not itself: %q", s)
	}
	if _, err := exec.LookPath("ps"); err == nil && !AliveAs(pid, psStart(pid)) {
		t.Error("a start written by an older smithy does not count")
	}
	if AliveAs(pid, ticksPrefix+"b00t:1") || AliveAs(pid, "Mon Jan 1 00:00:00 2001") {
		t.Error("another process with this pid counts")
	}
}
