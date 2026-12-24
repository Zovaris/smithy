package daemon

import "bytes"

// maxOutput caps how much of a helper agent's stdout is kept.
const maxOutput = 1 << 20

// capped keeps the first n bytes written to it and drops the rest, so a runaway process cannot fill the
// daemon's memory.
type capped struct {
	b bytes.Buffer
	n int
}

func (c *capped) Write(p []byte) (int, error) {
	if room := c.n - c.b.Len(); room > 0 {
		c.b.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}
