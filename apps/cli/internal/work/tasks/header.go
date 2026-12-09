package tasks

import "strings"

// Header splits a task file into its "# " title, the `Key: value` lines right under it (Status,
// Blocked by, PR…) and the rest. A file that does not open with a title comes back whole as body;
// a key line after a blank line is prose, not header.
func Header(src string) (title string, fields [][2]string, body string) {
	lines := strings.SplitAfter(src, "\n")
	i := 0
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	if i >= len(lines) || !strings.HasPrefix(lines[i], "# ") {
		return "", nil, src
	}
	title = strings.TrimSpace(lines[i][2:])
	for i++; i < len(lines); i++ {
		m := headerRe.FindStringSubmatch(strings.TrimRight(lines[i], "\r\n"))
		if m == nil {
			break
		}
		fields = append(fields, [2]string{strings.TrimSpace(m[1]), strings.TrimSpace(m[2])})
	}
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	return title, fields, strings.Join(lines[i:], "")
}
