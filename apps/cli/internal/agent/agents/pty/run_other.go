//go:build !unix

package pty

// Run is not available here: there are no pseudo-terminals to open.
func Run([]string, Options) (int, error) { return 1, ErrUnsupported }
