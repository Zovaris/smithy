package chat

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// automationsCmd is what /automations opens: the Automations box on its Workflows tab (tab: Cron).
const automationsCmd = "workflows"

type navItem struct{ label, cmd, hint string }

// navGroups is the navigation the web shares (docs/GLOSSARY.md): the same labels, order and
// groups. The palette lists them as GO TO; each runs its / command.
var navGroups = []struct {
	label string
	items []navItem
}{
	{"Work", []navItem{{"Sessions", "sessions", "every session, running first"}, {"Decisions", "decisions", "what waits on you"}, {"Board", "board", "the task files by status"}, {"Plans", "plans", "each plan's spec and tasks"}}},
	{"Watch", []navItem{{"Stats", "stats", "the forge at a glance"}, {"Usage", "usage", "tokens and cost"}, {"Bench", "bench", "opens in the web UI"}}},
	{"Automate", []navItem{{"Bots", "bots", "what each one is doing"}, {"Automations", "automations", "workflows and cron"}, {"Memory", "memory", "what is remembered"}}},
	{"Configure", []navItem{{"Settings", "settings", "every setting"}}},
}

func (m chatView) navItems() []palItem {
	var out []palItem
	for _, g := range navGroups {
		for _, i := range g.items {
			cmd := "/" + i.cmd
			out = append(out, palItem{group: "GO TO", glyph: "→", color: m.th.Muted, label: i.label, hint: strings.ToLower(g.label) + " " + m.th.G.Dot + " " + i.hint, key: cmd,
				run: func(m *chatView) tea.Cmd { n, c := m.command(cmd); *m = n.(chatView); return c }})
		}
	}
	return out
}

// openWebAt opens one page of the web UI, for the views only the web has.
func (m chatView) openWebAt(page string) (chatView, tea.Cmd) {
	u := m.webURL
	if u != "" && !strings.Contains(u, "#") {
		u += "#/" + page
	}
	return m.openURL(u)
}
