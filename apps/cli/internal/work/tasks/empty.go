package tasks

import (
	"regexp"
	"strings"
)

// Empty is what MarkEmpty puts under a section with nothing in it.
const Empty = "> (empty)"

var (
	headingRe     = regexp.MustCompile(`^(#{1,6})\s+\S`)
	placeholderRe = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])(?:\s+\[[ xX]?\])?\s*$`)
	labelRe       = regexp.MustCompile(`[\p{L}][\p{L}\p{N} _-]*:`)
)

// MarkEmpty replaces the body of every heading's section that holds nothing, or only unfilled
// template items (`- [ ]`, `- create:  · modify:`), with Empty, so a blank section reads as
// unwritten rather than broken. A heading followed straight by a deeper one is a parent, not
// empty; fenced code is left alone.
func MarkEmpty(src string) string {
	if src == "" {
		return src
	}
	lines := strings.Split(src, "\n")
	type sec struct{ at, end, level int }
	var heads []sec
	fence := false
	for i, l := range lines {
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = !fence
			continue
		}
		if m := headingRe.FindStringSubmatch(l); !fence && m != nil {
			if n := len(heads); n > 0 {
				heads[n-1].end = i
			}
			heads = append(heads, sec{at: i, end: len(lines), level: len(m[1])})
		}
	}
	empty := map[int]bool{}
	for k, h := range heads {
		blank := true
		for _, l := range lines[h.at+1 : h.end] {
			if !placeholder(l) {
				blank = false
				break
			}
		}
		if blank && k+1 < len(heads) && heads[k+1].level > h.level {
			blank = false
		}
		empty[k] = blank
	}
	var out []string
	for k, h := range heads {
		if k == 0 {
			out = append(out, lines[:h.at]...)
		}
		out = append(out, lines[h.at])
		if !empty[k] {
			out = append(out, lines[h.at+1:h.end]...)
			continue
		}
		out = append(out, "", Empty)
		if h.end < len(lines) || lines[len(lines)-1] == "" {
			out = append(out, "")
		}
	}
	if len(heads) == 0 {
		return src
	}
	return strings.Join(out, "\n")
}

// placeholder reports a line with no content: blank, an empty list or check item, or an item
// made only of labels with nothing after them.
func placeholder(l string) bool {
	t := strings.TrimSpace(l)
	if t == "" || placeholderRe.MatchString(t) {
		return true
	}
	if !strings.HasPrefix(t, "- ") && !strings.HasPrefix(t, "* ") {
		return false
	}
	rest := labelRe.ReplaceAllString(t[2:], "")
	rest = strings.NewReplacer("[ ]", "", "·", "", "|", "", ",", "", "/", "").Replace(rest)
	return strings.TrimSpace(rest) == "" && strings.Contains(t, ":")
}
