//go:build harness

package memory

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Export writes the active memories of scope as markdown: one "## <topic_key or ->" section per
// memory, with project and tags lines, a blank line and the body. Import reads it back.
func (s *Store) Export(scope string, w io.Writer) (int, error) {
	ms, err := s.List(Filter{Scope: scope, Status: Active})
	if err != nil {
		return 0, err
	}
	fmt.Fprintf(w, "# smithy memory: %s\n\n<!-- smithy memory export: one memory per \"## topic\" section (\"-\" for none). Edit, then smithy memory import this file. -->\n", scope)
	for _, m := range ms {
		t := m.Topic
		if t == "" {
			t = "-"
		}
		fmt.Fprintf(w, "\n## %s\n", t)
		if m.Project != "" {
			fmt.Fprintf(w, "project: %s\n", m.Project)
		}
		if m.Tags != "" {
			fmt.Fprintf(w, "tags: %s\n", m.Tags)
		}
		body := strings.ReplaceAll(m.Body, "\n## ", "\n ## ")
		if strings.HasPrefix(body, "## ") {
			body = " " + body
		}
		fmt.Fprintf(w, "\n%s\n", body)
	}
	return len(ms), nil
}

// ExportDir writes user.md and project.md into dir.
func (s *Store) ExportDir(dir string) ([]string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	var out []string
	for _, sc := range []string{User, Project} {
		p := filepath.Join(dir, sc+".md")
		f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return out, err
		}
		n, err := s.Export(sc, f)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return out, err
		}
		out = append(out, fmt.Sprintf("%s (%d)", p, n))
	}
	return out, nil
}

var scopeTitle = regexp.MustCompile(`^# smithy memory: (user|project)\s*$`)

// Parse reads an export. The scope comes from the "# smithy memory: <scope>" title.
func Parse(r io.Reader) ([]Memory, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	scope := ""
	var out []Memory
	var cur *Memory
	var body []string
	inHead := false
	flush := func() {
		if cur != nil {
			cur.Body = strings.TrimSpace(strings.Join(body, "\n"))
			out = append(out, *cur)
		}
		cur, body = nil, nil
	}
	for sc.Scan() {
		l := sc.Text()
		if m := scopeTitle.FindStringSubmatch(l); m != nil && scope == "" {
			scope = m[1]
			continue
		}
		if t, ok := strings.CutPrefix(l, "## "); ok {
			flush()
			if scope == "" {
				return nil, fmt.Errorf("memory import: no \"# smithy memory: user|project\" title before the first memory")
			}
			t = strings.TrimSpace(t)
			if t == "-" {
				t = ""
			}
			cur, inHead = &Memory{Scope: scope, Topic: t}, true
			continue
		}
		if cur == nil {
			continue
		}
		if inHead {
			if v, ok := strings.CutPrefix(l, "project: "); ok {
				cur.Project = strings.TrimSpace(v)
				continue
			}
			if v, ok := strings.CutPrefix(l, "tags: "); ok {
				cur.Tags = strings.TrimSpace(v)
				continue
			}
			if strings.TrimSpace(l) == "" {
				inHead = false
				continue
			}
			inHead = false
		}
		body = append(body, unescape(l))
	}
	flush()
	return out, sc.Err()
}

func unescape(l string) string {
	if strings.HasPrefix(l, " ## ") {
		return l[1:]
	}
	return l
}

// Import adds parsed memories as the user: a topic_key updates the active memory with that
// key, and a body already stored in the same scope and project is skipped. project fills a
// project memory that names none.
func (s *Store) Import(ms []Memory, project string) (added, updated, skipped int, err error) {
	for _, m := range ms {
		if m.Scope == Project && m.Project == "" {
			m.Project = project
		}
		var n int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM memories WHERE status = 'active' AND scope = ? AND project = ? AND body = ?`, m.Scope, m.Project, strings.TrimSpace(m.Body)).Scan(&n); err != nil {
			return added, updated, skipped, err
		}
		if n > 0 {
			skipped++
			continue
		}
		_, how, err := s.Add(m, Source{User: true, Agent: "import"})
		if err != nil {
			return added, updated, skipped, fmt.Errorf("%q: %w", short(m.Body), err)
		}
		if how == "updated" {
			updated++
		} else {
			added++
		}
	}
	return added, updated, skipped, nil
}

func short(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 40 {
		return s[:40] + "…"
	}
	return s
}
