package chat

import (
	"path"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// paneHit is a clickable span of the /files tab row, in cells from the pane's left edge: a tab,
// its × or one side of the markdown switch (md 1 rendered, 2 source).
type paneHit struct {
	x0, x1 int
	tab    int
	close  bool
	md     int
}

// filesTabRow draws the open files as raised chips, each with a ×, and on a markdown file the
// rendered / source switch on the right; it records where each one is for the mouse.
func (m chatView) filesTabRow(fx *filesState, tb *fileTab, w int) string {
	t := m.th
	fx.tabHits = fx.tabHits[:0]
	toggle, tx := "", 0
	if isMD(tb.path) && !tb.showDiff {
		mode := func(s string, on bool) string {
			if on {
				return m.chip(" "+s+" ", t.Surface, t.Accent, true)
			}
			return m.chip(" "+s+" ", t.Muted, t.Overlay, false)
		}
		r, s := mode("rendered", tb.md), mode("source", !tb.md)
		toggle = r + s + " "
		tx = w - ansi.StringWidth(toggle)
		rw := ansi.StringWidth(r)
		fx.tabHits = append(fx.tabHits, paneHit{x0: tx, x1: tx + rw, md: 1}, paneHit{x0: tx + rw, x1: tx + rw + ansi.StringWidth(s), md: 2})
	}
	room := w - ansi.StringWidth(toggle) - 1
	row, x := " ", 1
	for i, f := range fx.tabs {
		name := path.Base(f.path)
		if mk := fx.marks[f.path]; mk != "" {
			name += " " + mk
		}
		label := " " + name + " "
		fg, bg := t.Muted, t.Overlay
		if i == fx.tab {
			fg, bg = t.Strong, t.Focus
		}
		c := m.chip(label, fg, bg, i == fx.tab) + m.chip("× ", t.Dim, bg, false)
		cw := ansi.StringWidth(c)
		if x+cw > room {
			row += t.Fg(t.Dim).Render("…")
			break
		}
		lw := ansi.StringWidth(label)
		fx.tabHits = append(fx.tabHits, paneHit{x0: x, x1: x + lw, tab: i}, paneHit{x0: x + lw, x1: x + cw, tab: i, close: true})
		row += c + " "
		x += cw + 1
	}
	return spread(row, toggle, w)
}

// filesClick is a left click inside /files: a tree row selects it and opens it (a folder opens
// or closes), a tab switches to it, its × closes it, the switch flips a markdown file, and a
// click on the file gives it the keys.
func (m chatView) filesClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	fx := m.explorer
	a, ok := m.cfg.(filesAPI)
	if fx == nil || !ok || fx.jump || fx.grep {
		return m, nil
	}
	m.ver++
	rx, r := msg.X-fx.gx, msg.Y-fx.gy-1
	if r < 0 || r >= fx.body || rx < 0 {
		return m, nil
	}
	if rx < fx.tw {
		rows := fx.rows()
		j := fx.top + r
		if j >= len(rows) {
			return m, nil
		}
		fx.sel, fx.inFile = j, false
		if row := rows[j]; row.dir {
			fx.open[row.path] = !fx.open[row.path]
			if _, loaded := fx.kids[row.path]; fx.open[row.path] && !loaded {
				return m, listFiles(a, fx.session, row.path)
			}
			return m, nil
		}
		return m, m.openFileTab(a, rows[j].path)
	}
	px := rx - fx.tw - 1
	if px < 0 || len(fx.tabs) == 0 {
		return m, nil
	}
	if r > 0 {
		fx.inFile = true
		return m, nil
	}
	for _, h := range fx.tabHits {
		if px < h.x0 || px >= h.x1 {
			continue
		}
		switch {
		case h.md > 0:
			tb := fx.tabs[fx.tab]
			if tb.md != (h.md == 1) {
				return m, m.toggleMD(a, tb)
			}
		case h.close:
			fx.tabs = append(fx.tabs[:h.tab], fx.tabs[h.tab+1:]...)
			if fx.tab > h.tab || fx.tab >= len(fx.tabs) {
				fx.tab = max(fx.tab-1, 0)
			}
			fx.inFile = fx.inFile && len(fx.tabs) > 0
		default:
			fx.tab, fx.inFile = h.tab, true
		}
		return m, nil
	}
	return m, nil
}

// filesWheel scrolls the part of /files under the pointer: the tree or the open file.
func (m chatView) filesWheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	fx := m.explorer
	a, ok := m.cfg.(filesAPI)
	if fx == nil || !ok {
		return m, nil
	}
	m.ver++
	k := map[tea.MouseButton]string{tea.MouseWheelUp: "up", tea.MouseWheelDown: "down"}[msg.Button]
	if k == "" {
		return m, nil
	}
	if msg.X-fx.gx < fx.tw {
		n := len(fx.rows())
		step := map[string]int{"up": -3, "down": 3}[k]
		fx.top = max(min(fx.top+step, n-fx.body), 0)
		fx.sel = max(min(fx.sel, fx.top+fx.body-1), fx.top)
		return m, nil
	}
	if len(fx.tabs) == 0 {
		return m, nil
	}
	var cmds []tea.Cmd
	for range 3 {
		cmds = append(cmds, m.fileTabKey(a, fx.tabs[fx.tab], k))
	}
	return m, tea.Batch(cmds...)
}
