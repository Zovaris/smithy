package chat

import (
	"context"
	"fmt"
	"image/color"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

var _ inboxAPI = (*api.Client)(nil)

// inboxAPI is the daemon's notices: what it told you, kept so it can be read later.
type inboxAPI interface {
	Notices(ctx context.Context) (api.NoticeList, error)
	ReadNotices(ctx context.Context, ids []int64) (int, error)
}

// inboxPanel is /inbox and the header's unread chip; the daemon keeps the read marks, so the web
// on this machine shows the same count.
type inboxPanel struct {
	sel    int
	list   []api.Notice
	unread int
	err    string
}

type inboxMsg struct {
	l   api.NoticeList
	err error
}

func (m chatView) loadInbox() tea.Cmd {
	ia, _ := m.sess.(inboxAPI)
	if ia == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		l, err := ia.Notices(ctx)
		return inboxMsg{l: l, err: err}
	}
}

func (m chatView) inboxLoaded(msg inboxMsg) chatView {
	m.inbox.err = ""
	if msg.err != nil {
		m.inbox.err = msg.err.Error()
		return m
	}
	m.inbox.list, m.inbox.unread = msg.l.Notices, msg.l.Unread
	m.inbox.sel = min(m.inbox.sel, max(len(m.inbox.list)-1, 0))
	return m
}

func (m chatView) openInbox() (chatView, tea.Cmd) {
	if _, ok := m.sess.(inboxAPI); !ok {
		m.system("the inbox needs the daemon")
		return m, nil
	}
	m.inbox.sel = 0
	m.overlay = overlayInbox
	return m, m.loadInbox()
}

// readNotices marks ids read (none: all) and reloads the inbox.
func (m chatView) readNotices(ids []int64) tea.Cmd {
	ia, _ := m.sess.(inboxAPI)
	if ia == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		if _, err := ia.ReadNotices(ctx, ids); err != nil {
			return inboxMsg{err: err}
		}
		l, err := ia.Notices(ctx)
		return inboxMsg{l: l, err: err}
	}
}

func (m chatView) inboxKey(msg tea.KeyPressMsg) (chatView, tea.Cmd) {
	n := len(m.inbox.list)
	switch msg.String() {
	case "esc", "q":
		m.overlay = overlayNone
	case "up":
		m.inbox.sel = wrapStep(m.inbox.sel, -1, max(n, 1))
	case "down":
		m.inbox.sel = wrapStep(m.inbox.sel, 1, max(n, 1))
	case "a":
		return m, m.readNotices(nil)
	case "enter":
		if n == 0 {
			return m, nil
		}
		nt := m.inbox.list[m.inbox.sel]
		m.overlay = overlayNone
		m.openNotice(nt)
		return m, m.readNotices([]int64{nt.ID})
	}
	return m, nil
}

// openNotice goes where a notice points: its decision while it waits, else its session.
func (m *chatView) openNotice(n api.Notice) {
	if i := slices.IndexFunc(m.pending, func(d api.Decision) bool { return d.ID == n.Decision }); n.Decision != "" && i >= 0 {
		m.sortPending()
		i = slices.IndexFunc(m.pending, func(d api.Decision) bool { return d.ID == n.Decision })
		m.pending[0], m.pending[i] = m.pending[i], m.pending[0]
		m.card = askCard{id: n.Decision, picked: map[int]bool{}}
		m.overlay = overlayAsk
		return
	}
	switch {
	case n.Session != "" && m.sessionByID(n.Session) != nil:
		m.open(n.Session)
	case n.Answered != "":
		m.status(kit.Clean(n.Title) + ": answered " + kit.Clean(n.Answered))
	case n.URL != "":
		m.status(kit.Clean(n.Title) + ": " + n.URL)
	default:
		m.status(kit.Clean(n.Title))
	}
}

// noticeGlyph is a notice's mark and color by kind.
func (m chatView) noticeGlyph(kind string) (string, color.Color) {
	t := m.th
	switch kind {
	case "decision", "pr_ready", "blocked":
		return "?", t.Warn
	case "session_done", "pr_merged", "spec_written":
		return t.G.Pass, t.Ok
	case "session_failed", "ci_red", "orchestrator_failed", "serve_down", "stuck", "spec_failed":
		return t.G.Fail, t.Err
	}
	return t.G.Dot, t.Muted
}

// servers reports whether notices come from more than one server, so each row names its own.
func noticeServers(ns []api.Notice) bool {
	for _, n := range ns {
		if n.Server != "" {
			return true
		}
	}
	return false
}

func (m chatView) inboxBox(screen []string, w, h int) []string {
	bw, bh := m.boxSize(w, h)
	t := m.th
	tagged := noticeServers(m.inbox.list)
	var items []boxItem
	for _, n := range m.inbox.list {
		g, c := m.noticeGlyph(n.Kind)
		var hint []string
		if tagged {
			srv := n.Server
			if srv == "" {
				srv = "this machine"
			}
			hint = append(hint, srv)
		}
		if n.Answered != "" {
			hint = append(hint, "answered")
		}
		hint = append(hint, ago(m.since(n.Time)))
		label := kit.Clean(n.Title)
		if first, _, _ := strings.Cut(n.Text, "\n"); first != "" {
			label += " · " + kit.Short(kit.Clean(first), 60)
		}
		if n.Read {
			c = t.Dim
		} else {
			label = t.G.Dot + " " + label
		}
		items = append(items, boxItem{glyph: g, color: c, label: label, hint: strings.Join(hint, " "+t.G.Dot+" ")})
	}
	if len(items) == 0 {
		label := "Nothing yet. Decisions, finished or failed sessions and red CI land here."
		if m.inbox.err != "" {
			label = "could not read the inbox: " + m.inbox.err
		}
		items = append(items, boxItem{label: label, static: true})
	}
	title := "Inbox"
	if m.inbox.unread > 0 {
		title = fmt.Sprintf("Inbox · %d unread", m.inbox.unread)
	}
	foot := "  " + keyHints(t, "↑↓", "select", "enter", "open", "a", "mark all read", "esc", "close")
	return m.overBox(screen, m.floatBox(bw, bh, title, "", items, m.inbox.sel, foot), w)
}

// inboxChip is the header's unread count; "" when all is read.
func (m chatView) inboxChip(bar lipgloss.Style) string {
	if m.inbox.unread == 0 {
		return ""
	}
	return m.chip(fmt.Sprintf(" inbox %d ", m.inbox.unread), m.th.Surface, m.th.Accent, true) + bar.Render(" ")
}
