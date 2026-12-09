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

// Ancestors is this process's pid and its parents' up to init, as ps reports them.
func Ancestors() []int {
	out := []int{os.Getpid()}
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
