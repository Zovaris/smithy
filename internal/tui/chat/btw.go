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

// btwState is the open /btw panel: the question, then its answer once it comes.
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

const btwWait = 3*time.Minute + 10*time.Second

// btwCommand is /btw <question>: a cheap model answers it from a snapshot of the open session
// while any turn goes on; the answer shows in a panel and reaches the session only on "add".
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
	n := 1
	if m.btw != nil {
		n = m.btw.n + 1
	}
	m.btw, m.overlay = &btwState{n: n, session: s.id, q: arg}, overlayBtw
	id := s.id
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), btwWait)
		defer cancel()
		r, err := a.Btw(ctx, id, arg)
		return btwMsg{n: n, a: r, err: err}
	}
}

func (m *chatView) btwDone(msg btwMsg) {
	if m.btw == nil || m.btw.n != msg.n {
		return
	}
	switch {
	case msg.err != nil:
		m.btw.err = msg.err.Error()
	case msg.a.Error != "":
		m.btw.err = msg.a.Error
	default:
		m.btw.a = &msg.a
	}
}

func (m chatView) btwKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q", "enter":
		m.overlay, m.btw = overlayNone, nil
	case "a":
		b := m.btw
		if b == nil || b.a == nil {
			return m, nil
		}
		m.overlay, m.btw = overlayNone, nil
		if b.session != m.current {
			m.system("the side question was about another session; open it to add the answer")
			return m, nil
		}
		return m.send("Side question: " + b.q + "\n\nAnswer (" + btwModel(b.a.Model) + "): " + b.a.Answer)
	}
	return m, nil
}

func btwModel(model string) string {
	if model == "" {
		return "a quick side model"
	}
	return model
}

// btwBox is the /btw panel over the chat: the question, the answer wrapped, its model and cost.
func (m chatView) btwBox(screen []string, w, h int) []string {
	t := m.th
	b := m.btw
	bw := max(min(76, w-8), min(w, 40))
	row := func(s string) string { return fill(on(t.Raised), bw, s) }
	wrap := func(s string) []string {
		var out []string
		for _, l := range strings.Split(ansi.Wordwrap(s, max(bw-4, 1), ""), "\n") {
			out = append(out, ansi.Truncate(l, max(bw-4, 1), "…"))
		}
		return out
	}
	out := []string{fill(on(t.Accent), bw, spread(t.Fg(t.Surface).Bold(true).Render(" By the way"), t.Fg(t.Surface).Render("esc  "), bw)), row("")}
	if b == nil {
		return m.overBox(screen, out, w)
	}
	for _, l := range wrap(kit.Clean(b.q)) {
		out = append(out, row("  "+t.Fg(t.Strong).Render(l)))
	}
	out = append(out, row(""))
	body := max(h-12, 3)
	var foot string
	switch {
	case b.err != "":
		out = append(out, row("  "+t.Fg(t.Err).Render(t.G.Fail+" "+ansi.Truncate(kit.Clean(b.err), max(bw-6, 1), "…"))))
		foot = keyHints(t, "esc", "close")
	case b.a == nil:
		out = append(out, row("  "+t.Fg(t.Muted).Render("thinking… the turn goes on meanwhile")))
		foot = keyHints(t, "esc", "close")
	default:
		lines := wrap(kit.Clean(b.a.Answer))
		if len(lines) > body {
			lines = append(lines[:body-1], "…")
		}
		for _, l := range lines {
			out = append(out, row("  "+t.Fg(t.Text).Render(l)))
		}
		info := btwModel(b.a.Model)
		if c := b.a.CostUSD; c != nil {
			info += fmt.Sprintf(" · $%.4f", *c)
		}
		out = append(out, row(""), row("  "+t.Fg(t.Dim).Render(info+" · not in the session's context")))
		foot = keyHints(t, "a", "add to session", "esc", "dismiss")
	}
	out = append(out, row(""), fill(on(t.Overlay), bw, "  "+foot))
	return m.overBox(screen, out, w)
}
