//go:build harness

package chat

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/internal/api"
	"github.com/Zovaris/smithy/internal/tui/kit"
	"github.com/charmbracelet/x/ansi"
)

type btwAPI interface {
	Btw(ctx context.Context, id, question string) (api.BtwAnswer, error)
}

// btwState is one /btw in the side pane: the question, then its answer once it comes.
type btwState struct {
	n       int
	session string
	q       string
	a       *api.BtwAnswer
	err     string
}

type btwMsg struct {
	n   int
	a   api.BtwAnswer
	err error
}

const (
	btwWait = 3*time.Minute + 10*time.Second
	btwKeep = 8
)

// btwCommand is /btw <question>: a cheap model answers it from a snapshot of the open session
// while any turn goes on; the answer shows in a side pane that never takes the keys, and reaches
// the session only on "add".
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
	m.btwSeq++
	n := m.btwSeq
	m.btws = append(m.btws, &btwState{n: n, session: s.id, q: arg})
	if len(m.btws) > btwKeep {
		m.btws = m.btws[len(m.btws)-btwKeep:]
	}
	m.sizeInputs()
	id := s.id
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), btwWait)
		defer cancel()
		r, err := a.Btw(ctx, id, arg)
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
	m.btws, m.btwFocus = nil, false
	m.input.Focus()
	m.sizeInputs()
}

// btwShortcut is alt+2 from the composer: it focuses the side questions when they show and no
// split pane claims the key.
func (m *chatView) btwShortcut(k string) bool {
	if len(m.btws) == 0 || m.splitOn() || k != "alt+2" {
		return false
	}
	m.btwFocus = true
	m.input.Blur()
	return true
}

// btwKey handles keys while the side questions have focus: a adds the newest answer, esc or
// ctrl+x closes them, any other key gives focus back to the composer.
func (m chatView) btwKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "ctrl+x", "q":
		m.btwClose()
		return m, nil
	case "a":
		var b *btwState
		for i := len(m.btws) - 1; i >= 0 && b == nil; i-- {
			if m.btws[i].a != nil {
				b = m.btws[i]
			}
		}
		if b == nil {
			return m, nil
		}
		m.btwClose()
		if b.session != m.current {
			m.system("the side question was about another session; open it to add the answer")
			return m, nil
		}
		return m.send("Side question: " + b.q + "\n\nAnswer (" + btwModel(b.a.Model) + "): " + b.a.Answer)
	case "ctrl+c":
		return m.quit()
	}
	m.btwFocus = false
	m.input.Focus()
	return m, nil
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
func (m chatView) btwItem(b *btwState, w, most int) []string {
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
	for _, l := range wrap(kit.Clean(b.q)) {
		out = append(out, t.Fg(t.Strong).Render(l))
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
		out = append(out, t.Fg(t.Dim).Render(ansi.Truncate(info+" · not in the session's context", w, "…")))
	}
	return out
}

func (m chatView) btwHints() string {
	if m.btwFocus {
		return keyHints(m.th, "a", "add to session", "esc", "close", "alt+1", "back")
	}
	return keyHints(m.th, "alt+2", "focus")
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
	head := padTo(t.Fg(t.Accent).Render(mark)+" "+t.Fg(t.Muted).Render("alt+2")+"  "+st.Render("By the way"), pw)
	var rows []string
	for i, b := range m.btws {
		if i > 0 {
			rows = append(rows, "")
		}
		for _, l := range m.btwItem(b, pw-3, 0) {
			rows = append(rows, "  "+l)
		}
	}
	rows = append(rows, "", "  "+m.btwHints())
	if len(rows) > len(f) {
		rows = rows[len(rows)-len(f):]
	}
	for len(rows) < len(f) {
		rows = append([]string{""}, rows...)
	}
	div := t.Fg(t.Dim).Render(m.railMark(false))
	out := []string{m.paneTitle(m.current, "alt+1", !m.btwFocus, cw) + div + head}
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
	for _, l := range m.btwItem(m.btws[len(m.btws)-1], w-2*m.pad()-2, 4) {
		out = append(out, p+"  "+l)
	}
	return append(out, "")
}
