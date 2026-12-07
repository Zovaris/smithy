//go:build unix

package storage

import (
	"io/fs"
	"syscall"
)

// noFollow makes an open fail on a symlink, so a log truncate never leaves the smithy home.
const noFollow = syscall.O_NOFOLLOW

// onDisk is what fi takes on disk (its allocated blocks, as du counts them) and, for a file with
// more than one hard link, the key that counts it once.
func onDisk(fi fs.FileInfo) (int64, [2]uint64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return fi.Size(), [2]uint64{}, false
	}
	return int64(st.Blocks) * 512, [2]uint64{uint64(st.Dev), uint64(st.Ino)}, !fi.IsDir() && st.Nlink > 1 //nolint:unconvert // Dev and Ino differ in width by OS
}
