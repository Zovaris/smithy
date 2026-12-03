// Package fsx holds the small file helpers shared across packages: atomic writes and existence checks.
package fsx

import (
	"os"
	"path/filepath"
)

// WriteAtomic writes b to path through a unique temp file in the same folder, renamed into place,
// creating the folder (0700) when missing; the file ends with mode perm.
func WriteAtomic(path string, b []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Chmod(perm)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

// Exists reports whether p names anything on disk.
func Exists(p string) bool {
	_, err := os.Stat(p)
	return p != "" && err == nil
}

// IsDir reports whether p is a folder.
func IsDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}
