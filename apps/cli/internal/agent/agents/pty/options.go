package pty

import (
	"errors"
	"io"
	"time"
)

// Options is one PTY run.
type Options struct {
	Dir     string
	Env     []string
	Prompt  string
	Out     io.Writer
	Timeout time.Duration
	// Notify gets each state change: working at the start, waiting and working again around a
	// permission prompt (when Heuristic), done when the child ends.
	Notify func(state string)
	// Heuristic reads permission prompts off the output; leave it off when the harness has real
	// hooks, which report waiting themselves.
	Heuristic bool
	// Reply, when set, is typed after a permission prompt; nil leaves the prompt to a person or the timeout.
	Reply func(prompt string) string
}

// ErrUnsupported is returned where the system has no pseudo-terminals Run can open.
var ErrUnsupported = errors.New("pty: not supported on this system")
