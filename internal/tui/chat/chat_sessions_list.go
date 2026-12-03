//go:build harness

package chat

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// sessStates are the states f steps the sessions panel through; "" lists every state.
var sessStates = []string{"", "running", "waiting", "done", "failed"}

// sessMatch reports whether s passes the sessions panel's state, agent and search filters.
func (m *chatView) sessMatch(s *chatSession) bool {
	if (m.sessStatus != "" && s.state != m.sessStatus) || (m.sessAgent != "" && s.agent != m.sessAgent) {
		return false
	}
	if m.sessQuery == "" {
		return true
	}
	q := strings.ToLower(m.sessQuery)
	for _, f := range []string{s.title, s.id, s.agent, s.model, s.dir} {
		if strings.Contains(strings.ToLower(f), q) {
			return true
		}
	}
	return false
}

// sessFilterLabel is the active filters as "running · claude · “fix”"; "" when none is on.
func (m chatView) sessFilterLabel() string {
	var parts []string
	for _, p := range []string{m.sessStatus, m.sessAgent} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if m.sessQuery != "" {
		parts = append(parts, "“"+m.sessQuery+"”")
	}
	return strings.Join(parts, " "+m.th.G.Dot+" ")
}

// sessAgents is every agent a session ran on, sorted, for g to step through.
func (m chatView) sessAgents() []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range m.sessions {
		if s.agent != "" && !seen[s.agent] {
			seen[s.agent] = true
			out = append(out, s.agent)
		}
	}
	slices.Sort(out)
	return out
}

// sessPage is how many sessions one pgup or pgdown moves.
func (m chatView) sessPage() int {
	_, bh := m.boxSize(m.width, m.height)
	return max(bh-8, 1)
}

// sessionsKey is the sessions panel's search, filter and paging keys; ok false hands the key to
// agentsKey.
func (m chatView) sessionsKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd, bool) {
	k := msg.String()
	if m.sessSearch {
		switch k {
		case "enter", "down", "up":
			m.sessSearch = false
			if k != "enter" {
				n, cmd := m.agentsKey(k)
				return n, cmd, true
			}
		case "esc":
			m.sessSearch, m.sessQuery = false, ""
		case "backspace":
			if r := []rune(m.sessQuery); len(r) > 0 {
				m.sessQuery = string(r[:len(r)-1])
			}
		default:
			if msg.Text == "" {
				return m, nil, true
			}
			m.sessQuery += msg.Text
		}
		m.agentSel = 0
		return m, nil, true
	}
	n := len(m.listed())
	switch k {
	case "/":
		m.sessSearch = true
	case "esc":
		if m.sessQuery == "" && m.sessStatus == "" && m.sessAgent == "" {
			return m, nil, false
		}
		m.sessQuery, m.sessStatus, m.sessAgent, m.agentSel = "", "", "", 0
	case "f":
		m.sessStatus, m.agentSel = cycle(sessStates, m.sessStatus), 0
	case "g":
		m.sessAgent, m.agentSel = cycle(append([]string{""}, m.sessAgents()...), m.sessAgent), 0
	case "pgdown":
		m.agentSel = min(m.agentSel+m.sessPage(), max(n-1, 0))
	case "pgup":
		m.agentSel = max(m.agentSel-m.sessPage(), 0)
	case "home":
		m.agentSel = 0
	case "end":
		m.agentSel = max(n-1, 0)
	default:
		return m, nil, false
	}
	return m, nil, true
}

// cycle is the value after cur in vs, back to the first after the last.
func cycle(vs []string, cur string) string {
	i := slices.Index(vs, cur)
	return vs[(i+1)%len(vs)]
}
