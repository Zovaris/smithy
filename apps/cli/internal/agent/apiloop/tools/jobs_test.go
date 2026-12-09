package tools

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/x/proc"
)

type fakeJob struct {
	id   string
	cmd  *exec.Cmd
	done chan struct{}
	mu   sync.Mutex
	out  strings.Builder
	code int
	stop bool
}

func (j *fakeJob) ID() string            { return j.id }
func (j *fakeJob) Done() <-chan struct{} { return j.done }
func (j *fakeJob) Stop()                 { j.mu.Lock(); j.stop = true; j.mu.Unlock(); proc.Kill(j.cmd) }
func (j *fakeJob) Status() (string, int, string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	select {
	case <-j.done:
		if j.stop {
			return "stopped", j.code, j.out.String()
		}
		return "done", j.code, j.out.String()
	default:
		return "running", 0, j.out.String()
	}
}

type lockedWriter struct{ j *fakeJob }

func (w lockedWriter) Write(p []byte) (int, error) {
	w.j.mu.Lock()
	defer w.j.mu.Unlock()
	return w.j.out.Write(p)
}

type fakeJobs struct {
	after time.Duration
	mu    sync.Mutex
	jobs  map[string]*fakeJob
}

func (f *fakeJobs) After() time.Duration { return f.after }
func (f *fakeJobs) Get(id string) Job {
	f.mu.Lock()
	defer f.mu.Unlock()
	if j, ok := f.jobs[id]; ok {
		return j
	}
	return nil
}
func (f *fakeJobs) Start(argv, env []string, dir, cmd string) Job {
	f.mu.Lock()
	defer f.mu.Unlock()
	j := &fakeJob{id: fmt.Sprintf("j%d", len(f.jobs)+1), done: make(chan struct{})}
	j.cmd = exec.CommandContext(context.Background(), argv[0], argv[1:]...)
	j.cmd.Dir = dir
	proc.Tree(j.cmd)
	j.cmd.Stdout, j.cmd.Stderr = lockedWriter{j}, lockedWriter{j}
	if err := j.cmd.Start(); err != nil {
		panic(err)
	}
	go func() {
		j.cmd.Wait()
		j.mu.Lock()
		j.code = j.cmd.ProcessState.ExitCode()
		j.mu.Unlock()
		close(j.done)
	}()
	f.jobs[j.id] = j
	return j
}

func TestShellMovesToABackgroundJob(t *testing.T) {
	s, _ := newSet(t)
	jobs := &fakeJobs{after: 100 * time.Millisecond, jobs: map[string]*fakeJob{}}
	ctx := WithJobs(context.Background(), jobs)
	out, err := s.Call(ctx, call("shell", map[string]any{"command": "echo quick"}))
	if err != nil || strings.TrimSpace(out) != "quick" {
		t.Fatalf("quick: %q %v", out, err)
	}
	start := time.Now()
	out, err = s.Call(ctx, call("shell", map[string]any{"command": "echo early; sleep 0.5; echo late"}))
	if err != nil || !strings.Contains(out, "background task j2") || !strings.Contains(out, "early") || time.Since(start) > 400*time.Millisecond {
		t.Fatalf("slow: %q %v after %s", out, err, time.Since(start))
	}
	if ok, why := s.Permit(context.Background(), call("job", map[string]any{"id": "j2"})); !ok {
		t.Fatalf("job tool: %s", why)
	}
	out, err = s.Call(ctx, call("job", map[string]any{"id": "j2", "wait": 5}))
	if err != nil || !strings.Contains(out, "j2 done, exit 0") || !strings.Contains(out, "late") {
		t.Fatalf("job wait: %q %v", out, err)
	}
	out, err = s.Call(ctx, call("shell", map[string]any{"command": "sleep 30", "background": true}))
	if err != nil || !strings.Contains(out, "background task j3") {
		t.Fatalf("background: %q %v", out, err)
	}
	out, err = s.Call(ctx, call("job", map[string]any{"id": "j3", "stop": true}))
	if err != nil || !strings.Contains(out, "j3 stopped") {
		t.Fatalf("stop: %q %v", out, err)
	}
	if _, err := s.Call(ctx, call("job", map[string]any{"id": "nope"})); err == nil {
		t.Fatal("unknown job")
	}
	if _, err := s.Call(context.Background(), call("job", map[string]any{"id": "j1"})); err == nil {
		t.Fatal("job tool outside the daemon")
	}
}
