package daemon

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
)

func TestStateReportsVersion(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	sv.Version = "v9.9.9"
	res := do(t, "GET", hs.URL+"/v1/state", "", auth)
	defer res.Body.Close()
	var st State
	if err := json.NewDecoder(res.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	if st.Version != "v9.9.9" {
		t.Fatalf("state version = %q, want v9.9.9", st.Version)
	}
}

func TestIdleCountsOpenStreams(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	if n := sv.Clients(); n != 0 {
		t.Fatalf("clients before any stream = %d", n)
	}
	c, err := liveDial(t, hs.URL, "?ticket="+ticketFor(t, hs.URL, auth), nil)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return sv.Clients() == 1 })
	c.Close()
	waitFor(t, func() bool { return sv.Clients() == 0 })
}

// namedProcess starts a stand-in process whose executable is named name, so ps reports it as
// name. The stand-in is testdata/sleeper, built once per test; with "ignore-term" it ignores
// SIGTERM. It returns the pid and a channel closed once the process is reaped.
func namedProcess(t *testing.T, name string, args ...string) (int, <-chan struct{}) {
	t.Helper()
	dst := filepath.Join(t.TempDir(), name)
	if out, err := exec.Command("go", "build", "-o", dst, "./testdata/sleeper").CombinedOutput(); err != nil {
		t.Fatalf("build the stand-in: %v\n%s", err, out)
	}
	cmd := exec.Command(dst, args...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	pid := cmd.Process.Pid
	waitFor(t, func() bool { return auto.ProcStart(pid) != "" })
	return pid, exited
}

// A healthy smithy daemon is stopped: SIGTERM, exit, daemon.json removed.
func TestStopEndsTheDaemonProcess(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	pid, exited := namedProcess(t, "smithy-daemon")
	if err := WriteInfo(Info{PID: pid, PIDStart: auto.ProcStart(pid), Addr: helloServer(t)}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := Stop(&out); code != 0 {
		t.Fatalf("Stop = %d: %s", code, out.String())
	}
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("process still running after Stop")
	}
	if !strings.Contains(out.String(), "stopped") {
		t.Fatalf("Stop output %q does not say it stopped", out.String())
	}
	if i, _ := ReadInfo(); i != nil {
		t.Fatal("daemon.json left behind after stop")
	}
}

// A hung smithy daemon (pid alive, nothing answers at its address) is still stopped.
func TestStopKillsAHungSmithyDaemon(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	pid, exited := namedProcess(t, "smithy-hung")
	if err := WriteInfo(Info{PID: pid, PIDStart: auto.ProcStart(pid), Addr: closedAddr(t)}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := Stop(&out); code != 0 {
		t.Fatalf("Stop = %d: %s", code, out.String())
	}
	select {
	case <-exited:
	case <-time.After(10 * time.Second):
		t.Fatal("hung daemon still running after Stop")
	}
	if i, _ := ReadInfo(); i != nil {
		t.Fatal("daemon.json left behind after stopping a hung daemon")
	}
}

// A smithy daemon that ignores SIGTERM is killed after the grace period.
func TestStopKillsADaemonThatIgnoresSIGTERM(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	armed := filepath.Join(t.TempDir(), "armed")
	pid, exited := namedProcess(t, "smithy-stubborn", "ignore-term", armed)
	waitFor(t, func() bool { _, err := os.Stat(armed); return err == nil })
	if err := WriteInfo(Info{PID: pid, PIDStart: auto.ProcStart(pid), Addr: closedAddr(t)}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := Stop(&out); code != 0 {
		t.Fatalf("Stop = %d: %s", code, out.String())
	}
	select {
	case <-exited:
	case <-time.After(time.Second):
		t.Fatal("process still running after Stop returned")
	}
	if !strings.Contains(out.String(), "killed") {
		t.Fatalf("Stop output %q does not say it was killed", out.String())
	}
}

// A live process that is not smithy is never signaled, even when the recorded address answers.
func TestStopNeverSignalsAnUnrelatedProcess(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	pid, exited := namedProcess(t, "sleep")
	if err := WriteInfo(Info{PID: pid, PIDStart: auto.ProcStart(pid), Addr: helloServer(t)}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := Stop(&out); code != 0 {
		t.Fatalf("Stop = %d: %s", code, out.String())
	}
	select {
	case <-exited:
		t.Fatal("an unrelated process was signaled")
	default:
	}
	if !auto.Alive(pid) {
		t.Fatal("an unrelated process was killed")
	}
	if !strings.Contains(out.String(), "not signaled") {
		t.Fatalf("Stop output %q does not say it left the pid alone", out.String())
	}
	if i, _ := ReadInfo(); i != nil {
		t.Fatal("stale daemon.json left behind")
	}
}

// A daemon.json whose pid is gone is removed; nothing is signaled.
func TestStopWithAGonePidRemovesDaemonInfo(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	if err := WriteInfo(Info{PID: deadPID(t), Addr: closedAddr(t)}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := Stop(&out); code != 0 {
		t.Fatalf("Stop = %d: %s", code, out.String())
	}
	if i, _ := ReadInfo(); i != nil {
		t.Fatal("daemon.json for a gone pid left behind")
	}
}

func TestStopWithNoDaemon(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	var out bytes.Buffer
	if code := Stop(&out); code != 0 {
		t.Fatalf("Stop with nothing running = %d", code)
	}
	if !strings.Contains(out.String(), "no daemon running") {
		t.Fatalf("output %q", out.String())
	}
}

func TestEnsureReusesOrStarts(t *testing.T) {
	live := &Info{PID: 1, Addr: "127.0.0.1:7477"}
	started := 0
	start := func() (*Info, error) { started++; return &Info{PID: 2, Addr: "127.0.0.1:7478"}, nil }
	i, fresh, err := Ensure(func() *Info { return live }, start)
	if err != nil || i != live || fresh || started != 0 {
		t.Fatalf("with a live daemon: %v %v %v, started %d", i, fresh, err, started)
	}
	i, fresh, err = Ensure(func() *Info { return nil }, start)
	if err != nil || i == nil || i.PID != 2 || !fresh || started != 1 {
		t.Fatalf("with none: %v %v %v, started %d", i, fresh, err, started)
	}
	_, _, err = Ensure(func() *Info { return nil }, func() (*Info, error) { return nil, errors.New("boom") })
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("start error not returned: %v", err)
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("condition not reached in 3s")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
