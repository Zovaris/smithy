//go:build harness

package chat

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/Zovaris/smithy/internal/api"
	"github.com/Zovaris/smithy/internal/tui/kit"
)

// sideMin is the narrowest screen that shows the sidebar.
const sideMin = 120

// sideW is the sidebar's width: 34 columns, 40 from 160 columns on.
func (m chatView) sideW() int {
	if m.width >= 160 {
		return 40
	}
	return 34
}

// activityLabel is a collapsed run of tool calls and thoughts as one line: "+ 2 commands, 1 thought".
func activityLabel(tools []chatTool, thoughts int) string {
	kinds := []string{"command", "edit", "read", "tool"}
	n := map[string]int{}
	for _, tl := range tools {
		switch tl.Name {
		case "Bash", "Shell":
			n["command"]++
		case "Edit", "Write", "MultiEdit", "Diff":
			n["edit"]++
		case "Read", "Grep", "Glob", "LS":
			n["read"]++
		default:
			n["tool"]++
		}
	}
	kinds, n["thought"] = append(kinds, "thought"), thoughts
	var parts []string
	for _, k := range kinds {
		if c := n[k]; c > 0 {
			if c > 1 {
				k += "s"
			}
			parts = append(parts, fmt.Sprintf("%d %s", c, k))
		}
	}
	return "+ " + strings.Join(parts, ", ")
}

// kTokUp is a token count with a K or M suffix, as the context label shows it.
func kTokUp(n int64) string { return strings.ToUpper(kTok(n)) }

// turnFooter is the dim line under an answer: agent, model, how long the turn took, tok/s.
func turnFooter(agent, model string, took time.Duration, tps float64, sep string) string {
	var parts []string
	for _, s := range []string{agent, model} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	parts = append(parts, fmt.Sprintf("%.1fs", took.Seconds()))
	if tps >= 1 {
		parts = append(parts, fmt.Sprintf("~%.0f tok/s avg", tps))
	}
	return strings.Join(parts, sep)
}

// session is the open session's state; ok false before the first message.
func (m chatView) session() (chatSession, bool) {
	for i := range m.sessions {
		if s := &m.sessions[i]; s.id == m.current && s.id != "" {
			return *s, true
		}
	}
	return chatSession{}, false
}

// agentModel is "agent · model" for the open session, else the default.
func (m chatView) agentModel() string {
	if s, ok := m.session(); ok && s.agent != "" {
		return strings.Join(nonEmpty(s.agent, s.model), " "+m.th.G.Dot+" ")
	}
	return m.agentLabel()
}

// curModel is the open session's model, else the default one.
func (m chatView) curModel() string {
	if s, ok := m.session(); ok {
		if s.model != "" {
			return s.model
		}
		if strings.HasPrefix(s.agent, "api:") {
			_, model, _ := strings.Cut(s.agent, "/")
			return model
		}
		return ""
	}
	if m.setupSt != nil {
		return m.setupSt.Default.Model
	}
	return ""
}

func nonEmpty(ss ...string) []string {
	var out []string
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// harnessName is an agent's short name for a tight row: "claude", "codex", "anthropic".
func harnessName(agent string) string {
	agent = strings.TrimPrefix(strings.TrimPrefix(agent, "acp:"), "api:")
	agent, _, _ = strings.Cut(agent, "/")
	return agent
}

// sideOn reports whether the sidebar shows: wide enough and not turned off with /sidebar.
func (m chatView) sideOn() bool {
	if m.sideOff || m.width < sideMin || m.splitOn() || m.btwOn() {
		return false
	}
	s, _ := m.session()
	_, used, _, _ := m.activeContext()
	return len(m.pulse()) > 0 || used > 0 || s.links != nil || s.changes != nil || len(s.prs) > 0 || len(m.queues[m.current]) > 0 || (m.current != "" && (s.parent != "" || slices.ContainsFunc(m.sessions, func(session chatSession) bool { return session.parent == m.current })))
}

// tw is the transcript's width: the screen less the sidebar when it shows.
func (m chatView) tw() int {
	w := max(m.width, 20)
	if m.splitOn() {
		return m.paneW()
	}
	if m.btwOn() {
		return w - m.btwW() - 1
	}
	if m.sideOn() {
		w -= m.sideW() + sideGap
	}
	return w
}

// sideGap is the fixed gutter between the transcript's right edge and the sidebar.
const sideGap = 2

// sideX is the sidebar's first column: it ends on the page's right edge, the gutter before it.
func (m chatView) sideX() int { return max(m.width, 20) - m.pad() - m.sideW() }

// tabHit is where one tab sits in the tab strip: columns [x0, x1) open session id ("" is the
// unsent new session).
type tabHit struct {
	x0, x1 int
	id     string
}

// tabStrip is the row under the header bar: the sessions of this folder as tabs, the open one
// raised, bold and underlined, and a + that starts a new one. It returns where each tab and
// the + sit for clicks.
func (m chatView) tabStrip(w int) (string, []tabHit, int) {
	t := m.th
	p := strings.Repeat(" ", m.pad())
	type tab struct{ id, text string }
	list := m.listed()
	n, cur := len(list), 0
	if m.current == "" {
		n, cur = n+1, len(list)
	}
	for i := range list {
		if list[i].id == m.current {
			cur = i
		}
	}
	at := func(i int) tab {
		if i == len(list) {
			return tab{"", " new "}
		}
		s := &list[i]
		title := tabTitle(s.title)
		if title == "" {
			title = kit.Short(s.id, 8)
		}
		text := " " + title + " "
		if s.state == "running" {
			text = " " + t.Spinner(m.frame) + text
		}
		return tab{s.id, text}
	}
	room := w - len(p) - 4 - 4
	var tabs []tab
	lo, hi, used := cur, cur, 0
	if n > 0 {
		tb := at(cur)
		tabs, hi, used = []tab{tb}, cur+1, ansi.StringWidth(tb.text)+1
	}
	for lo > 0 || hi < n {
		right := hi < n && (lo == 0 || hi-1-cur <= cur-lo)
		i := lo - 1
		if right {
			i = hi
		}
		tb := at(i)
		if used+ansi.StringWidth(tb.text)+1 > room {
			break
		}
		used += ansi.StringWidth(tb.text) + 1
		if right {
			tabs, hi = append(tabs, tb), hi+1
		} else {
			tabs, lo = append([]tab{tb}, tabs...), lo-1
		}
	}
	total := n
	row := p
	if lo > 0 {
		row += t.Fg(t.Accent).Render("« ")
	}
	var hits []tabHit
	for _, tb := range tabs {
		x := ansi.StringWidth(row)
		if tb.id == m.current {
			row += m.chip(tb.text, t.Surface, t.Accent, true)
		} else {
			row += m.chip(tb.text, t.Muted, t.Raised, false)
		}
		hits = append(hits, tabHit{x, ansi.StringWidth(row), tb.id})
		row += " "
	}
	if hi < total {
		row += t.Fg(t.Accent).Render("» ")
	}
	x := ansi.StringWidth(row)
	row += m.chip(" + ", t.Accent, t.Raised, true)
	if ansi.StringWidth(row) > w {
		row = ansi.Truncate(row, w, "")
	}
	return row, hits, x
}

// tabFiller are openings a tab title drops: they say nothing about the session.
var tabFiller = []string{"please ", "can you ", "could you ", "would you ", "i want you to ", "i want to ", "i need you to ", "help me ", "let's ", "lets ", "go ahead and ", "now "}

// tabTitle is a session's tab label: its title without polite openings, cut at a word near 24
// cells, or with a middle ellipsis when one word is longer.
func tabTitle(title string) string {
	s := strings.Join(strings.Fields(kit.Clean(title)), " ")
	for changed := true; changed; {
		changed = false
		for _, f := range tabFiller {
			if len(s) > len(f) && strings.EqualFold(s[:len(f)], f) {
				s, changed = s[len(f):], true
			}
		}
	}
	s = strings.TrimRight(s, " ?.!,:;")
	if s == "" {
		return ""
	}
	s = strings.ToUpper(s[:1]) + s[1:]
	const most = 24
	if ansi.StringWidth(s) <= most {
		return s
	}
	out := ""
	for _, wd := range strings.Fields(s) {
		if ansi.StringWidth(out)+1+ansi.StringWidth(wd) > most-1 {
			break
		}
		out = strings.TrimSpace(out + " " + wd)
	}
	if ansi.StringWidth(out) >= 10 {
		return strings.TrimRight(out, " ,.:;") + "…"
	}
	r := []rune(s)
	return string(r[:most/2-1]) + "…" + string(r[len(r)-(most/2-1):])
}

// sidebar is the right column beside the transcript, h rows: the session's title, its context
// and spend, and the PRs and issues linked to it.
func (m chatView) sideRows() (rows, urls []string) {
	t := m.th
	s, _ := m.session()
	dim, txt := t.Fg(t.Dim), t.Fg(t.Text)
	iw := m.sideW() - 4
	head := func(n string) string { return t.Fg(t.Accent).Bold(true).Render(n) }
	two := func(l, r string) string { return spread(l, r, iw) }
	turns := m.pulse()
	if m.current != "" {
		var related []chatSession
		for _, session := range m.sessions {
			if session.id == s.parent || session.parent == m.current {
				related = append(related, session)
			}
		}
		if len(related) > 0 {
			rows = append(rows, head("sessions"))
			urls = append(urls, "")
			for _, session := range related {
				id := session.id
				title := session.title
				if title == "" {
					title = id
				}
				glyph, accent := m.sessionGlyph(session.state)
				lead := "└ "
				if id == s.parent {
					lead = "↑ "
				}
				harness := harnessName(session.agent)
				left := dim.Render(lead) + t.Fg(accent).Render(glyph) + " " + txt.Render(kit.Short(kit.Clean(title), max(iw-6-ansi.StringWidth(harness), 4)))
				rows = append(rows, two(left, dim.Render(harness)))
				urls = append(urls, "session:"+id)
			}
			rows = append(rows, "")
		}
	}
	rows = append(rows, head("pulse"))
	if len(turns) > 0 {
		if vals := turns[max(len(turns)-iw, 0):]; len(vals) > 1 {
			rows = append(rows, t.Fg(t.Accent).Render(kit.Sparkline(vals, len(vals), t.G.Ticks)))
		}
		n := 0
		for _, v := range turns {
			n += v
		}
		rows = append(rows, dim.Render(fmt.Sprintf("%d turn%s %s %d step%s", len(turns), plural(len(turns)), t.G.Dot, n, plural(n))))
	} else {
		rows = append(rows, dim.Render("no turns yet"))
	}
	if m.branch != "" && s.changes == nil {
		rows = append(rows, dim.Render(kit.Short("on "+m.branch, iw)))
	}
	rows = append(rows, "", head("context"))
	_, used, win, estimated := m.activeContext()
	count := kTokUp(used)
	if estimated {
		count = "~" + count
	}
	switch {
	case used > 0 && win > 0:
		pct := int((used*100 + win/2) / win)
		rows = append(rows, m.meter(iw, float64(used)/float64(win)))
		rows = append(rows, two(txt.Render(count)+dim.Render(" of "+kTokUp(win)), t.Fg(t.Strong).Render(fmt.Sprintf("%d%%", pct))))
	case used > 0:
		rows = append(rows, txt.Render(count+" tokens"))
	case win > 0:
		rows = append(rows, m.meter(iw, 0), dim.Render(kTokUp(win)+" window"))
	default:
		rows = append(rows, dim.Render("—"))
	}
	if c := m.cacheIndicator(); c != "" {
		rows = append(rows, two(dim.Render("cache"), txt.Render(strings.TrimPrefix(c, "cache "))))
	}
	if c, ok := m.cost[m.current]; ok {
		r := t.Fg(t.Strong).Render(fmt.Sprintf("$%.2f", c))
		if all := m.totalCost(); all > c+0.005 {
			r += dim.Render(fmt.Sprintf(" of $%.2f", all))
		}
		rows = append(rows, two(dim.Render("spent"), r))
	}
	if work, files := m.workDone(iw); work != "" {
		rows = append(rows, "", head("work"), txt.Render(work))
		for _, f := range files {
			rows = append(rows, t.Fg(t.Info).Render(t.G.On+" ")+dim.Render(f))
		}
	}
	if cr, cu := m.sideChanges(s, iw); len(cr) > 0 {
		rows = append(rows, "", head("changes"))
		urls = append(urls, make([]string, len(rows)-len(urls))...)
		rows, urls = append(rows, cr...), append(urls, cu...)
	}
	if q := m.queues[m.current]; len(q) > 0 {
		rows = append(rows, "", head("queued"))
		for i, x := range q[:min(len(q), 3)] {
			rows = append(rows, t.Fg(t.Accent).Render(fmt.Sprintf("%d ", i+1))+txt.Render(kit.Short(kit.Clean(x), iw-2)))
		}
	}
	lr, lu := m.sideLinks(s, iw)
	if len(lu) > 0 && !(len(lr) == 1 && lu[0] == "" && strings.Contains(ansi.Strip(lr[0]), "no PRs")) {
		rows = append(rows, "", head("links"))
		urls = append(urls, make([]string, len(rows)-len(urls))...)
		urls = append(urls, lu...)
		rows = append(rows, lr...)
	}
	return rows, urls
}

// workDone is what the open session did: its tool calls counted by kind, and the last files it
// edited, each cut to w.
func (m chatView) workDone(w int) (string, []string) {
	var tools []chatTool
	var files []string
	for _, c := range m.msgs {
		if c.tool == nil {
			continue
		}
		tools = append(tools, *c.tool)
		switch c.tool.Name {
		case "Edit", "Write", "MultiEdit":
			if f := c.tool.Arg; f != "" && !slices.Contains(files, f) {
				files = append(files, f)
			}
		}
	}
	if len(tools) == 0 {
		return "", nil
	}
	if len(files) > 4 {
		files = files[len(files)-4:]
	}
	for i, f := range files {
		files[i] = kit.Short(f, w-2)
	}
	return strings.TrimPrefix(activityLabel(tools, 0), "+ "), files
}

func (m chatView) sidebar(h int) []string {
	t := m.th
	iw := m.sideW() - 4
	rows, _ := m.sideRows()
	note := m.whereNote()
	out := make([]string, h)
	side := on(t.Raised)
	for i := range out {
		r := ""
		if i > 0 && i-1 < len(rows) {
			r = rows[i-1]
		}
		if k := len(note) - (h - i); k >= 0 && k < len(note) && i > len(rows) {
			r = t.Fg(t.Dim).Render(note[k])
		}
		out[i] = fill(side, m.sideW(), "  "+ansi.Truncate(r, iw, "…"))
	}
	return out
}

// meter is a flat bar w cells wide, frac of it in the accent on the overlay tier; without colour
// it is a run of # and . cells.
func (m chatView) meter(w int, frac float64) string {
	t := m.th
	n := max(0, min(w, int(frac*float64(w)+0.5)))
	if n == 0 && frac > 0 && w > 0 {
		n = 1
	}
	if t.Plain || t.Accent == nil {
		return strings.Repeat("#", n) + strings.Repeat(".", w-n)
	}
	return on(t.Accent).Render(strings.Repeat(" ", n)) + on(t.Overlay).Render(strings.Repeat(" ", w-n))
}

// besideSide pads each transcript row to tw and puts the sidebar to the right of the first n
// rows, so it ends on the input band's last row.
func (m chatView) besideSide(body []string, n int) []string {
	if !m.sideOn() {
		return body
	}
	n = min(n, len(body))
	x, side := m.sideX(), m.sidebar(n)
	p := strings.Repeat(" ", m.pad())
	for i, r := range body[:n] {
		r = ansi.Truncate(r, x, "")
		body[i] = r + strings.Repeat(" ", max(x-ansi.StringWidth(r), 0)) + side[i] + p
	}
	return body
}

// qaRows is an answered question kept in the transcript: the question dim, the answer below.
func (m chatView) qaRows(c *chatMsg, w int) []string {
	t := m.th
	ans := m.chip(" "+kit.Short(c.ans, 30)+" ", t.Surface, t.Accent, true)
	q := t.Fg(t.Text).Render(kit.Short(c.text, m.textWidth(w)-ansi.StringWidth(ans)-4))
	return []string{m.spreadLane(w, t.Fg(t.Warn).Render("?"), m.railMark(false), t.Border, q, ans, nil), m.gap(w)}
}

// answered reports whether session id's turn has agent text since your last message and no
// footer yet, so a footer goes only under an answer, once.
func (m chatView) answered(id string) bool {
	msgs := m.convs[id]
	if id == m.current {
		msgs = m.msgs
	}
	for i := len(msgs) - 1; i >= 0; i-- {
		switch c := msgs[i]; {
		case c.who == "you", c.kind == "foot":
			return false
		case c.who == "agent":
			return true
		}
	}
	return false
}

// keepQA leaves the answered question id in the transcript as a compact Q → A block, once:
// whichever comes first, our post's reply or the daemon's answered event.
func (m *chatView) keepQA(id, answer string) {
	for _, d := range m.pending {
		if d.ID == id && answer != "" && d.Session != "" {
			m.into(d.Session, chatMsg{who: "daemon", kind: "qa", text: d.Question, ans: answer})
		}
	}
}

// sideLinks is the sidebar's Links block: the live PRs, issues and URLs when the daemon sent
// them, else the PR URLs the session recorded. urls says, per row, which link a click opens;
// a link's first row ends in a × that removes it.
func (m chatView) sideLinks(s chatSession, iw int) (rows, urls []string) {
	t := m.th
	dim, link := t.Fg(t.Dim), t.Fg(t.Info)
	x := dim.Render("×")
	head := func(u, label string, c color.Color, state string) {
		r := t.Fg(c).Render(t.G.On+" ") + link.Render(label+" ") + t.Fg(t.Text).Render(state)
		r = ansi.Truncate(r, iw-2, "…")
		rows = append(rows, r+strings.Repeat(" ", max(iw-2-ansi.StringWidth(r), 0))+" "+x)
		urls = append(urls, u)
	}
	sub := func(u, text string) {
		rows, urls = append(rows, dim.Render(kit.Short(text, iw))), append(urls, u)
	}
	if l := s.links; l != nil {
		for _, p := range l.PRs {
			if shownInChanges(s.changes, p.URL) {
				continue
			}
			col, badge := t.Muted, ""
			switch p.Checks {
			case "green":
				col, badge = t.Ok, dim.Render("ci ")+t.Fg(t.Ok).Render(t.G.Pass)
			case "red":
				col, badge = t.Err, dim.Render("ci ")+t.Fg(t.Err).Render(t.G.Fail)
			case "":
			default:
				col, badge = t.Warn, dim.Render("ci ")+t.Fg(t.Warn).Render(t.Spinner(m.frame))
			}
			head(p.URL, fmt.Sprintf("PR #%d", p.Number), col, kit.Short(p.Title, iw-12))
			state := dim.Render(strings.ToLower(p.State))
			if badge != "" {
				state = badge + dim.Render(" "+t.G.Dot+" ") + state
			}
			rows, urls = append(rows, "  "+state), append(urls, p.URL)
		}
		for _, is := range l.Issues {
			head(is.URL, is.ID, t.Muted, is.Status)
			sub(is.URL, is.Title)
		}
		for _, u := range l.URLs {
			head(u.URL, u.Host, t.Muted, "")
			sub(u.URL, u.Title)
		}
		if l.Error != "" {
			for _, e := range strings.Split(ansi.Wordwrap(l.Error, iw, ""), "\n") {
				rows, urls = append(rows, t.Fg(t.Muted).Render(e)), append(urls, "")
			}
		}
	} else {
		for _, u := range s.prs {
			rows, urls = append(rows, link.Render(kit.Short(strings.TrimPrefix(u, "https://github.com/"), iw))), append(urls, u)
		}
	}
	if len(rows) == 0 {
		rows, urls = append(rows, dim.Render("no PRs or issues yet")), append(urls, "")
	}
	return rows, urls
}

// changesMine is how many of your other open PRs the changes section lists.
const changesMine = 3

func shownInChanges(c *api.SessionChanges, u string) bool {
	if c == nil {
		return false
	}
	if c.PR != nil && c.PR.URL == u {
		return true
	}
	return slices.ContainsFunc(c.Mine[:min(len(c.Mine), changesMine)], func(p api.ChangePR) bool { return p.URL == u })
}

// sideChanges is the sidebar's changes block: the folder's branch and uncommitted lines, the
// branch's open PR and a few of your other open PRs; a PR row opens it ("open:" URLs).
func (m chatView) sideChanges(s chatSession, iw int) (rows, urls []string) {
	c := s.changes
	if c == nil {
		return nil, nil
	}
	t := m.th
	dim, txt := t.Fg(t.Dim), t.Fg(t.Muted)
	sep := dim.Render(" " + t.G.Dot + " ")
	add := func(r, u string) { rows, urls = append(rows, r), append(urls, u) }
	if c.Branch != "" {
		add(txt.Render(kit.Short(c.Branch, iw)), "")
	}
	if c.Files > 0 {
		add(t.Fg(m.tint(t.Ok)).Render(fmt.Sprintf("+%d", c.Added))+" "+t.Fg(m.tint(t.Err)).Render(fmt.Sprintf("−%d", c.Removed))+sep+dim.Render(fmt.Sprintf("%d file%s", c.Files, plural(c.Files))), "")
	} else {
		add(dim.Render("no uncommitted changes"), "")
	}
	if !c.GH {
		return rows, urls
	}
	checks := func(p api.ChangePR) (string, string) {
		switch p.Checks {
		case "ok":
			return dim.Render(t.G.Pass), dim.Render("checks ok")
		case "failing":
			return t.Fg(t.Err).Render(t.G.Fail), t.Fg(t.Err).Render("failing")
		case "pending":
			return dim.Render(t.Spinner(m.frame)), dim.Render("pending")
		}
		return " ", ""
	}
	pr := func(p api.ChangePR) string {
		g, _ := checks(p)
		num := dim.Render(fmt.Sprintf("#%d ", p.Number))
		return spread(num+txt.Render(kit.Short(kit.Clean(p.Title), max(iw-ansi.StringWidth(num)-2, 4))), g, iw)
	}
	if p := c.PR; p != nil {
		add(pr(*p), "open:"+p.URL)
		var state []string
		if p.Draft {
			state = append(state, dim.Render("draft"))
		}
		if _, word := checks(*p); word != "" {
			state = append(state, word)
		}
		if len(state) > 0 {
			add("  "+strings.Join(state, sep), "open:"+p.URL)
		}
	}
	if len(c.Mine) > 0 {
		add(dim.Render("your open PRs"), "")
		for _, p := range c.Mine[:min(len(c.Mine), changesMine)] {
			add(pr(p), "open:"+p.URL)
		}
		if n := len(c.Mine) - changesMine; n > 0 {
			add(dim.Render(fmt.Sprintf("+%d more", n)), "")
		}
	}
	return rows, urls
}

// tint is c pulled halfway to Muted: a signal that reads as colour without shouting; 16-colour
// terminals keep c, since a blend would round to some other basic colour.
func (m chatView) tint(c color.Color) color.Color {
	if c == nil || m.th.Muted == nil || m.th.Profile() < colorprofile.ANSI256 {
		return c
	}
	return lipgloss.Blend1D(3, c, m.th.Muted)[1]
}

// wash is c faded a sixth of the way from the open-block tier: the subtle tint behind a pill
// such as the composer's command chip. Without truecolor or 256 colours it is the overlay tier.
func (m chatView) wash(c color.Color) color.Color {
	t := m.th
	if c == nil || t.Focus == nil || t.Profile() < colorprofile.ANSI256 {
		return t.Overlay
	}
	return lipgloss.Blend1D(7, t.Focus, c)[1]
}

// pulse is the open session's work per turn: tool calls and answers between your prompts, the
// session's rhythm for the sidebar's sparkline.
func (m chatView) pulse() []int {
	var out []int
	for _, c := range m.msgs {
		switch {
		case c.who == "you":
			out = append(out, 0)
		case len(out) > 0 && (c.tool != nil || c.who == "agent" || c.sh != nil):
			out[len(out)-1]++
		}
	}
	return out
}
