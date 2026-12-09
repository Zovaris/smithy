//go:build !linux && !darwin

package pty

import "os"

func open() (master, slave *os.File, err error) { return nil, nil, ErrUnsupported }
