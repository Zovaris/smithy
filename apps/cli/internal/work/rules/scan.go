// Package rules turns the rules a repo writes for agents (AGENTS.md, CLAUDE.md) into checks: it
// finds the ones a command can decide, and on the user's yes opens a PR with a CI workflow or a
// pre-push hook that runs them. The matchers read whole clauses against small word lists, so a
// rule with a condition, an exception or any other word they don't know is reported, never guessed.
package rules

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// clause is one sentence (or `;` part) of a rule file with the line it starts on.
type clause struct {
	File string
	Line int
	Text string
	// limit says why the text around the clause (a heading, a parent item, a later sentence)
	// makes it conditional or negated; "" when nothing does.
	limit string
}

const (
	maxDepth = 5
	maxFile  = 1 << 20
)

var importRe = regexp.MustCompile(`(?:^|[\s(])@([A-Za-z0-9_./~-]+)`)

// sources reads AGENTS.md, CLAUDE.md and what they import with @path, each file once. A path that
// leaves the repo, by name or through a symlink, is not read and comes back in outside.
func sources(root string) (files []string, text map[string]string, outside []string) {
	text = map[string]string{}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, text, nil
	}
	var add func(p, asked string, depth int)
	add = func(p, asked string, depth int) {
		r, err := filepath.EvalSymlinks(p)
		if err != nil {
			return // "@someone" is not an import
		}
		rel, err := filepath.Rel(real, r)
		if err != nil || !filepath.IsLocal(rel) {
			outside = append(outside, asked)
			return
		}
		rel = filepath.ToSlash(rel)
		fi, err := os.Stat(r)
		if _, seen := text[rel]; seen || err != nil || !fi.Mode().IsRegular() || fi.Size() > maxFile {
			return
		}
		b, err := os.ReadFile(r)
		if err != nil {
			return
		}
		body := strings.ReplaceAll(string(b), "\r\n", "\n")
		files, text[rel] = append(files, rel), body
		if depth == maxDepth {
			return
		}
		fence := ""
		for _, l := range strings.Split(body, "\n") {
			if fence = fenceAfter(fence, l); fence != "" {
				continue
			}
			for _, m := range importRe.FindAllStringSubmatch(codeSpan.ReplaceAllString(l, " "), -1) {
				ref := strings.TrimRight(m[1], ".")
				if strings.HasPrefix(ref, "~") || filepath.IsAbs(ref) {
					outside = append(outside, "@"+ref)
					continue
				}
				add(filepath.Join(filepath.Dir(r), filepath.FromSlash(ref)), "@"+ref, depth+1)
			}
		}
	}
	for _, f := range []string{"AGENTS.md", "CLAUDE.md"} {
		add(filepath.Join(real, f), f, 0)
	}
	return files, text, outside
}

var (
	codeSpan  = regexp.MustCompile("`[^`]*`")
	comment   = regexp.MustCompile(`(?s)<!--.*?(-->|$)`)
	fenceRe   = regexp.MustCompile("^\\s*(?:[-*+]\\s+)?(```+|~~~+)")
	headingRe = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	itemRe    = regexp.MustCompile(`^(\s*)(?:[-*+]|\d+[.)])\s+(.*)$`)
	setextRe  = regexp.MustCompile(`^(=+|-+)\s*$`)

	// a heading, intro line or parent item with one of these changes what the text under it means
	negated     = regexp.MustCompile(`(?i)\b(don'?t|do not|never|avoid|not|no|bad|wrong|examples?|deprecated|legacy|old)\b`)
	conditional = regexp.MustCompile(`(?i)^for\b|\b(when|whenever|if|only|unless|except|optional\w*|after|during|while|releas\w*|deploy\w*)\b`)
	// a later sentence of the same rule with one of these takes part of it back
	limits = regexp.MustCompile(`(?i)\b(except|exceptions?|unless|skip|optional|exempt|unnecessary|ignore|only (when|if|for)|not (needed|required|necessary)|(does not|doesn't) apply|you (can|may)|isn't (needed|required))\b`)
)

// fenceAfter is the open code fence after line l: "" outside one.
func fenceAfter(open, l string) string {
	m := fenceRe.FindStringSubmatch(l)
	switch {
	case m == nil:
		return open
	case open == "":
		return m[1]
	case strings.HasPrefix(m[1], open) && strings.TrimSpace(l) == m[1]:
		return ""
	}
	return open
}

type item struct {
	indent int
	text   string
}

type unit struct {
	indent, line int
	list         bool
	limit        string
	text         strings.Builder
	at           []int // the offset in text where each source line starts
}

// clauses splits a markdown file into clauses. Code blocks, tables, quotes, front matter and HTML
// comments hold no rules.
func clauses(file, body string) []clause {
	body = comment.ReplaceAllStringFunc(body, func(s string) string { return strings.Repeat("\n", strings.Count(s, "\n")) })
	lines := strings.Split(body, "\n")
	var out []clause
	var heads [7]string
	var parents []item
	var cur *unit
	intro, fence, front := "", "", false

	context := func(indent int) string {
		for len(parents) > 0 && parents[len(parents)-1].indent >= indent {
			parents = parents[:len(parents)-1]
		}
		around := []string{intro}
		for _, p := range parents {
			around = append(around, p.text)
		}
		for _, h := range heads[2:] {
			around = append(around, h)
		}
		for _, a := range around {
			if negated.MatchString(a) || conditional.MatchString(a) {
				return a
			}
		}
		if negated.MatchString(heads[1]) { // a title often names the project, so only a negation counts
			return heads[1]
		}
		return ""
	}
	flush := func() {
		if cur == nil {
			return
		}
		t := cur.text.String()
		if cur.list {
			parents = append(parents, item{cur.indent, t})
		} else {
			intro = ""
			if strings.HasSuffix(strings.TrimRight(t, " *_"), ":") {
				intro = t
			}
		}
		out = append(out, cur.split(file)...)
		cur = nil
	}
	heading := func(level int, t string) {
		for i := level; i < len(heads); i++ {
			heads[i] = ""
		}
		heads[level], intro, parents = t, "", nil
	}
	add := func(s string) {
		if cur.text.Len() > 0 {
			cur.text.WriteByte(' ')
		}
		cur.at = append(cur.at, cur.text.Len())
		cur.text.WriteString(strings.TrimSpace(s))
	}
	for i, l := range lines {
		if i == 0 && strings.TrimSpace(l) == "---" {
			front = true
			continue
		}
		if front {
			front = strings.TrimSpace(l) != "---"
			continue
		}
		was := fence
		if fence = fenceAfter(fence, l); fence != "" || was != "" {
			flush()
			continue
		}
		t := strings.TrimSpace(l)
		indent := len(l) - len(strings.TrimLeft(l, " \t"))
		if t == "" {
			flush()
			continue
		}
		if cur != nil && !cur.list && setextRe.MatchString(t) {
			s, level := cur.text.String(), 2
			if t[0] == '=' {
				level = 1
			}
			cur = nil
			heading(level, s)
			continue
		}
		if m := headingRe.FindStringSubmatch(t); m != nil && indent < 4 {
			flush()
			heading(len(m[1]), m[2])
			continue
		}
		if t[0] == '|' || t[0] == '>' {
			flush()
			continue
		}
		if m := itemRe.FindStringSubmatch(l); m != nil {
			flush()
			cur = &unit{indent: indent, line: i + 1, list: true, limit: context(indent)}
			add(m[2])
			continue
		}
		if cur == nil {
			under := -1
			if indent > 0 && len(parents) > 0 {
				under = parents[len(parents)-1].indent
			}
			if (under < 0 && indent >= 4) || (under >= 0 && indent-under >= 6) {
				continue // an indented code block
			}
			if indent == 0 {
				intro = ""
			}
			cur = &unit{indent: indent, line: i + 1, limit: context(indent)}
		}
		add(l)
	}
	flush()
	return out
}

var directive = regexp.MustCompile(`(?i)^\W*(run|use|never|always|do not|don'?t|must|only|no|avoid|keep|make sure|ensure|sign)\b`)

// split cuts the unit at `;` and sentence ends outside code spans; a parenthesis that is a rule of
// its own ("(never edit X)") becomes one too.
func (u *unit) split(file string) []clause {
	s := u.text.String()
	var out []clause
	emit := func(from int, t string) {
		body := strings.TrimLeft(t, " ;)")
		lead := len(t) - len(body)
		if body = strings.TrimSpace(body); body == "" {
			return
		}
		line := u.line
		for i, at := range u.at {
			if at <= from+lead {
				line = u.line + i
			}
		}
		out = append(out, clause{File: file, Line: line, Text: body, limit: u.limit})
	}
	start, code := 0, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '`':
			code = !code
		case code:
		case c == ';':
			emit(start, s[start:i])
			start = i + 1
		case (c == '.' || c == '!') && i+2 < len(s) && s[i+1] == ' ' && !(s[i+2] >= 'a' && s[i+2] <= 'z'):
			emit(start, s[start:i+1])
			start = i + 1
		case c == '(':
			end := strings.IndexByte(s[i:], ')')
			if end > 0 && directive.MatchString(s[i+1:i+end]) {
				emit(start, s[start:i])
				emit(i+1, s[i+1:i+end])
				start = i + end + 1
				i += end
			}
		}
	}
	emit(start, s[start:])
	for i := range out {
		for _, later := range out[i+1:] {
			if out[i].limit == "" && limits.MatchString(later.Text) {
				out[i].limit = later.Text
			}
		}
	}
	return out
}
