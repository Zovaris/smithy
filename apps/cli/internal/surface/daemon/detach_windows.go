//go:build windows

package daemon

import (
	"os"
	"os/exec"
	"syscall"
)

func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

// terminate ends pid; Windows has no SIGTERM for another process.
func terminate(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Kill()
}

// killHard is terminate: on Windows there is no gentler step to escalate from.
func killHard(pid int) error { return terminate(pid) }

// procName is "" on Windows: the process name is not read here, so identity falls back to the
// daemon's hello answer (see identifiedAsSmithy).
func procName(int) string { return "" }
