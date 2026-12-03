// Package ghxtest has a scripted ghx.Runner for tests.
package ghxtest

import (
	"fmt"
	"strings"
	"sync"
)

// Reply is what Fake answers for one command line.
type Reply struct {
	Out string
	Err error
}

// Fake answers each command line ("git rev-parse HEAD", keyed without dir) from Replies and
// records every call. A line with no reply fails.
type Fake struct {
	Replies map[string]Reply
	mu      sync.Mutex
	calls   []string
}

// Output implements ghx.Runner.
func (f *Fake) Output(dir, name string, args ...string) ([]byte, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	f.mu.Lock()
	f.calls = append(f.calls, line)
	f.mu.Unlock()
	r, ok := f.Replies[line]
	if !ok {
		return nil, fmt.Errorf("ghxtest: no reply for %q", line)
	}
	return []byte(r.Out), r.Err
}

// Calls are the command lines run so far, in order.
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}
