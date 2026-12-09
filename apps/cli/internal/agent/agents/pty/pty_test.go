//go:build unix

package pty

import (
	"bytes"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

type states struct {
	mu  sync.Mutex
	got []string
}

func (s *states) add(st string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.got = append(s.got, st)
}

func (s *states) list() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.got...)
}

func needPTY(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("no pty on windows")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
}

func TestRunGivesTheChildATerminalAndTypesThePrompt(t *testing.T) {
	needPTY(t)
	var out bytes.Buffer
	var st states
	rc, err := Run([]string{"sh", "-c", `[ -t 0 ] && [ -t 1 ] && echo tty; read line; echo "got:$line"`}, Options{
		Prompt: "hello", Out: &out, Notify: st.add, Timeout: 10 * time.Second,
	})
	if err != nil || rc != 0 {
		t.Fatalf("rc=%d err=%v out=%q", rc, err, out.String())
	}
	if !strings.Contains(out.String(), "tty") || !strings.Contains(out.String(), "got:hello") {
		t.Errorf("out = %q", out.String())
	}
	got := st.list()
	if len(got) < 2 || got[0] != Working || got[len(got)-1] != Done {
		t.Errorf("states = %v", got)
	}
}

func TestRunReportsWaitingOnAPermissionPromptThenWorking(t *testing.T) {
	needPTY(t)
	var out bytes.Buffer
	var st states
	script := `printf 'Allow this tool to run? (y/n) '; read a; echo ok:$a`
	rc, err := Run([]string{"sh", "-c", script}, Options{Out: &out, Notify: st.add, Heuristic: true, Timeout: 10 * time.Second,
		Reply: func(s string) string { return "y\r" }})
	if err != nil || rc != 0 {
		t.Fatalf("rc=%d err=%v out=%q", rc, err, out.String())
	}
	got := strings.Join(st.list(), ",")
	if !strings.Contains(got, "working,waiting,working,done") {
		t.Errorf("states = %s (out %q)", got, out.String())
	}
}

func TestRunReturnsTheExitCodeAndStillSaysDone(t *testing.T) {
	needPTY(t)
	var st states
	rc, err := Run([]string{"sh", "-c", "exit 3"}, Options{Out: &bytes.Buffer{}, Notify: st.add, Timeout: 10 * time.Second})
	if err != nil || rc != 3 {
		t.Errorf("rc=%d err=%v", rc, err)
	}
	if got := st.list(); got[len(got)-1] != Done {
		t.Errorf("states = %v", got)
	}
}

func TestRunStopsAChildPastTheTimeout(t *testing.T) {
	needPTY(t)
	start := time.Now()
	rc, _ := Run([]string{"sh", "-c", "sleep 30"}, Options{Out: &bytes.Buffer{}, Timeout: 300 * time.Millisecond})
	if rc != 124 || time.Since(start) > 10*time.Second {
		t.Errorf("rc=%d after %v", rc, time.Since(start))
	}
}

func TestRunPassesTheEnvironmentAndDir(t *testing.T) {
	needPTY(t)
	var out bytes.Buffer
	dir := t.TempDir()
	rc, err := Run([]string{"sh", "-c", "pwd; echo $SMITHY_X"}, Options{Dir: dir, Env: append(os.Environ(), "SMITHY_X=seen"), Out: &out, Timeout: 10 * time.Second})
	if err != nil || rc != 0 || !strings.Contains(out.String(), "seen") {
		t.Errorf("rc=%d err=%v out=%q", rc, err, out.String())
	}
}
