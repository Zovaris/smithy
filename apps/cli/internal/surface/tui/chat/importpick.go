package chat

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

var _ importAPI = (*api.Client)(nil)

// importAPI is the daemon's migrate endpoints: the sessions other harnesses left on its machine,
// and one of them started as a smithy session.
type importAPI interface {
	ImportableSessions(ctx context.Context, limit int) ([]api.ImportableSession, error)
	ImportSession(ctx context.Context, harness, ref, dir, to string) (api.ImportedSession, error)
}

// importPanel is /import [agent]: the picker over those sessions, grouped by harness; to is the
// agent the imported one starts on ("": the usual one), tab cycles it.
type importPanel struct {
	sel     int
	list    []api.ImportableSession
	to      string
	loading bool
	busy    bool
	err     string
}

type importListMsg struct {
	l   []api.ImportableSession
	err error
}

type importedMsg struct {
	s   api.ImportedSession
	err error
}

// importHarnesses is the order and the names the groups show; the web's features/import uses the same.
var importHarnesses = [][2]string{{"claude", "Claude Code"}, {"codex", "Codex"}, {"opencode", "OpenCode"}}

// importOrder lists the sessions group by group in importHarnesses order, newest first in each.
func importOrder(l []api.ImportableSession) []api.ImportableSession {
	out := slices.Clone(l)
	rank := func(h string) int {
		for i, x := range importHarnesses {
			if x[0] == h {
				return i
			}
		}
		return len(importHarnesses)
	}
	slices.SortStableFunc(out, func(a, b api.ImportableSession) int {
		if d := rank(a.Harness) - rank(b.Harness); d != 0 {
			return d
		}
		return b.Updated.Compare(a.Updated)
	})
	return out
}

func (m chatView) importCommand(arg string) (chatView, tea.Cmd) {
	ia, ok := m.sess.(importAPI)
	if !ok {
		m.system("/import needs the daemon")
		return m, nil
	}
	m.imp = importPanel{to: strings.TrimSpace(arg), loading: true}
	m.overlay = overlayImport
	list := func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		l, err := ia.ImportableSessions(ctx, 30)
		return importListMsg{l: l, err: err}
	}
	if m.setupSt == nil {
		return m, tea.Batch(list, m.loadSetup(false))
	}
	return m, list
}

func (m chatView) importLoaded(msg importListMsg) chatView {
	m.imp.loading = false
	if msg.err != nil {
		m.imp.err = msg.err.Error()
		return m
	}
	m.imp.list = importOrder(msg.l)
	m.imp.sel = 0
	return m
}

// importTargets are the agents a session can be imported onto: "" (the usual one), then each ready one.
func (m chatView) importTargets() []string {
	out := []string{""}
	if m.setupSt != nil {
		for _, a := range m.setupSt.Agents {
			if a.Ready {
				out = append(out, a.Name)
			}
		}
	}
	return out
}

func (m chatView) importKey(msg tea.KeyPressMsg) (chatView, tea.Cmd) {
	n := len(m.imp.list)
	switch msg.String() {
	case "esc", "q":
		m.overlay = overlayNone
	case "up":
		m.imp.sel = wrapStep(m.imp.sel, -1, max(n, 1))
	case "down":
		m.imp.sel = wrapStep(m.imp.sel, 1, max(n, 1))
	case "tab":
		ts := m.importTargets()
		m.imp.to = ts[(max(slices.Index(ts, m.imp.to), 0)+1)%len(ts)]
	case "enter":
		ia, _ := m.sess.(importAPI)
		if n == 0 || m.imp.busy || ia == nil {
			return m, nil
		}
		s, to := m.imp.list[m.imp.sel], m.imp.to
		m.imp.busy = true
		return m, func() tea.Msg {
			ctx, cancel := daemonCtx()
			defer cancel()
			r, err := ia.ImportSession(ctx, s.Harness, s.ID, "", to)
			return importedMsg{s: r, err: err}
		}
	}
	return m, nil
}

func (m chatView) importDone(msg importedMsg) chatView {
	m.imp.busy = false
	if msg.err != nil {
		m.imp.err = "could not import: " + msg.err.Error()
		return m
	}
	m.overlay = overlayNone
	m.open(msg.s.Session)
	m.status("imported from " + msg.s.Harness + "; resume it there with: " + msg.s.Resume)
	return m
}

func (m chatView) importBox(screen []string, w, h int) []string {
	bw, bh := m.boxSize(w, h)
	t := m.th
	var items []boxItem
	switch {
	case m.imp.err != "":
		items = append(items, boxItem{label: m.imp.err, static: true})
	case m.imp.loading:
		items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: "reading the sessions…", static: true})
	case len(m.imp.list) == 0:
		items = append(items, boxItem{label: "No sessions from Claude Code, Codex or OpenCode on this machine.", static: true})
	}
	last := ""
	for _, s := range m.imp.list {
		if s.Harness != last {
			last = s.Harness
			name := s.Harness
			for _, x := range importHarnesses {
				if x[0] == s.Harness {
					name = x[1]
				}
			}
			items = append(items, boxItem{group: name})
		}
		hint := kit.Short(kit.Clean(s.Dir), 40) + " " + t.G.Dot + " " + ago(m.since(s.Updated))
		items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: kit.Short(kit.Clean(s.Title), 60), hint: hint})
	}
	to := "the usual agent"
	if m.imp.to != "" {
		to = m.imp.to
	}
	title := "Import a session · to " + to
	foot := "  " + keyHints(t, "↑↓", "select", "tab", "target agent", "enter", "import", "esc", "close")
	return m.overBox(screen, m.floatBox(bw, bh, title, "", items, m.imp.sel, foot), w)
}
