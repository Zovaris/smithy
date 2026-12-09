//go:build !windows

package tasktree

import (
	"os/exec"
	"syscall"
)

func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

func stop(pid int) error { return syscall.Kill(-pid, syscall.SIGTERM) }
