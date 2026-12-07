//go:build !unix

package storage

import "io/fs"

const noFollow = 0

func onDisk(fi fs.FileInfo) (int64, [2]uint64, bool) { return fi.Size(), [2]uint64{}, false }
