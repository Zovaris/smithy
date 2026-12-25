package chat

import (
	"cmp"
	"context"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/Zovaris/smithy/apps/cli/internal/work/stats"
	"github.com/charmbracelet/x/ansi"
)

// statsAPI is the daemon's GET /v1/stats: the forge's views as tables.
type statsAPI interface {
	Stats(ctx context.Context, p stats.Period) (stats.Report, error)
}

// statsPanel is /stats: the report, the period it counts, the open view, the selected row and whether
// its detail shows.
type statsPanel struct {
	rep    *stats.Report
	period stats.Period
	err    string
	tab    int
	sel    int
	open   bool
	seq    int
}

type statsMsg struct {
	seq int
	r   stats.Report
	err error
}

type statsTickMsg struct{ seq int }

// statsEvery is how often an open /stats reloads.
const statsEvery = 5 * time.Second

// openStats is /stats: the forge's views (Overview, Agents, Incoming, Decisions…) in one box.
func (m chatView) openStats() (chatView, tea.Cmd) {
	if _, ok := m.cfg.(statsAPI); !ok {
		m.system("/stats needs a daemon this chat can reach")
		return m, nil
	}
	m.forge = statsPanel{seq: m.forge.seq + 1, tab: m.forge.tab, period: m.forge.period}
	m.overlay = overlayStats
	return m, m.loadStats()
}

func (m chatView) loadStats() tea.Cmd {
	a, ok := m.cfg.(statsAPI)
	if !ok {
		return nil
	}
	seq, p := m.forge.seq, cmp.Or(m.forge.period, stats.Day)
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		r, err := a.Stats(m.scopeCtx(ctx), p)
		return statsMsg{seq: seq, r: r, err: err}
	}
}

func (m chatView) statsLoaded(msg statsMsg) (chatView, tea.Cmd) {
	if msg.seq != m.forge.seq || m.overlay != overlayStats {
		return m, nil
	}
	m.forge.err = ""
	if msg.err != nil {
		m.forge.err = msg.err.Error()
	} else {
		m.forge.rep = &msg.r
		m.forge.sel = m.statsStep(min(m.forge.sel, max(len(m.statsRows())-1, 0)), 0)
	}
	seq := m.forge.seq
	return m, tick(statsEvery, func(time.Time) tea.Msg { return statsTickMsg{seq: seq} })
}

func (m chatView) statsView() (stats.View, bool) {
	if m.forge.rep == nil || m.forge.tab >= len(m.forge.rep.Views) {
		return stats.View{}, false
	}
	return m.forge.rep.Views[m.forge.tab], true
}

func (m chatView) statsRows() []stats.Row {
	v, _ := m.statsView()
	return v.Rows
}

func (m chatView) statsKey(msg tea.KeyPressMsg) (chatView, tea.Cmd) {
	k := msg.String()
	n := len(m.statsRows())
	if m.forge.open {
		switch k {
		case "esc", "q", "left", "enter":
			m.forge.open = false
		case "o":
			return m.statsOpenURL()
		}
		return m, nil
	}
	switch k {
	case "esc", "q":
		m.overlay = overlayNone
		m.forge.seq++
	case "right", "l", "tab":
		m.forge.tab = (m.forge.tab + 1) % len(stats.Names)
		m.forge.sel = m.statsStep(0, 0)
	case "left", "h", "shift+tab":
		m.forge.tab = (m.forge.tab + len(stats.Names) - 1) % len(stats.Names)
		m.forge.sel = m.statsStep(0, 0)
	case "up", "k":
		m.forge.sel = m.statsStep(m.forge.sel, -1)
	case "down", "j":
		m.forge.sel = m.statsStep(m.forge.sel, 1)
	case "enter":
		if m.forge.sel < n && len(m.statsRows()[m.forge.sel].Detail) > 0 {
			m.forge.open = true
		}
	case "o":
		return m.statsOpenURL()
	case "r":
		m.forge.seq++
		return m, m.loadStats()
	case "p":
		i := slices.Index(stats.Periods, cmp.Or(m.forge.period, stats.Day))
		m.forge.period = stats.Periods[(i+1)%len(stats.Periods)]
		m.forge.seq++
		return m, m.loadStats()
	default:
		if len(k) == 1 && k[0] >= '0' && k[0] <= '9' {
			i := int(k[0]-'0') - 1
			if i < 0 {
				i = 9
			}
			m.forge.tab = i
			m.forge.sel = m.statsStep(0, 0)
		}
	}
	return m, nil
}

func (m chatView) statsOpenURL() (chatView, tea.Cmd) {
	rs := m.statsRows()
	if m.forge.sel >= len(rs) || rs[m.forge.sel].URL == "" {
		return m, nil
	}
	u := rs[m.forge.sel].URL
	return m, func() tea.Msg {
		if err := kit.OpenURL(u); err != nil {
			return sessionErrMsg{what: "open " + u, err: err}
		}
		return nil
	}
}

func (m chatView) toneColor(tone string) color.Color {
	t := m.th
	switch tone {
	case "ok":
		return t.Ok
	case "warn":
		return t.Warn
	case "err":
		return t.Err
	case "accent":
		return t.Accent
	case "muted":
		return t.Muted
	}
	return t.Text
}

// statsWidths fits the columns to w: each at its widest cell (capped), the widest shrunk first.
func statsWidths(v stats.View, w int) []int {
	ws := make([]int, len(v.Cols))
	for i, c := range v.Cols {
		ws[i] = ansi.StringWidth(c)
	}
	for _, r := range v.Rows {
		if r.Head {
			continue
		}
		for i, c := range r.Cells {
			if i < len(ws) {
				ws[i] = max(ws[i], min(ansi.StringWidth(c), 48))
			}
		}
	}
	gap := 2 * max(len(ws)-1, 0)
	for {
		total := gap
		big := 0
		for i, x := range ws {
			total += x
			if x > ws[big] {
				big = i
			}
		}
		if total <= w || ws[big] <= 4 {
			return ws
		}
		ws[big] = max(ws[big]-(total-w), 4)
	}
}

func padCell(s string, w int) string {
	s = ansi.Truncate(kit.Clean(s), w, "…")
	return s + strings.Repeat(" ", max(w-ansi.StringWidth(s), 0))
}

// statsBox draws /stats: view tabs, what the view holds, then its table, or the selected row's detail.
func (m chatView) statsBox(screen []string, w, h int) []string {
	t := m.th
	bw := max(min(150, w-6), min(w, 40))
	bh := max(h-2, 12)
	bg, focus := on(t.Raised), on(t.Focus)
	row := func(s string) string { return fill(bg, bw, s) }
	top := t.Fg(t.Accent).Inherit(bg).Render(strings.Repeat("▄", bw))
	if t.Plain || !t.G.Unicode {
		top = row("")
	}
	sub := "the forge: workers, intake, what needs you"
	if r := m.forge.rep; r != nil {
		sub = r.Repo + " " + t.G.Dot + " " + r.Watch
		if r.Demo {
			sub += " " + t.G.Dot + " demo"
		}
	}
	title := "  " + t.Fg(t.Strong).Bold(true).Render("Stats") + t.Fg(t.Muted).Render("   "+kit.Clean(sub)+" · "+m.scopeTag()+" · "+m.forge.period.Words())
	out := []string{top, fill(focus, bw, spread(title, t.Fg(t.Dim).Render("esc")+"  ", bw))}
	chips := "  "
	for i, n := range stats.Names {
		if i == m.forge.tab {
			chips += m.chip(" "+n+" ", t.Surface, t.Accent, true)
		} else {
			chips += m.chip(" "+n+" ", t.Muted, t.Overlay, false)
		}
		chips += bg.Render(" ")
	}
	out = append(out, row(ansi.Truncate(chips, bw, "…")))
	foot := fill(on(t.Overlay), bw, "  "+keyHints(t, "←→", "view", "↑↓", "row", "enter", "details", "o", "open link", "p", "period", "r", "reload", "esc", "close"))
	v, ok := m.statsView()
	switch {
	case m.forge.err != "" && !ok:
		out = append(out, row(""), row("  "+t.Fg(t.Err).Render(kit.Short(kit.Clean("could not read the stats: "+m.forge.err), bw-4))))
		return m.overBox(screen, append(out, row(""), foot), w)
	case !ok:
		out = append(out, row(""), row("  "+t.Fg(t.Muted).Render("reading the forge…")))
		return m.overBox(screen, append(out, row(""), foot), w)
	}
	out = append(out, row("  "+t.Fg(t.Muted).Render(ansi.Truncate(v.Meaning, bw-4, "…"))))
	if n := m.forge.rep.Note; n != "" {
		out = append(out, row("  "+t.Fg(t.Warn).Render(ansi.Truncate(kit.Clean(n), bw-4, "…"))))
	}
	out = append(out, row(""))
	body := max(bh-len(out)-2, 3)
	rs := v.Rows
	if m.forge.open && m.forge.sel < len(rs) {
		r := rs[m.forge.sel]
		out = append(out, row("  "+t.Fg(m.toneColor(r.Tone)).Bold(true).Render(ansi.Truncate(kit.Clean(strings.Join(r.Cells[:min(2, len(r.Cells))], "  ")), bw-4, "…"))), row(""))
		for i, d := range r.Detail {
			if i >= body-2 {
				break
			}
			out = append(out, row("  "+t.Fg(t.Muted).Render(padCell(d[0], 12))+"  "+t.Fg(t.Text).Render(ansi.Truncate(kit.Clean(d[1]), bw-18, "…"))))
		}
		foot = fill(on(t.Overlay), bw, "  "+keyHints(t, "o", "open link", "esc", "back"))
		return m.overBox(screen, append(out, row(""), foot), w)
	}
	if len(rs) == 0 {
		out = append(out, row("  "+t.Fg(t.Muted).Italic(true).Render("Nothing here yet.")))
		return m.overBox(screen, append(out, row(""), foot), w)
	}
	ws := statsWidths(v, bw-6)
	if strings.TrimSpace(strings.Join(v.Cols, "")) != "" {
		var hs []string
		for i, c := range v.Cols {
			hs = append(hs, padCell(c, ws[i]))
		}
		out = append(out, row("    "+t.Fg(t.Dim).Render(strings.Join(hs, "  "))))
		body--
	}
	start := 0
	if m.forge.sel >= body {
		start = m.forge.sel - body + 1
	}
	rail := t.Fg(t.Accent).Render(railGlyph(t.G.Unicode))
	for i := start; i < len(rs) && i < start+body; i++ {
		r := rs[i]
		if r.Head {
			out = append(out, row("    "+t.Fg(t.Accent).Bold(true).Render(ansi.Truncate(kit.Clean(strings.TrimSpace(strings.Join(r.Cells, "  "))), bw-6, "…"))))
			continue
		}
		var cs []string
		for j, c := range r.Cells {
			if j >= len(ws) {
				break
			}
			st := t.Fg(t.Text)
			if j == 0 || (len(ws) > 2 && j != 1) {
				st = t.Fg(t.Muted)
			}
			if r.Tone != "" && (j == 0 || isStatusCol(v.Cols[j])) {
				st = t.Fg(m.toneColor(r.Tone))
			}
			cs = append(cs, st.Render(padCell(c, ws[j])))
		}
		line := strings.Join(cs, "  ")
		if i == m.forge.sel {
			out = append(out, fill(focus, bw, "  "+rail+" "+line))
		} else {
			out = append(out, row("    "+line))
		}
	}
	if len(rs) > body {
		out = append(out, row("    "+t.Fg(t.Dim).Render(fmt.Sprintf("%d of %d", m.forge.sel+1, len(rs)))))
	}
	return m.overBox(screen, append(out, row(""), foot), w)
}

// isStatusCol is a column the row's tone colors: its stage, result or state.
func isStatusCol(c string) bool {
	switch c {
	case "stage", "result", "outcome", "state", "kind", "":
		return true
	}
	return false
}

// startStats loads /stats when the chat opens on it (smithy stats).
func (m chatView) startStats() tea.Cmd {
	if m.overlay != overlayStats {
		return nil
	}
	return m.loadStats()
}

// statsStep moves the selection d rows (0: stay), wrapping and skipping heading rows; it lands on
// i itself when i is not a heading, else the next row that is not.
func (m chatView) statsStep(i, d int) int {
	rs := m.statsRows()
	n := len(rs)
	if n == 0 {
		return 0
	}
	step := d
	if step == 0 {
		step = 1
	} else {
		i = wrapStep(i, d, n)
	}
	for range n {
		if !rs[i].Head {
			return i
		}
		i = wrapStep(i, step, n)
	}
	return i
}
