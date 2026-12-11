//go:build !windows

package tasktree

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

func stop(pid int) error { return syscall.Kill(-pid, syscall.SIGTERM) }

// Ancestors is this process's pid, its session and process group ids (a runner starts its own
// session, so a child that left the parent chain still shares it unless it made a new session),
// then its parents' pids up to init, as ps reports them.
func Ancestors() []int {
	out := []int{os.Getpid(), syscall.Getpgrp()}
	if sid, _, errno := syscall.Syscall(syscall.SYS_GETSID, 0, 0, 0); errno == 0 {
		out = append(out, int(sid))
	}
	pid := os.Getppid()
	for range 64 {
		if pid <= 1 {
			break
		}
		out = append(out, pid)
		b, err := exec.Command("ps", "-o", "ppid=", "-p", strconv.Itoa(pid)).Output()
		if err != nil {
			break
		}
		next, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil || next == pid {
			break
		}
		pid = next
	}
	return out
}
