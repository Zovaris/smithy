package chat

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

// askCard is the state of the question card: which decision it shows, the selected row (the
// options, then "Other"), the options picked on a multi-select question and the free text.
type askCard struct {
	id      string
	sel     int
	picked  map[int]bool
	other   string
	step    int       // the question a stepped ask is on
	answers []string  // a stepped ask's answers so far ("" skipped)
	whole   bool      // shows the decision's detail (the whole plan of an idea) instead of the question
	at      int       // the first line of it on screen
	popped  time.Time // when a question arriving opened the card on its own; zero once seen or opened by you
}

// newAskCard is the card for d, on its first option; on deny for a proxy ask, so an enter typed for
// something else as the card opens never sends a key.
func newAskCard(d api.Decision) askCard {
	c := askCard{id: d.ID, picked: map[int]bool{}}
	if isSecret(d.ID) {
		c.sel = max(slices.Index(d.Options, "deny"), 0)
	}
	return c
}

// askSettle is how long a card that popped up on its own ignores digits: a number typed for
// something else as it appears neither answers it nor opens a recent session.
const askSettle = 600 * time.Millisecond

// offerAsk opens the card for the first waiting decision when nothing else is open and the
// composer is empty, so a question never takes the keys of a message being typed. A question
// the user closed with esc stays closed until they open it again.
func (m *chatView) offerAsk() {
	if len(m.pending) == 0 || m.overlay != overlayNone || m.input.Value() != "" || len(m.images) > 0 || m.welcome != welcomeOff {
		return
	}
	if m.card.id == m.pending[0].ID {
		return
	}
	m.openAsk()
	m.card.popped = m.clockNow()
}

// openAsk shows the card for the first waiting decision.
func (m *chatView) openAsk() {
	if len(m.pending) == 0 {
		m.system("nothing waits on you")
		return
	}
	m.sortPending()
	m.card = newAskCard(m.pending[0])
	m.overlay = overlayAsk
}

func (m chatView) askKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if len(m.pending) == 0 || m.pending[0].ID != m.card.id {
		m.overlay = overlayNone
		return m, nil
	}
	d := m.askCur()
	n := len(d.Options)
	last := n // the "Other" row
	if onlyOptions(d) {
		last = n - 1
	}
	onOther := m.card.sel == n
	k := msg.String()
	if m.card.whole {
		page := m.wholeRoom()
		end := max(len(m.wholeLines(d))-page, 0)
		switch k {
		case "esc", "ctrl+o":
			m.card.whole = false
		case "up":
			m.card.at--
		case "down":
			m.card.at++
		case "pgup":
			m.card.at -= page
		case "pgdown", "space":
			m.card.at += page
		case "home":
			m.card.at = 0
		case "end":
			m.card.at = end
		}
		m.card.at = min(max(m.card.at, 0), end)
		return m, nil
	}
	switch k {
	case "ctrl+o":
		if d.Detail != "" {
			m.card.whole, m.card.at, m.chill = true, 0, nil
		}
		return m, nil
	case "esc":
		if len(m.pending[0].Questions) > 1 {
			return m, m.stepAnswer("")
		}
		m.overlay = overlayNone
		return m, nil
	case "ctrl+g":
		if d.Session != "" && d.Session != m.current {
			m.open(d.Session)
		}
		if d.Session != "" {
			m.chill = nil
		}
		return m, nil
	case "up":
		m.card.sel = max(m.card.sel-1, 0)
		return m, nil
	case "down", "tab":
		m.card.sel = min(m.card.sel+1, last)
		return m, nil
	case "backspace":
		if r := []rune(m.card.other); len(r) > 0 {
			m.card.other = string(r[:len(r)-1])
		}
		return m, nil
	case "enter":
		if onOther || m.card.other != "" && !d.Multi {
			if a := strings.TrimSpace(m.card.other); a != "" {
				return m, m.stepAnswer(a)
			}
			return m, nil
		}
		if !d.Multi {
			return m, m.stepAnswer(d.Options[m.card.sel])
		}
		var as []string
		for i, o := range d.Options {
			if m.card.picked[i] {
				as = append(as, o)
			}
		}
		if len(as) == 0 {
			as = []string{d.Options[m.card.sel]}
		}
		return m, m.stepAnswer(strings.Join(as, ", "))
	case "space":
		if d.Multi && !onOther {
			m.card.picked[m.card.sel] = !m.card.picked[m.card.sel]
			return m, nil
		}
	}
	t := msg.Text
	if k == "space" {
		t = " "
	}
	if t == "" {
		return m, nil
	}
	if len(t) == 1 && t[0] >= '1' && t[0] <= '9' && m.card.other == "" && int(t[0]-'1') < n {
		if !m.card.popped.IsZero() && m.clockNow().Sub(m.card.popped) < askSettle {
			m.card.popped = time.Time{}
			m.status("a question just opened: press " + t + " again to answer it")
			return m, nil
		}
		i := int(t[0] - '1')
		if !d.Multi {
			return m, m.stepAnswer(d.Options[i])
		}
		m.card.sel, m.card.picked[i] = i, !m.card.picked[i]
		return m, nil
	}
	if last < n {
		return m, nil
	}
	m.card.sel, m.card.other = n, m.card.other+t
	return m, nil
}

// isAsk reports an agent's question (it takes a free answer); a warden decision, a guard or a
// permission is a decision.
func isAsk(d api.Decision) bool {
	for _, p := range []string{"decide:", "guard:", "perm:", "intake:", events.SecretPrefix} {
		if strings.HasPrefix(d.ID, p) {
			return false
		}
	}
	return true
}

// onlyOptions reports a decision that takes one of its options and nothing else: a proxy ask, and what
// a chat idea asks unless the answer can be a change to its plan.
func onlyOptions(d api.Decision) bool {
	return strings.HasPrefix(d.ID, "intake:") && !d.Other || isSecret(d.ID)
}

// wholeLines is a decision's detail as styled text at the panel's width.
func (m chatView) wholeLines(d api.Decision) []string {
	ls := strings.Split(d.Detail, "\n")
	for i := range ls {
		ls[i] = kit.Clean(ls[i])
	}
	return m.previewLines(strings.TrimRight(strings.Join(ls, "\n"), "\n"), max(m.tw()-2*m.pad()-8, 10))
}

// wholeRoom is how many of those lines fit: the panel then covers the transcript.
func (m chatView) wholeRoom() int {
	return max(m.height-len(m.composer(m.tw()))-headRows-9, 3)
}

// askFrom names the session a decision came from when it is not the open one: "from" its title,
// project and short id. A warden or workflow question, or one from the open session (outside
// /chill), gets "".
func (m chatView) askFrom(d api.Decision) string {
	if d.Session == "" || d.Session == m.current && m.chill == nil {
		return ""
	}
	return "from " + m.sessionLabel(d.Session)
}

// sessionLabel is a session's title, project and short id, for a notice shown outside its chat.
func (m chatView) sessionLabel(id string) string {
	parts := []string{}
	for _, s := range m.sessions {
		if s.id == id {
			if s.title != "" {
				parts = append(parts, s.title)
			}
			if s.dir != "" {
				parts = append(parts, projectName(s.dir))
			}
		}
	}
	return strings.Join(append(parts, shortSessionID(id)), " · ")
}

// shortSessionID is an id without its "s-" prefix, cut to 8 characters.
func shortSessionID(id string) string {
	id = strings.TrimPrefix(id, "s-")
	if len(id) > 8 {
		id = id[:8]
	}
	return id
}

// askCur is the open question: the decision itself, or the step a stepped ask is on.
func (m chatView) askCur() api.Decision {
	d := m.pending[0]
	if len(d.Questions) > 1 && m.card.step < len(d.Questions) {
		q := d.Questions[m.card.step]
		d.Question, d.Options, d.Previews, d.Topic, d.Other, d.Multi = q.Question, q.Options, q.Previews, q.Topic, q.Other, false
	}
	return d
}

// stepAnswer records a for the open question. A stepped ask moves to its next question and sends
// every answer together after the last; a plain one sends a at once. "" is a skipped step.
func (m *chatView) stepAnswer(a string) tea.Cmd {
	qs := m.pending[0].Questions
	if len(qs) < 2 {
		return m.answer(a)
	}
	m.card.answers = append(m.card.answers, a)
	if m.card.step+1 < len(qs) {
		m.card.step++
		m.card.sel, m.card.other, m.card.picked = 0, "", map[int]bool{}
		return nil
	}
	return m.answer(api.JoinAnswers(qs, m.card.answers))
}

// askBox is the Questions panel docked above the input: the question, its options numbered with
// a muted description line under each (text after " — "), then "Type your own answer". The
// transcript above stays readable; only the rows the panel needs are covered.
func (m chatView) askBox(screen []string, w, h int) []string {
	if len(m.pending) == 0 {
		return screen
	}
	tw := m.tw()
	rows, _ := m.askRows()
	top, rows := m.askPlace(screen, rows)
	out := slices.Clone(screen)
	cut := tw
	if m.sideOn() {
		cut = m.sideX()
	}
	for i, r := range rows {
		out[top+i] = ansi.Truncate(r, cut, "") + ansi.TruncateLeft(out[top+i], cut, "")
	}
	return m.askPopover(out, top, cut)
}

// askPlace is where the Questions panel's rows go on screen: docked above the input, cut from
// the top when the screen is short, which its first row then says.
func (m chatView) askPlace(screen []string, rows []string) (int, []string) {
	bottom := len(screen) - 2 - len(m.composer(m.tw())) - 1
	top := max(bottom-len(rows), headRows)
	cut := len(rows) - (bottom - top)
	rows = slices.Clone(rows[cut:])
	if cut > 0 && len(rows) > 0 {
		p := strings.Repeat(" ", m.pad())
		more := m.th.Fg(m.th.Warn).Render(m.railMark(true)) + " " + m.th.Fg(m.th.Warn).Render(fmt.Sprintf("↑ %d more lines: make the window taller to read them", cut+1))
		rows[0] = p + fill(on(m.th.Raised), m.tw()-2*m.pad(), more) + p
	}
	return top, rows
}

// askRows draws the Questions panel's rows and, per row, the option it shows (-1 for none).
func (m chatView) askRows() ([]string, []int) {
	t := m.th
	d := m.askCur()
	p := m.pad()
	gut := strings.Repeat(" ", p)
	tw := m.tw()
	bw := tw - 2*p
	bg, sel := on(t.Raised), on(t.Focus)
	rail := t.Fg(t.Warn).Render(m.railMark(true))
	row := func(st lipgloss.Style, s string) string { return gut + fill(st, bw, rail+s) + gut }
	title := t.Fg(t.Warn).Bold(true).Render("Questions")
	if qs := m.pending[0].Questions; len(qs) > 1 {
		title += t.Fg(t.Dim).Render(fmt.Sprintf("   %d of %d", m.card.step+1, len(qs)))
	}
	count := t.Fg(t.Dim).Render(fmt.Sprintf("%s   1 of %d  ", m.askScope(), len(m.pending)))
	rows := []string{row(bg, ""), row(bg, spread(" "+title, count, bw-1))}
	var at []int
	if from := m.askFrom(d); from != "" {
		rows = append(rows, row(bg, " "+t.Fg(t.Muted).Render(kit.Short(from, bw-24))+"  "+t.Fg(t.Dim).Render("ctrl+g opens it")))
	}
	rows = append(rows, row(bg, ""))
	if m.card.whole {
		ls, n := m.wholeLines(d), m.wholeRoom()
		from := min(m.card.at, max(len(ls)-n, 0))
		to := min(from+n, len(ls))
		for _, l := range ls[from:to] {
			rows = append(rows, row(bg, " "+l))
		}
		foot := fmt.Sprintf("%d-%d of %d lines ", from+1, to, len(ls)) + t.G.Dot + " ↑↓ pgup pgdn scroll " + t.G.Dot + " esc back to the question"
		return append(rows, row(bg, ""), row(bg, " "+t.Fg(t.Dim).Render(foot)), row(bg, "")), slices.Repeat([]int{-1}, len(rows)+3)
	}
	for _, l := range strings.Split(ansi.Wrap(d.Question, max(bw-8, 10), ""), "\n") {
		rows = append(rows, row(bg, " "+t.Fg(t.Strong).Bold(true).Render(l)))
	}
	rows = append(rows, row(bg, ""))
	opt := func(i int, label, desc string) {
		st, num, lab := bg, t.Fg(t.Accent).Render(fmt.Sprintf(" %d ", i+1)), t.Fg(t.Text).Render(label)
		if i == m.card.sel {
			st, num, lab = sel, m.chip(fmt.Sprintf(" %d ", i+1), t.Surface, t.Accent, true), t.Fg(t.Strong).Bold(true).Render(label)
		}
		mark := ""
		if d.Multi && i < len(d.Options) {
			mark = "[ ] "
			if m.card.picked[i] {
				mark = t.Fg(t.Accent).Render("[x] ")
			}
		}
		if i < len(d.Previews) && strings.TrimSpace(d.Previews[i]) != "" {
			lab += "  " + t.Fg(t.Dim).Render(previewMark)
		}
		for len(at) < len(rows) {
			at = append(at, -1)
		}
		rows = append(rows, row(st, " "+num+"  "+mark+lab))
		at = append(at, i)
		if desc != "" {
			rows = append(rows, row(st, "      "+t.Fg(t.Muted).Render(kit.Short(desc, bw-10))))
			at = append(at, i)
		}
	}
	for i, o := range d.Options {
		label, desc, _ := strings.Cut(o, " — ")
		opt(i, label, desc)
	}
	other := "Type your own answer"
	if d.Detail != "" {
		other = "Type a change to it"
	}
	if m.card.other != "" {
		other = m.card.other + "▏"
	}
	if !onlyOptions(d) {
		opt(len(d.Options), other, "")
	}
	nums := ""
	if n := min(len(d.Options), 9); n > 0 {
		nums = fmt.Sprintf("1-%d answer ", n) + t.G.Dot + " "
		if d.Multi {
			nums = fmt.Sprintf("1-%d pick ", n) + t.G.Dot + " "
		}
	}
	hint := t.Fg(t.Dim).Render(nums + "↑↓ select " + t.G.Dot + " enter submit " + t.G.Dot + " esc dismiss")
	if d.Multi {
		hint = t.Fg(t.Dim).Render(nums + "↑↓ select " + t.G.Dot + " space pick " + t.G.Dot + " enter submit " + t.G.Dot + " esc dismiss")
	}
	if d.Detail != "" {
		hint += t.Fg(t.Dim).Render(" " + t.G.Dot + " ctrl+o whole plan")
	}
	if len(m.pending[0].Questions) > 1 {
		hint = strings.Replace(hint, "esc dismiss", "esc skip", 1)
	}
	rows = append(rows, row(bg, ""), row(bg, " "+hint), row(bg, ""))
	for len(at) < len(rows) {
		at = append(at, -1)
	}
	return rows, at
}
