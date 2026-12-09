package chat

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/charmbracelet/x/ansi"
)

type btwAPI interface {
	Btw(ctx context.Context, id, question string, thread []api.BtwTurn) (api.BtwAnswer, error)
}

// btwState is one /btw in the side pane: the question, then its answer once it comes.
type btwState struct {
	n       int
	session string
	q       string
	a       *api.BtwAnswer
	err     string
	added   bool
}

type btwMsg struct {
	n   int
	a   api.BtwAnswer
	err error
}

const (
	btwWait = 3*time.Minute + 10*time.Second
	btwKeep = 24
)

// btwCommand is /btw <question>: btw.model answers it from a snapshot of the open session while
// any turn goes on; the answer opens a side thread that never takes the keys unless focused, and
// reaches the session only on "add".
func (m chatView) btwCommand(arg string) (tea.Model, tea.Cmd) {
	if arg == "" {
		m.system("usage: /btw <question>: a quick side question about this session; the turn goes on")
		return m, nil
	}
	s := m.openSession()
	if s == nil {
		m.system("open a session first: /btw asks about the open session")
		return m, nil
	}
	a, ok := m.sess.(btwAPI)
	if !ok {
		m.system("this daemon does not take side questions")
		return m, nil
	}
	if len(m.btws) > 0 && m.btws[0].session != s.id {
		m.btws = nil
	}
	return m.btwAsk(a, s.id, arg)
}

// btwAsk adds q to the side thread and asks it with the thread's earlier answered pairs.
func (m chatView) btwAsk(a btwAPI, id, q string) (tea.Model, tea.Cmd) {
	if len(m.btws) == 0 {
		m.btwIn = textinput.New()
		m.btwIn.Prompt = "› "
		m.btwIn.Placeholder = "ask a follow-up"
		m.btwIn.CharLimit = 2 << 10
	}
	var thread []api.BtwTurn
	for _, b := range m.btws {
		if b.a != nil {
			thread = append(thread, api.BtwTurn{Question: b.q, Answer: b.a.Answer})
		}
	}
	m.btwSeq++
	n := m.btwSeq
	m.btws = append(m.btws, &btwState{n: n, session: id, q: q})
	if len(m.btws) > btwKeep {
		m.btws = m.btws[len(m.btws)-btwKeep:]
	}
	m.btwSel = 0
	m.sizeInputs()
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), btwWait)
		defer cancel()
		r, err := a.Btw(ctx, id, q, thread)
		return btwMsg{n: n, a: r, err: err}
	}
}

func (m *chatView) btwDone(msg btwMsg) {
	for _, b := range m.btws {
		if b.n != msg.n {
			continue
		}
		switch {
		case msg.err != nil:
			b.err = msg.err.Error()
		case msg.a.Error != "":
			b.err = msg.a.Error
		default:
			b.a = &msg.a
		}
	}
}

func (m *chatView) btwClose() {
	m.btws = nil
	m.btwBack()
	m.sizeInputs()
}

// btwBack gives the keys back to the main composer, leaving the thread open.
func (m *chatView) btwBack() {
	m.btwFocus, m.btwSel = false, 0
	m.btwIn.Blur()
	m.input.Focus()
}

// btwShortcut is alt+2 (or ctrl+\) from the composer: it focuses the side questions when they show and no
// split pane claims the key.
func (m *chatView) btwShortcut(k string) bool {
	if len(m.btws) == 0 || m.splitOn() || paneN(k) != 2 {
		return false
	}
	m.btwFocus = true
	m.input.Blur()
	m.btwIn.Focus()
	return true
}

// btwKey handles keys while the side thread has focus: typing goes to its input and enter asks
// the follow-up; up and down pick a pair, which a adds to the session; esc (or alt+1) gives the
// keys back to the composer and ctrl+x closes the thread.
func (m chatView) btwKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m.quit()
	case "ctrl+x":
		m.btwClose()
		return m, nil
	case "esc":
		if m.btwSel > 0 {
			m.btwSel = 0
			return m, nil
		}
		m.btwBack()
		return m, nil
	case "alt+1", "ctrl+]":
		m.btwBack()
		return m, nil
	case "up":
		if m.btwSel == 0 {
			m.btwSel = len(m.btws)
		} else {
			m.btwSel = max(m.btwSel-1, 1)
		}
		return m, nil
	case "down":
		if m.btwSel > 0 {
			m.btwSel = (m.btwSel + 1) % (len(m.btws) + 1)
		}
		return m, nil
	case "a":
		if m.btwSel > 0 {
			return m.btwAdd(m.btws[m.btwSel-1])
		}
	case "enter":
		q := strings.TrimSpace(m.btwIn.Value())
		a, ok := m.sess.(btwAPI)
		if m.btwSel > 0 || q == "" || !ok || len(m.btws) == 0 {
			return m, nil
		}
		m.btwIn.SetValue("")
		return m.btwAsk(a, m.btws[0].session, q)
	}
	m.btwSel = 0
	var cmd tea.Cmd
	m.btwIn, cmd = m.btwIn.Update(msg)
	return m, cmd
}

// btwAdd sends one question and its answer to the session as a real message; the thread stays.
func (m chatView) btwAdd(b *btwState) (tea.Model, tea.Cmd) {
	if b.a == nil {
		return m, nil
	}
	if b.session != m.current {
		m.system("the side question was about another session; open it to add the answer")
		return m, nil
	}
	b.added = true
	m.btwSel = 0
	return m.send("Side question: " + b.q + "\n\nAnswer (" + btwModel(b.a.Model) + "): " + b.a.Answer)
}

func btwModel(model string) string {
	if model == "" {
		return "a quick side model"
	}
	return model
}

// btwOn reports whether the side questions show as a pane beside the chat: wide enough and no
// split pane in the way. Otherwise they show as a block above the composer.
func (m chatView) btwOn() bool {
	return len(m.btws) > 0 && m.width >= splitMin && !m.splitOn()
}

func (m chatView) btwW() int { return max(m.width/3, 40) }

// btwItem is one side question's rows at width w: the question, the answer or its state, and
// the model, cost and reminder that it stays out of the session. most > 0 caps the answer.
func (m chatView) btwItem(b *btwState, w, most int, picked bool) []string {
	t := m.th
	w = max(w, 1)
	wrap := func(s string) []string {
		var out []string
		for _, l := range strings.Split(ansi.Wordwrap(s, w, ""), "\n") {
			out = append(out, ansi.Truncate(l, w, "…"))
		}
		return out
	}
	var out []string
	qs := t.Fg(t.Strong)
	if picked {
		qs = t.Fg(t.Accent)
	}
	for _, l := range wrap(kit.Clean(b.q)) {
		out = append(out, qs.Render(l))
	}
	switch {
	case b.err != "":
		out = append(out, t.Fg(t.Err).Render(ansi.Truncate(t.G.Fail+" "+kit.Clean(b.err), w, "…")))
	case b.a == nil:
		frame := m.frame
		if m.still {
			frame = 0
		}
		out = append(out, t.Fg(t.Muted).Render(ansi.Truncate(t.Spinner(frame)+" thinking… the turn goes on meanwhile", w, "…")))
	default:
		lines := wrap(kit.Clean(b.a.Answer))
		if most > 0 && len(lines) > most {
			lines = append(lines[:most-1], "…")
		}
		for _, l := range lines {
			out = append(out, t.Fg(t.Text).Render(l))
		}
		info := btwModel(b.a.Model)
		if c := b.a.CostUSD; c != nil {
			info += fmt.Sprintf(" · $%.4f", *c)
		}
		note := " · not in the session's context"
		if b.added {
			note = " · added to the session"
		}
		out = append(out, t.Fg(t.Dim).Render(ansi.Truncate(info+note, w, "…")))
	}
	return out
}

func (m chatView) btwHints() string {
	switch {
	case m.btwFocus && m.btwSel > 0:
		return keyHints(m.th, "a", "add to session", "↑↓", "pick", "esc", "back to typing")
	case m.btwFocus:
		return keyHints(m.th, "enter", "ask", "↑", "pick", "esc", "back", "ctrl+x", "close")
	}
	return keyHints(m.th, paneKey(2), "follow up")
}

// btwInput is the thread's input row at width w.
func (m chatView) btwInput(w int) string {
	in := m.btwIn
	in.SetWidth(max(w-3, 1))
	return ansi.Truncate(in.View(), w, "")
}

// btwBody lays the chat and the side pane next to each other. The pane is bottom-aligned, so
// the newest question sits last, level with the composer.
func (m chatView) btwBody() []string {
	t := m.th
	f := m.body()
	pw, cw := m.btwW(), m.tw()
	st, mark := t.Fg(t.Dim), " "
	if m.btwFocus {
		st, mark = t.Fg(t.Text), m.railMark(true)
	}
	head := padTo(t.Fg(t.Accent).Render(mark)+" "+t.Fg(t.Muted).Render(paneKey(2))+"  "+st.Render("By the way"), pw)
	var rows []string
	for i, b := range m.btws {
		if i > 0 {
			rows = append(rows, "")
		}
		mark := "  "
		if m.btwFocus && m.btwSel == i+1 {
			mark = t.Fg(t.Accent).Render("▌") + " "
		}
		for _, l := range m.btwItem(b, pw-3, 0, m.btwFocus && m.btwSel == i+1) {
			rows = append(rows, mark+l)
		}
	}
	rows = append(rows, "", "  "+m.btwInput(pw-3), "  "+m.btwHints())
	if len(rows) > len(f) {
		rows = rows[len(rows)-len(f):]
	}
	for len(rows) < len(f) {
		rows = append([]string{""}, rows...)
	}
	div := t.Fg(t.Dim).Render(m.railMark(false))
	out := []string{m.paneTitle(m.current, paneKey(1), !m.btwFocus, cw) + div + head}
	for i := range f {
		out = append(out, padTo(f[i], cw)+div+padTo(rows[i], pw))
	}
	return out
}

// btwBlock is the narrow fallback: the newest side question in a few rows above the composer,
// which keeps the keys.
func (m chatView) btwBlock(w int) []string {
	if len(m.btws) == 0 || m.btwOn() {
		return nil
	}
	t := m.th
	p := strings.Repeat(" ", m.pad())
	title := "By the way"
	if n := len(m.btws); n > 1 {
		title += fmt.Sprintf(" (%d)", n)
	}
	out := []string{p + t.Fg(t.Accent).Render(m.railMark(m.btwFocus)) + " " + t.Fg(t.Strong).Render(title) + "  " + m.btwHints()}
	b, picked := m.btws[len(m.btws)-1], false
	if m.btwFocus && m.btwSel > 0 {
		b, picked = m.btws[m.btwSel-1], true
	}
	for _, l := range m.btwItem(b, w-2*m.pad()-2, 4, picked) {
		out = append(out, p+"  "+l)
	}
	if m.btwFocus {
		out = append(out, p+"  "+m.btwInput(w-2*m.pad()-2))
	}
	return append(out, "")
}
