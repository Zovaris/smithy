package tasktree

import (
	"os"
	"os/exec"
	"path/filepath"
)

// Proc launches each task as a detached `<Exe> spawn-run <id>`, so a task outlives the
// command that spawned it and the daemon; Running reports whether a pid still runs.
type Proc struct {
	Exe     string
	Dir     string
	Running func(pid int) bool
}

// Start runs the task's runner in its own session, its output in <Dir>/<id>.runner.log.
func (p Proc) Start(t Task) (int, error) {
	if err := os.MkdirAll(p.Dir, 0o700); err != nil {
		return 0, err
	}
	out, err := os.OpenFile(filepath.Join(p.Dir, t.ID+".runner.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return 0, err
	}
	defer out.Close()
	cmd := exec.Command(p.Exe, "spawn-run", t.ID)
	cmd.Dir = t.Cwd
	cmd.Stdout, cmd.Stderr = out, out
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	go func() { _ = cmd.Wait() }()
	return pid, nil
}

// Stop ends the runner and the agent it started.
func (p Proc) Stop(t Task) error {
	if t.PID <= 0 {
		return nil
	}
	return stop(t.PID)
}

// Alive reports whether pid runs (true when Running is unset).
func (p Proc) Alive(pid int) bool { return p.Running == nil || p.Running(pid) }
