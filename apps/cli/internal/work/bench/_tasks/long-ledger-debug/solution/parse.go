package p

import (
	"strconv"
	"strings"
)

// Entry is one ledger line.
type Entry struct {
	Name   string
	Amount int
}

// Parse reads "name, amount" lines; blank lines and lines starting with # are skipped, and a
// malformed line is skipped too.
func Parse(text string) []Entry {
	var out []Entry
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, amt, ok := strings.Cut(line, ",")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(amt))
		if err != nil {
			continue
		}
		out = append(out, Entry{Name: strings.TrimSpace(name), Amount: n})
	}
	return out
}
