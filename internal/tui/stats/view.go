package stats

import (
	"fmt"
	"image/color"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/Zovaris/smithy/internal/layout"
	"github.com/Zovaris/smithy/internal/text"
	"github.com/Zovaris/smithy/internal/tui/kit"
	"github.com/charmbracelet/x/ansi"
)

func cardPath(batch, id string) string { return filepath.Join(layout.WardenHome(), batch, id+".json") }

type rect struct{ x, y, w, h int }

func (r rect) has(x, y int) bool { return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h }

// View renders the dashboard.
func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = "smithy · " + viewNames[m.view] + " · " + m.watchWord()
	return v
}

func (m Model) size() (int, int) { return max(m.width, 40), max(m.height, 12) }

// frame is where the header, the tab bar, the body and the footer go.
func (m Model) frame() (head []string, tabY int, body rect, footY int) {
	w, h := m.size()
	head = m.header(w)
	tabY = len(head)
	footY = h - 1
	body = rect{0, tabY + 2, w, max(footY-tabY-2, 3)}
	return
}

// panes splits the body for the current view: "main", plus "side" (Agents preview, Incoming
// skipped, Plans tasks) and "top" (Incoming sources) when there is room.
func (m Model) panes() map[string]rect {
	_, _, b, _ := m.frame()
	out := map[string]rect{}
	wide := b.w >= 120
	switch m.view {
	case vAgents, vPlans:
		if !wide {
			if m.pane[m.view] == 1 {
				out["side"] = b
			} else {
				out["main"] = b
			}
			return out
		}
		mw := b.w * 66 / 100
		if m.view == vPlans {
			mw = b.w * 40 / 100
		}
		out["main"] = rect{b.x, b.y, mw, b.h}
		out["side"] = rect{b.x + mw, b.y, b.w - mw, b.h}
	case vIncoming:
		th := min(len(m.snap.Watcher.Sources), 4) + 4
		rest := rect{b.x, b.y + th, b.w, b.h - th}
		out["top"] = rect{b.x, b.y, b.w, th}
		if wide {
			mw := b.w * 58 / 100
			out["main"] = rect{rest.x, rest.y, mw, rest.h}
			out["side"] = rect{rest.x + mw, rest.y, rest.w - mw, rest.h}
		} else {
			mh := rest.h * 3 / 5
			out["main"] = rect{rest.x, rest.y, rest.w, mh}
			out["side"] = rect{rest.x, rest.y + mh, rest.w, rest.h - mh}
		}
	default:
		out["main"] = b
	}
	return out
}

// cards are the Overview's equal cells: 3 columns from 150 cells, 2 from 80, else 1.
func (m Model) cardRects() []rect {
	_, _, b, _ := m.frame()
	cols := 1
	switch {
	case b.w >= 150:
		cols = 3
	case b.w >= 80:
		cols = 2
	}
	rows := 6 / cols
	cw, ch := b.w/cols, b.h/rows
	var out []rect
	for i := 0; i < 6; i++ {
		r := rect{b.x + (i%cols)*cw, b.y + (i/cols)*ch, cw, ch}
		if i%cols == cols-1 {
			r.w = b.w - (cols-1)*cw
		}
		if i/cols == rows-1 {
			r.h = b.h - (rows-1)*ch
		}
		out = append(out, r)
	}
	return out
}

func (m Model) render() string {
	w, h := m.size()
	head, tabY, _, footY := m.frame()
	layers := []*lipgloss.Layer{
		lipgloss.NewLayer(strings.TrimSuffix(strings.Repeat(strings.Repeat(" ", w)+"\n", h), "\n")),
		lipgloss.NewLayer(strings.Join(head, "\n")),
		lipgloss.NewLayer(m.tabbar(w)).Y(tabY),
		lipgloss.NewLayer(m.footer(w)).Y(footY),
	}
	layers = append(layers, m.body()...)
	if m.toast != "" {
		t := m.th
		box := m.surface([]string{t.Fg(t.Text).Render(m.toast)}, 0)
		layers = append(layers, lipgloss.NewLayer(box).X(max(w-lipgloss.Width(box)-2, 0)).Y(max(footY-lipgloss.Height(box), 0)).Z(2))
	}
	var over string
	switch {
	case m.textOpen:
		over = m.textBox()
	case m.helpOpen:
		over = m.helpBox(w, h)
	case m.edit != nil:
		over = m.editBox(w)
	case m.modal:
		over = m.modalBox(w, h-tabY-2)
	}
	if over != "" {
		x := max((w-lipgloss.Width(over))/2, 0)
		y := tabY + 1 + max((footY-tabY-1-lipgloss.Height(over))/2, 0)
		layers = append(layers, lipgloss.NewLayer(over).X(x).Y(y).Z(3))
	}
	out := strings.Split(lipgloss.NewCompositor(layers...).Render(), "\n")
	for len(out) < h {
		out = append(out, "")
	}
	for i := range out[:h] {
		out[i] = pad(out[i], w)
	}
	return strings.Join(out[:h], "\n")
}

// surface lays lines on a borderless overlay surface bw cells wide (0 fits the widest line), with
// two columns of padding each side and one row above and below, as the chat's boxes; with no
// color it falls back to an ASCII frame so the edge still shows.
func (m Model) surface(lines []string, bw int) string {
	t := m.th
	if bw <= 0 {
		for _, l := range lines {
			bw = max(bw, lipgloss.Width(l)+4)
		}
	}
	if t.Plain {
		return lipgloss.NewStyle().Border(lipgloss.ASCIIBorder()).Padding(0, 1).Width(bw).Render(strings.Join(lines, "\n"))
	}
	bg := lipgloss.NewStyle().Background(t.Overlay)
	out := []string{kit.Fill(bg, bw, "")}
	for _, l := range lines {
		out = append(out, kit.Fill(bg, bw, "  "+ansi.Truncate(l, bw-4, "…")))
	}
	return strings.Join(append(out, kit.Fill(bg, bw, "")), "\n")
}

// pad fits a styled line to exactly w cells.
func pad(s string, w int) string {
	s = ansi.Truncate(s, w, "…")
	return s + strings.Repeat(" ", max(w-lipgloss.Width(s), 0))
}

// box draws a panel as the chat draws its blocks: a raised surface with no frame, the title on the
// first row (an accent rail and title when focused), a blank row under it, two columns of padding,
// and the last column and row left as the gap to the next panel.
func (m Model) box(title, badge string, focused bool, border color.Color, r rect, lines []string) string {
	t := m.th
	ts := t.Fg(t.Strong).Bold(!t.Plain)
	rail := "▌"
	if !t.G.Unicode {
		rail = "|"
	}
	mark := " "
	if focused {
		ts, mark = t.Fg(t.Accent).Bold(true), t.Fg(t.Accent).Render(rail)
	} else if border != nil {
		mark = t.Fg(border).Render(rail)
	}
	head := mark + " " + ts.Render(title)
	if badge != "" {
		head += t.Fg(t.Muted).Render(" " + t.G.Dot + " " + badge)
	}
	bg := lipgloss.NewStyle()
	if !t.Plain && t.Raised != nil {
		bg = bg.Background(t.Raised)
	}
	sw := max(r.w-1, 1)
	gap := strings.Repeat(" ", max(r.w-sw, 0))
	inner := r.w - 4
	lines = append([]string{""}, lines...)
	out := []string{kit.Fill(bg, sw, head) + gap}
	for i := 0; i < r.h-2; i++ {
		l := ""
		if i < len(lines) {
			l = lines[i]
		}
		out = append(out, kit.Fill(bg, sw, "  "+pad(l, inner))+gap)
	}
	out = append(out, strings.Repeat(" ", r.w))
	return strings.Join(out[:max(r.h, 1)], "\n")
}

func layer(s string, r rect) *lipgloss.Layer { return lipgloss.NewLayer(s).X(r.x).Y(r.y) }

// body renders the current view into layers.
func (m Model) body() []*lipgloss.Layer {
	t := m.th
	v := m.view
	if v == vOverview {
		return m.overview()
	}
	if v == vSystem {
		_, _, b, _ := m.frame()
		lw := b.w / 2
		lr, rr := rect{b.x, b.y, lw, b.h}, rect{b.x + lw, b.y, b.w - lw, b.h}
		l, r := m.systemLines(lw-4, rr.w-4, rr.h-3)
		badge := "enter edits"
		if m.sys != nil {
			badge = fmt.Sprint(len(m.sys.Settings)) + " " + t.G.Dot + " enter edits"
		}
		return []*lipgloss.Layer{layer(m.box("Health", "read-only", false, nil, lr, l), lr), layer(m.box("Settings", badge, true, nil, rr, r), rr)}
	}
	ps := m.panes()
	var out []*lipgloss.Layer
	if r, ok := ps["top"]; ok {
		out = append(out, layer(m.box("Sources", "", false, nil, r, m.sourceLines(r.w-4)), r))
	}
	if r, ok := ps["main"]; ok {
		rs := m.rows(v)
		lines, _ := m.table(m.cols(v), rs, m.sel[v], m.pane[v] == 0, r.w-4, r.h-3, m.empty(v))
		title := viewNames[v]
		badge := fmt.Sprint(len(rs))
		switch v {
		case vAgents:
			badge += " " + t.G.Dot + " sort " + agentSorts[m.agentSort]
		case vIncoming:
			title = "Queue"
		case vActivity:
			badge += " " + t.G.Dot + " type " + activityTypes[m.actType]
		}
		if f := m.filter[v]; f != "" {
			badge += " " + t.G.Dot + " filter “" + f + "”"
		}
		out = append(out, layer(m.box(title, badge, m.pane[v] == 0, nil, r, lines), r))
	}
	if r, ok := ps["side"]; ok {
		var lines []string
		title, badge := "", ""
		switch v {
		case vAgents:
			title = "Preview"
			lines = m.preview(r.w-4, r.h-3)
		case vIncoming:
			rs := m.rows2(v)
			title, badge = "Ignored", fmt.Sprint(len(rs))
			why := 3
			for _, x := range rs {
				if len(x.cells) > 2 {
					why = max(why, len([]rune(x.cells[2].s)))
				}
			}
			why = max(min(why, r.w-4-2-11-12-2), 12)
			lines, _ = m.table([]col{{"issue", 9, false, 0}, {"title", 10, true, 0}, {"why", why, false, 0}, {"seen", 8, false, 2}}, rs, m.sel2[v], m.pane[v] == 1, r.w-4, r.h-3,
				[]string{"", t.Fg(t.Muted).Italic(true).Render("Nothing ignored lately: every issue seen was started or queued.")})
			lines = append([]string{t.Fg(t.Muted).Italic(true).Render("Seen but not started: not labeled " + "auto" + ", or outside the filters.")}, lines...)
		case vPlans:
			rs := m.rows2(v)
			title = "Tasks"
			if ps := m.rows(vPlans); m.sel[vPlans] < len(ps) {
				title = "Tasks " + t.G.Dot + " " + ps[m.sel[vPlans]].cells[0].s
			}
			badge = fmt.Sprint(len(rs))
			lines, _ = m.table([]col{{"#", 3, false, 0}, {"status", 10, false, 0}, {"task", 0, true, 0}}, rs, m.sel2[v], m.pane[v] == 1, r.w-4, r.h-3,
				[]string{"", t.Fg(t.Muted).Italic(true).Render("Pick a plan on the left.")})
		}
		out = append(out, layer(m.box(title, badge, m.pane[v] == 1, nil, r, lines), r))
	}
	return out
}

func (m Model) empty(v view) []string {
	t := m.th
	mut := t.Fg(t.Muted).Italic(true)
	cmd := func(s string) string { return t.Fg(t.Accent).Render("$ " + s) }
	if m.filter[v] != "" {
		return []string{"", mut.Render("Nothing matches “" + m.filter[v] + "”."), t.Fg(t.Accent).Render("esc") + t.Fg(t.Muted).Render(" clears the filter")}
	}
	switch v {
	case vAgents:
		return []string{"", mut.Render(meaning[v]), cmd("smithy warden status")}
	case vIncoming:
		return []string{"", mut.Render("Nothing queued: issues from Linear or GitHub wait here for the cap and hours."), cmd("smithy auto poll")}
	case vNeeds:
		return []string{"", t.Fg(t.Ok).Render(t.G.Pass + " Nothing needs you."), mut.Render(meaning[v])}
	case vActivity:
		return []string{"", mut.Render("No events yet. smithy auto and smithy cards set write ~/.smithy/events.jsonl.")}
	case vWorktrees:
		return []string{"", mut.Render("No worktrees: running workers' worktrees appear here.")}
	case vHistory:
		return []string{"", mut.Render("Nothing finished before today in the last 30 days."), mut.Render("It reads ~/.smithy/events.jsonl.")}
	case vDone:
		return []string{"", mut.Render("Nothing finished yet: merged, ready, closed and blocked work lands here."), mut.Render("It reads ~/.smithy/events.jsonl and the cards.")}
	}
	return []string{"", mut.Render(meaning[v]), cmd(`smithy tasks add "<title>" [dir]`)}
}

// shortKeep shortens s to n cells; a "question → answer" cell loses its question first.
func shortKeep(s string, n int) string {
	q, a, ok := strings.Cut(s, " → ")
	if !ok || len([]rune(s)) <= n {
		return kit.Short(s, n)
	}
	a = " → " + a
	if room := n - len([]rune(a)); room >= 8 {
		return kit.Short(q, room) + a
	}
	return kit.Short(s, n)
}

// flexMin is the room a flex column needs: its w when set, else 24.
func flexMin(c col) int {
	if c.w > 0 {
		return c.w + 2
	}
	return 24
}

// fitCols keeps the columns that fit w, most important first, in their original order.
func fitCols(cols []col, w int) ([]col, []int) {
	keep := make([]bool, len(cols))
	used := 2
	for p := 0; p <= 9; p++ {
		for i, c := range cols {
			if c.prio != p || keep[i] {
				continue
			}
			need := c.w + 2
			if c.flex {
				need = flexMin(c)
			}
			if used+need <= w {
				keep[i] = true
				used += need
			}
		}
	}
	var out []col
	var idx []int
	for i, c := range cols {
		if keep[i] {
			if c.flex {
				c.w = max(w-used+flexMin(c)-2, 8)
			}
			out = append(out, c)
			idx = append(idx, i)
		}
	}
	return out, idx
}

// table draws a header and the rows that fit h around the selection; it returns the lines and
// the index of the first row shown.
func (m Model) table(cols []col, rs []row, sel int, focused bool, w, h int, empty []string) ([]string, int) {
	t := m.th
	if len(rs) == 0 {
		var out []string
		for _, l := range empty {
			out = append(out, strings.Split(ansi.Wrap(l, max(w, 1), " "), "\n")...)
		}
		return out, 0
	}
	cs, idx := fitCols(cols, w)
	var hb strings.Builder
	hb.WriteString("  ")
	for _, c := range cs {
		hb.WriteString(pad(c.name, c.w) + "  ")
	}
	lines := []string{t.Fg(t.Muted).Render(hb.String())}
	n := h - 1
	start := 0
	if sel >= n {
		start = sel - n + 1
	}
	for i := start; i < len(rs) && i < start+n; i++ {
		r := rs[i]
		var b strings.Builder
		if i == sel && focused {
			var p strings.Builder
			p.WriteString(t.G.Sel + " ")
			for k, c := range cs {
				s := ""
				if idx[k] < len(r.cells) {
					s = r.cells[idx[k]].s
				}
				p.WriteString(pad(shortKeep(s, c.w), c.w) + "  ")
			}
			st := lipgloss.NewStyle().Reverse(true).Bold(true)
			if !t.Plain {
				st = lipgloss.NewStyle().Bold(true).Foreground(t.Strong).Background(t.Focus)
			}
			lines = append(lines, t.Fg(t.Accent).Background(t.Focus).Bold(!t.Plain).Render(t.G.Sel)+st.Render(pad(p.String()[len(t.G.Sel):], w-1)))
			continue
		}
		b.WriteString("  ")
		for k, c := range cs {
			var cl cell
			if idx[k] < len(r.cells) {
				cl = r.cells[idx[k]]
			}
			st := t.Fg(cl.c)
			if cl.bold && !t.Plain {
				st = st.Bold(true)
			}
			b.WriteString(st.Render(pad(shortKeep(cl.s, c.w), c.w)) + "  ")
		}
		lines = append(lines, b.String())
	}
	return lines, start
}

func (m Model) preview(w, h int) []string {
	t := m.th
	r, ok := m.selected()
	if m.pane[vAgents] == 1 {
		rs := m.rows(vAgents)
		if m.sel[vAgents] < len(rs) {
			r, ok = rs[m.sel[vAgents]], true
		}
	}
	if !ok {
		return []string{"", t.Fg(t.Muted).Italic(true).Render("Select a worker to see its timeline and log.")}
	}
	mut := t.Fg(t.Muted)
	lines := []string{t.Fg(t.Text).Bold(!t.Plain).Render(r.title), mut.Render(r.cells[1].s), "", t.Fg(t.Accent).Render("timeline")}
	tl := r.timeline
	if len(tl) > 8 {
		tl = tl[len(tl)-8:]
	}
	for i, e := range tl {
		g := t.G.Tee
		if i == len(tl)-1 {
			g = t.G.Elbow
		}
		lines = append(lines, mut.Render(g+" "+e[0]+"  ")+t.Fg(t.Text).Render(e[1]))
	}
	if len(tl) == 0 {
		lines = append(lines, mut.Render("no events yet"))
	}
	lines = append(lines, "", t.Fg(t.Accent).Render("log")+mut.Render("  l opens it all"))
	logs := r.logTail
	if r.logPath != "" {
		logs = tail(r.logPath, 40)
	}
	room := h - len(lines)
	if len(logs) > room {
		logs = logs[len(logs)-max(room, 0):]
	}
	if len(logs) == 0 {
		lines = append(lines, mut.Render("no log yet"))
	}
	for _, l := range logs {
		lines = append(lines, mut.Render(kit.Short(l, w)))
	}
	return lines
}

func (m Model) sourceLines(w int) []string {
	t := m.th
	wt := m.snap.Watcher
	mut, val := t.Fg(t.Muted), t.Fg(t.Text)
	var out []string
	for _, s := range wt.Sources {
		name := s
		if s == "linear" && wt.Team != "" {
			name += " (" + wt.Team + ")"
		}
		last := "never polled"
		next := "-"
		var lp time.Time
		for _, e := range m.snap.Events {
			if e.Kind == "poll" && e.Source == s {
				lp = e.T
			}
		}
		if lp.IsZero() && wt.Polled {
			lp = wt.LastPoll
		}
		if !lp.IsZero() {
			last = "polled " + text.Ago(m.snap.At.Sub(lp))
			next = fmt.Sprintf("next in %ds", max(int(lp.Add(time.Duration(wt.Every)*time.Second).Sub(m.snap.At).Seconds()), 0))
		}
		rate := "rate n/a"
		if n, ok := m.snap.Rates[s]; ok {
			rate = fmt.Sprintf("%d requests left", n)
		}
		dot := t.Fg(t.Ok).Render(t.G.On)
		if !wt.Alive {
			dot = t.Fg(t.Err).Render(t.G.On)
		}
		out = append(out, dot+" "+val.Render(fmt.Sprintf("%-14s", name))+mut.Render(fmt.Sprintf("%-18s %-14s %s", last, next, rate)))
	}
	if len(out) == 0 {
		out = []string{mut.Render("No sources configured: smithy config set auto.sources github")}
	}
	return out
}

func (m Model) tabLabel(v view) string { return m.tabLabels()[v] }

// tabLabels fits the view pills to the width: inactive names shorten together, with an ellipsis,
// before any is dropped; the active name and the Needs you count always show.
func (m Model) tabLabels() [nViews]string {
	badge := ""
	if n := len(m.rows(vNeeds)); n > 0 {
		badge = fmt.Sprintf(" (%d)", n)
	}
	fit := func(budget int) ([nViews]string, int) {
		var out [nViews]string
		total := 1
		for v := view(0); v < nViews; v++ {
			name := viewNames[v]
			if v != m.view && len([]rune(name)) > budget {
				name = ""
				if budget >= 2 {
					name = kit.Short(viewNames[v], budget)
				}
			}
			l := fmt.Sprintf(" %d", (v+1)%10)
			if name != "" {
				l += " " + name
			}
			if v == vNeeds {
				l += badge
			}
			out[v] = l + " "
			total += lipgloss.Width(out[v]) + 1
		}
		return out, total
	}
	w, _ := m.size()
	for budget := 11; budget > 0; budget-- {
		if out, total := fit(budget); total <= w {
			return out
		}
	}
	out, _ := fit(0)
	return out
}

// tabbar is the row of view pills under the header: the active one filled.
func (m Model) tabbar(w int) string {
	t := m.th
	var b strings.Builder
	b.WriteString(" ")
	needs := len(m.rows(vNeeds))
	for v := view(0); v < nViews; v++ {
		l := m.tabLabel(v)
		switch {
		case v == m.view:
			st := lipgloss.NewStyle().Bold(true).Reverse(true)
			if !t.Plain {
				st = lipgloss.NewStyle().Bold(true).Foreground(t.Surface).Background(t.Accent)
			}
			b.WriteString(st.Render(l))
		case v == vNeeds && needs > 0:
			st := lipgloss.NewStyle().Bold(true).Reverse(true)
			if !t.Plain {
				st = lipgloss.NewStyle().Bold(true).Foreground(t.Surface).Background(t.Warn)
			}
			b.WriteString(st.Render(l))
		default:
			b.WriteString(t.Fg(t.Muted).Render(l))
		}
		b.WriteString(" ")
	}
	return pad(b.String(), w)
}

func (m Model) tabAt(x, y int) (view, bool) {
	_, tabY, _, _ := m.frame()
	if y != tabY {
		return 0, false
	}
	pos := 1
	for v := view(0); v < nViews; v++ {
		wd := lipgloss.Width(m.tabLabel(v))
		if x >= pos && x < pos+wd {
			return v, true
		}
		pos += wd + 1
	}
	return 0, false
}

// rowAt maps a click in the main table to its row.
func (m Model) rowAt(x, y int) (int, bool) {
	r, ok := m.panes()["main"]
	if !ok || !r.has(x, y) || m.view == vOverview {
		return 0, false
	}
	_, start := m.table(m.cols(m.view), m.rows(m.view), m.sel[m.view], true, r.w-4, r.h-3, nil)
	i := start + y - r.y - 3
	if i < start || i >= len(m.rows(m.view)) {
		return 0, false
	}
	return i, true
}

func (m Model) footer(w int) string {
	t := m.th
	kst := t.Fg(t.Accent)
	lbl := t.Fg(t.Muted)
	if m.filtering {
		return pad(" "+m.input.View()+lbl.Render("   enter keep "+t.G.Dot+" esc clear"), w)
	}
	if m.prompting {
		return pad(" "+t.Fg(t.Err).Render(fmt.Sprintf("reject decision %d ", m.promptN))+m.reason.View()+lbl.Render("   enter reject "+t.G.Dot+" esc cancel"), w)
	}
	render := func(bs []key.Binding) string {
		var parts []string
		for _, b := range bs {
			h := b.Help()
			parts = append(parts, kst.Render(h.Key)+" "+lbl.Render(h.Desc))
		}
		return strings.Join(parts, "  ")
	}
	var left string
	switch {
	case m.textOpen:
		left = kst.Render("↑↓ pgup pgdn") + " " + lbl.Render("scroll") + "  " + render([]key.Binding{keys.Close})
	case m.edit != nil:
		left = lbl.Render("editing " + m.edit.set.Key)
	case m.modal:
		left = render(m.actionKeys())
	default:
		left = render(viewKeys(m.view))
	}
	if m.status != "" {
		left = t.Fg(t.Warn).Render(m.status)
	}
	right := kst.Render("tab") + " " + lbl.Render("views") + "  " + render([]key.Binding{keys.Help, keys.Quit})
	if lipgloss.Width(left)+lipgloss.Width(right)+4 > w {
		right = render([]key.Binding{keys.Help})
	}
	gap := max(w-lipgloss.Width(left)-lipgloss.Width(right)-2, 1)
	return pad(" "+left+strings.Repeat(" ", gap)+right, w)
}

func (m Model) modalBox(w, h int) string {
	t := m.th
	r, ok := m.selected()
	if !ok {
		return ""
	}
	bw := min(w-6, 104)
	inner := bw - 4
	title := t.Fg(t.Accent).Bold(true).Render(kit.Short(r.title, inner-20))
	if r.chip != "" {
		st := lipgloss.NewStyle().Bold(true).Reverse(true)
		if !t.Plain {
			st = lipgloss.NewStyle().Bold(true).Foreground(t.Surface).Background(r.chipC)
		}
		title += "  " + st.Render(" "+r.chip+" ")
	}
	lines := []string{title, ""}
	for _, e := range r.explain {
		lines = append(lines, t.Fg(t.Text).Italic(!t.Plain).Render(kit.Short(e, inner)))
	}
	if len(r.explain) > 0 {
		lines = append(lines, "")
	}
	kw := 0
	for _, kv := range r.detail {
		kw = max(kw, len(kv[0]))
	}
	for _, kv := range r.detail {
		k := t.Fg(t.Muted).Render(fmt.Sprintf("%-*s  ", kw, kv[0]))
		v := t.Fg(t.Text).Render(kv[1])
		if kv[0] == "url" || kv[0] == "pr" || kv[0] == "ref" {
			v = t.Fg(t.Accent).Underline(!t.Plain).Render(kv[1])
		}
		lines = append(lines, ansi.Truncate(k+v, inner, "…"))
	}
	var acts []string
	for _, b := range m.actionKeys() {
		acts = append(acts, t.Fg(t.Accent).Render(b.Help().Key)+" "+t.Fg(t.Muted).Render(b.Help().Desc))
	}
	foot := []string{"", t.Fg(t.Border).Render(strings.Repeat("─", inner)), strings.Join(acts, "   ")}
	if len(lines)+len(foot) > h-2 {
		lines = append(lines[:max(h-3-len(foot), 1)], t.Fg(t.Muted).Render("…"))
	}
	lines = append(lines, foot...)
	return m.surface(lines, bw)
}

func (m Model) textBox() string {
	t := m.th
	title := t.Fg(t.Accent).Bold(true).Render(m.textTitle)
	pct := t.Fg(t.Muted).Render(fmt.Sprintf("%3.0f%%", m.text.ScrollPercent()*100))
	return m.surface(append(append([]string{title, ""}, strings.Split(m.text.View(), "\n")...), pct), 0)
}

func (m Model) helpBox(w, h int) string {
	t := m.th
	k, l := t.Fg(t.Accent), t.Fg(t.Muted)
	lines := []string{t.Fg(t.Accent).Bold(true).Render("smithy stats " + t.G.Dot + " help"), ""}
	for _, b := range []key.Binding{keys.Next, keys.Prev, keys.Jump, keys.Up, keys.Left, keys.Enter, keys.Close, keys.Open,
		keys.Log, keys.Copy, keys.Cmd, keys.Accept, keys.Reject, keys.Unset, keys.Sort, keys.Type, keys.Pause, keys.Filter, keys.Refresh, keys.Help, keys.Quit} {
		lines = append(lines, k.Render(fmt.Sprintf("%-9s", b.Help().Key))+l.Render(b.Help().Desc))
	}
	lines = append(lines, k.Render(fmt.Sprintf("%-9s", "mouse"))+l.Render("click a tab or a row, double-click opens, wheel moves"), "")
	for v := view(0); v < nViews; v++ {
		lines = append(lines, t.Fg(t.Text).Bold(!t.Plain).Render(fmt.Sprintf("%d %-11s", (v+1)%10, viewNames[v]))+l.Render(meaning[v]))
	}
	if len(lines) > h-4 {
		lines = lines[:max(h-4, 1)]
	}
	bw := min(w-6, 110)
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], bw-4, "…")
	}
	return m.surface(lines, bw)
}
