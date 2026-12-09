//go:build !windows

package daemon

import (
	"syscall"
	"testing"
)

func TestRaiseFileLimit(t *testing.T) {
	var before syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &before); err != nil {
		t.Skip(err)
	}
	defer syscall.Setrlimit(syscall.RLIMIT_NOFILE, &before)
	low := before
	low.Cur = min(256, before.Max)
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &low); err != nil {
		t.Skip(err)
	}
	got := RaiseFileLimit()
	var after syscall.Rlimit
	syscall.Getrlimit(syscall.RLIMIT_NOFILE, &after)
	want := min(uint64(fileLimitTarget), uint64(before.Max))
	if uint64(after.Cur) < want || uint64(got) != uint64(after.Cur) {
		t.Errorf("soft limit %d (reported %d), want at least %d", after.Cur, got, want)
	}
}
