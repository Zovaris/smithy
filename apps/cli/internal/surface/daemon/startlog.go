package daemon

import (
	"os"
	"strings"
)

// lastLogLine is the last non-empty line of the daemon log: why it exited, when it said so.
func lastLogLine(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
