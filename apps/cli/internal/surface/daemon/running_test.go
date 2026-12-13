package daemon

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
)

// deadPID is the pid of a process that has exited and been reaped.
func deadPID(t *testing.T) int {
	t.Helper()
	if _, err := exec.LookPath("true"); err != nil {
		t.Skip("no true:", err)
	}
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid
}

// closedAddr is a loopback address with nothing listening on it.
func closedAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return addr
}

// A daemon.json left in a volume by a container that is gone must not block the next start,
// whatever process now owns the pid it names.
func TestStaleDaemonInfoDoesNotBlockStart(t *testing.T) {
	dead := deadPID(t)
	ppid := os.Getppid()
	cases := []struct {
		name string
		info Info
	}{
		{"dead pid", Info{PID: dead, Addr: closedAddr(t)}},
		{"live unrelated pid, no start time", Info{PID: ppid, Addr: closedAddr(t)}},
		{"live unrelated pid, matching start time", Info{PID: ppid, PIDStart: auto.ProcStart(ppid), Addr: closedAddr(t)}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("SMITHY_HOME", t.TempDir())
			if err := WriteInfo(c.info); err != nil {
				t.Fatal(err)
			}
			if i := Running(); i != nil {
				t.Fatalf("stale daemon.json read as a running daemon: %+v", i)
			}
			discardStaleInfo()
			if i, _ := ReadInfo(); i != nil {
				t.Fatal("stale daemon.json not removed")
			}
		})
	}
}

// helloServer answers /v1/hello as a smithy daemon and returns its address, the way a running
// daemon's loopback listener does.
func helloServer(t *testing.T) string {
	t.Helper()
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/hello" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"smithy":true,"version":"test"}`))
	}))
	t.Cleanup(hs.Close)
	return strings.TrimPrefix(hs.URL, "http://")
}

// A real daemon keeps refusing a second start.
func TestRunningDaemonRefusesSecondStart(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	pid := os.Getpid()
	if err := WriteInfo(Info{PID: pid, PIDStart: auto.ProcStart(pid), Addr: helloServer(t)}); err != nil {
		t.Fatal(err)
	}
	if i := Running(); i == nil {
		t.Fatal("a real running daemon is not seen")
	}
	if code := Main(nil, nil); code != 1 {
		t.Fatalf("second start exited %d, want 1 (refused)", code)
	}
}
