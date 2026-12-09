//go:build !windows

package daemon

import "syscall"

// fileLimitTarget is the open-file soft limit the daemon asks for: each live session holds
// pipes, sockets and files, and macOS starts processes at 256.
const fileLimitTarget = 4096

// RaiseFileLimit lifts the open-file soft limit to fileLimitTarget, capped at the hard limit,
// and returns the soft limit in force; it never lowers it.
func RaiseFileLimit() uint64 {
	var l syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &l); err != nil {
		return 0
	}
	if want := min(uint64(fileLimitTarget), uint64(l.Max)); uint64(l.Cur) < want {
		l.Cur = want
		_ = syscall.Setrlimit(syscall.RLIMIT_NOFILE, &l)
		_ = syscall.Getrlimit(syscall.RLIMIT_NOFILE, &l)
	}
	return uint64(l.Cur)
}
