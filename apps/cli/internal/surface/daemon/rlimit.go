//go:build !windows

package daemon

import "syscall"

const fileLimitTarget = 4096

// RaiseFileLimit lifts the open-file soft limit to fileLimitTarget, capped at the hard limit,
// and returns the soft limit in force; it never lowers it.
func RaiseFileLimit() uint64 {
	var l syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &l); err != nil {
		return 0
	}
	if want := min(uint64(fileLimitTarget), l.Max); l.Cur < want {
		l.Cur = want
		_ = syscall.Setrlimit(syscall.RLIMIT_NOFILE, &l)
		_ = syscall.Getrlimit(syscall.RLIMIT_NOFILE, &l)
	}
	return l.Cur
}
