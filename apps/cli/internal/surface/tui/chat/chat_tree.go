package chat

import (
	"fmt"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/charmbracelet/x/ansi"
)

// treeRow is one row of the side list's agent tree: a session at a depth, or a group of sibling
// sessions that share a role and model, shown as one row with its progress.
type treeRow struct {
	s       chatSession
	depth   int
	group   bool
	key     string
	members int
	done    int
	open    bool
}

func (s chatSession) finished() bool { return s.state == "done" || s.state == "failed" }

// ancestors lists the sessions above id that are known, the root first; it stops on a cycle.
func ancestors(all []chatSession, id string) []chatSession {
	by := make(map[string]chatSession, len(all))
	for _, s := range all {
		by[s.id] = s
	}
	var up []chatSession
	seen := map[string]bool{id: true}
	for p := by[id].parent; p != "" && !seen[p]; p = by[p].parent {
		s, ok := by[p]
		if !ok {
			break
		}
		seen[p] = true
		up = append([]chatSession{s}, up...)
	}
	return up
}

// descendants is every session below root at any depth as tree rows. Siblings with one role and
// model, two or more, fold into a group row (their members one level deeper) that shut hides.
func descendants(all []chatSession, root string, shut map[string]bool) []treeRow {
	kids := map[string][]chatSession{}
	for _, s := range all {
		if s.parent != "" && s.parent != s.id {
			kids[s.parent] = append(kids[s.parent], s)
		}
	}
	var out []treeRow
	seen := map[string]bool{root: true}
	var hide func(s chatSession)
	hide = func(s chatSession) {
		seen[s.id] = true
		for _, k := range kids[s.id] {
			hide(k)
		}
	}
	var walk func(list []chatSession, depth int, up string)
	one := func(s chatSession, depth int) {
		if seen[s.id] {
			return
		}
		seen[s.id] = true
		out = append(out, treeRow{s: s, depth: depth})
		walk(kids[s.id], depth+1, s.id)
	}
	walk = func(list []chatSession, depth int, up string) {
		by := map[string][]chatSession{}
		kind := func(s chatSession) string {
			if s.role == "" || s.model == "" {
				return ""
			}
			return s.role + "\x00" + s.model
		}
		for _, s := range list {
			if k := kind(s); k != "" {
				by[k] = append(by[k], s)
			}
		}
		grouped := map[string]bool{}
		for _, s := range list {
			if seen[s.id] || grouped[s.id] {
				continue
			}
			g := by[kind(s)]
			if kind(s) == "" || len(g) < 2 {
				one(s, depth)
				continue
			}
			key := up + "|" + s.role + "|" + s.model
			row := treeRow{s: s, depth: depth, group: true, key: key, members: len(g), open: !shut[key]}
			for _, m := range g {
				if m.finished() {
					row.done++
				}
			}
			out = append(out, row)
			for _, m := range g {
				grouped[m.id] = true
				if row.open {
					one(m, depth+1)
				} else {
					hide(m)
				}
			}
		}
	}
	walk(kids[root], 0, root)
	return out
}

const resultMost = 120

// resultLine is the one line a child hands its parent: the first `summary:` of its standard
// result, else its `done:` state with the verdict, else the last line of its last answer.
func resultLine(text string) string {
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	val := func(k string) (string, bool) {
		for _, l := range lines {
			if len(l) > len(k) && strings.EqualFold(l[:len(k)+1], k+":") {
				return strings.TrimSpace(l[len(k)+1:]), true
			}
		}
		return "", false
	}
	line := lines[len(lines)-1]
	if v, ok := val("summary"); ok {
		line = v
	} else if d, ok := val("done"); ok {
		line = d
		if v, ok := val("verdict"); ok {
			line += ": " + v
		}
	}
	return kit.Short(line, resultMost)
}

// resultOf is the result line of session id from its last agent message; "" before it spoke.
func (m chatView) resultOf(id string) string {
	msgs := m.convs[id]
	if id == m.current {
		msgs = m.msgs
	}
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].who == "agent" && strings.TrimSpace(msgs[i].text) != "" {
			return resultLine(msgs[i].text)
		}
	}
	return ""
}

// agentTreeRows draws the sessions around the open one: its ancestors from the root down, then
// everything below it. urls say what a click does: open a session, or shut or open a group.
func (m chatView) agentTreeRows(iw int) (rows, urls []string) {
	t := m.th
	dim, txt := t.Fg(t.Dim), t.Fg(t.Text)
	two := func(l, r string) string { return spread(l, r, iw) }
	title := func(s chatSession) string {
		if s.title != "" {
			return s.title
		}
		return s.id
	}
	for d, s := range ancestors(m.sessions, m.current) {
		glyph, accent := m.sessionGlyph(s.state)
		left := dim.Render(strings.Repeat(" ", min(d, 6))+"↑ ") + t.Fg(accent).Render(glyph) + " " + txt.Render(kit.Short(kit.Clean(title(s)), max(iw-6-ansi.StringWidth(harnessName(s.agent)), 4)))
		rows = append(rows, two(left, dim.Render(harnessName(s.agent))))
		urls = append(urls, "session:"+s.id)
	}
	for _, r := range descendants(m.sessions, m.current, m.sideShut) {
		pad := strings.Repeat("  ", min(r.depth, 6))
		if r.group {
			mark := "▾"
			if !r.open {
				mark = "▸"
			}
			left := dim.Render(pad+mark+" ") + txt.Render(fmt.Sprintf("%d× %s", r.members, r.s.role))
			rows = append(rows, two(left, dim.Render(fmt.Sprintf("%d/%d %s", r.done, r.members, shortModel(r.s.model)))))
			urls = append(urls, "group:"+r.key)
			continue
		}
		s := r.s
		glyph, accent := m.sessionGlyph(s.state)
		harness := harnessName(s.agent)
		left := dim.Render(pad+"└ ") + t.Fg(accent).Render(glyph) + " " + txt.Render(kit.Short(kit.Clean(title(s)), max(iw-6-2*min(r.depth, 6)-ansi.StringWidth(harness), 4)))
		rows = append(rows, two(left, dim.Render(harness)))
		urls = append(urls, "session:"+s.id)
		if s.finished() {
			if line := m.resultOf(s.id); line != "" {
				rows = append(rows, dim.Render(kit.Short(pad+"  "+line, iw)))
				urls = append(urls, "session:"+s.id)
			}
		}
	}
	return rows, urls
}

func shortModel(model string) string {
	if i := strings.LastIndex(model, "/"); i >= 0 {
		model = model[i+1:]
	}
	return model
}
