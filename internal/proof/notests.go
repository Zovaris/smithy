package proof

import (
	"bytes"
	"regexp"
)

var (
	// zeroTestsRe matches a test runner saying it ran nothing: go, pytest, jest, vitest, cargo,
	// unittest, mocha.
	zeroTestsRe = regexp.MustCompile(`\[no test files\]|no tests to run|collected 0 items|no tests ran|No tests found|No test files found|running 0 tests|^Ran 0 tests|^\s*0 passing`)
	// ranTestsRe matches a runner saying it ran at least one test.
	ranTestsRe = regexp.MustCompile(`^ok\s|^--- (PASS|FAIL)|^=== RUN|\b[1-9]\d* passed\b|running [1-9]\d* tests?|^Ran [1-9]\d* tests?|^\s*[1-9]\d* passing|Test Files\s+[1-9]`)
)

// testCount watches a command's output line by line for a test runner's summary: a run that
// says it ran no test and never says it ran one is empty, not a pass.
type testCount struct {
	line       []byte
	zero, some bool
}

const maxLine = 4096

func (c *testCount) Write(p []byte) (int, error) {
	for _, b := range p {
		if b == '\n' {
			c.end()
			continue
		}
		if len(c.line) < maxLine {
			c.line = append(c.line, b)
		}
	}
	return len(p), nil
}

func (c *testCount) end() {
	l := bytes.TrimRight(c.line, "\r")
	switch {
	case zeroTestsRe.Match(l):
		c.zero = true
	case ranTestsRe.Match(l):
		c.some = true
	}
	c.line = c.line[:0]
}

// empty reports a run whose runner said it ran no tests and never that it ran one.
func (c *testCount) empty() bool {
	if len(c.line) > 0 {
		c.end()
	}
	return c.zero && !c.some
}
