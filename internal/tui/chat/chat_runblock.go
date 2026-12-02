//go:build harness

package chat

import (
	"context"
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/internal/api"
)

// suggestionAPI runs a command the agent proposed in a ```bash run block, once the user picks it.
type suggestionAPI interface {
	RunSuggestion(ctx context.Context, session, command string) (api.TaskRunView, error)
}

type suggestionDoneMsg struct{ err error }

var runFence = regexp.MustCompile("^```\\s*(?:ba|z)?sh run\\s*$")

// runBlocks are the commands in text's ```bash run fences, in order.
func runBlocks(text string) []string {
	var out []string
	ls := strings.Split(text, "\n")
	for i := 0; i < len(ls); i++ {
		if !runFence.MatchString(strings.TrimSpace(ls[i])) {
			continue
		}
		var body []string
		for i++; i < len(ls) && !strings.HasPrefix(strings.TrimSpace(ls[i]), "```"); i++ {
			body = append(body, ls[i])
		}
		if cmd := strings.TrimSpace(strings.Join(body, "\n")); cmd != "" {
			out = append(out, cmd)
		}
	}
	return out
}

// pendingRun is the next suggestion of message c nobody ran or dismissed.
func pendingRun(c *chatMsg) (string, bool) {
	if c == nil || c.who != "agent" {
		return "", false
	}
	bs := runBlocks(c.text)
	if c.ran >= len(bs) {
		return "", false
	}
	return bs[c.ran], true
}

// lastRun is the newest message with a pending suggestion (up focuses it), -1 for none.
func (m chatView) lastRun() int {
	for i := len(m.msgs) - 1; i >= 0; i-- {
		if _, ok := pendingRun(m.msgs[i]); ok {
			return i
		}
	}
	return -1
}

// runHint is the dim row under a message with a pending suggestion.
func (m chatView) runHint(i, w int) (string, bool) {
	if _, ok := pendingRun(m.msgs[i]); !ok {
		return "", false
	}
	t := m.th
	h := "↑ or click, then enter to run the suggested command"
	if i == m.focus {
		h = "enter run " + t.G.Dot + " e edit " + t.G.Dot + " x dismiss"
	}
	return m.lane(w, "", m.railMark(false), t.Border, t.Fg(t.Dim).Render(h), nil), true
}

// runKey handles a key on a focused suggestion; false leaves the key to the chat.
func (m chatView) runKey(k string) (chatView, tea.Cmd, bool) {
	if k == "up" && m.input.Value() == "" && m.focus < 0 && len(m.queues[m.current]) == 0 {
		if i := m.lastRun(); i >= 0 {
			m.setFocus(i)
			return m, nil, true
		}
		return m, nil, false
	}
	if m.input.Focused() || m.focus < 0 || m.focus >= len(m.msgs) {
		return m, nil, false
	}
	c := m.msgs[m.focus]
	cmd, ok := pendingRun(c)
	if !ok {
		return m, nil, false
	}
	switch k {
	case "enter":
		c.ran++
		c.lines = nil
		m.setFocus(-1)
		return m, m.runSuggestion(cmd), true
	case "e":
		c.ran++
		c.lines = nil
		m.setFocus(-1)
		m.input.SetValue(cmd)
		m.input.CursorEnd()
		m.runEdit = true
		return m, nil, true
	case "x":
		c.ran++
		c.lines = nil
		m.setFocus(-1)
		return m, nil, true
	}
	return m, nil, false
}

// runSuggestion asks the daemon to run cmd in the open session; the run comes back as a
// session_shell event and its result goes to the agent.
func (m *chatView) runSuggestion(cmd string) tea.Cmd {
	sa, ok := m.sess.(suggestionAPI)
	if !ok || m.current == "" {
		m.system("running a suggestion needs smithy daemon")
		return nil
	}
	id := m.current
	m.status("running the suggested command; its result goes back to the agent")
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		_, err := sa.RunSuggestion(ctx, id, cmd)
		return suggestionDoneMsg{err: err}
	}
}
