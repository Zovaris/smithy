//go:build harness

package memory

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

// ClaudeDir is Claude Code's auto memory folder for the repo at dir:
// <home>/.claude/projects/<dir with every non-alphanumeric as "->/memory.
func ClaudeDir(home, dir string) string {
	return filepath.Join(home, ".claude", "projects", nonAlnum.ReplaceAllString(dir, "-"), "memory")
}

// ReadClaude reads Claude Code auto memory topic files (not the MEMORY.md index) in mdir.
// Frontmatter type user and feedback become user memories, the rest project memories; each
// gets topic_key claude/<name> so a second import updates instead of duplicating.
func ReadClaude(mdir string) ([]Memory, error) {
	files, err := filepath.Glob(filepath.Join(mdir, "*.md"))
	if err != nil {
		return nil, err
	}
	var out []Memory
	for _, f := range files {
		if strings.EqualFold(filepath.Base(f), "MEMORY.md") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		meta, body := frontmatter(string(b))
		name := meta["name"]
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(f), ".md")
		}
		scope := Project
		if t := meta["type"]; t == "user" || t == "feedback" {
			scope = User
		}
		text := strings.TrimSpace(body)
		if d := meta["description"]; d != "" {
			text = strings.TrimSpace(d + "\n\n" + text)
		}
		out = append(out, Memory{Scope: scope, Topic: "claude/" + slug(name), Body: cut(text, MaxBody), Tags: strings.TrimSpace("claude-code " + meta["type"])})
	}
	return out, nil
}

func frontmatter(s string) (map[string]string, string) {
	meta := map[string]string{}
	rest, ok := strings.CutPrefix(s, "---\n")
	if !ok {
		return meta, s
	}
	head, body, ok := strings.Cut(rest, "\n---")
	if !ok {
		return meta, s
	}
	for _, l := range strings.Split(head, "\n") {
		if k, v, ok := strings.Cut(l, ":"); ok {
			meta[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return meta, strings.TrimPrefix(body, "\n")
}

var slugBad = regexp.MustCompile(`[^a-z0-9._/-]+`)

func slug(s string) string {
	s = strings.Trim(slugBad.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if len(s) > 80 {
		s = s[:80]
	}
	if s == "" {
		s = "note"
	}
	return s
}

func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	n -= len("…")
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}
