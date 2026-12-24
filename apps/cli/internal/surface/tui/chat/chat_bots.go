package chat

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
)

// botsView is the open /bots: every bot, or one of them (name) with what waits on you, its
// conversations and its routines.
type botsView struct {
	l    *api.BotList
	sel  int
	name string
	err  string
}

type botsMsg struct {
	l   api.BotList
	err error
}

// botRow is a selectable row of a bot's own view: a conversation, by its session, or a routine.
type botRow struct {
	session string
	routine *workflow.TaskInfo
}

func (m chatView) openBots() (tea.Model, tea.Cmd) {
	if m.flows == nil {
		m.system("/bots needs the daemon")
		return m, nil
	}
	m.overlay, m.bots = overlayBots, botsView{}
	return m, m.loadBots()
}

func (m chatView) loadBots() tea.Cmd {
	c := m.flows
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		l, err := c.Bots(ctx)
		return botsMsg{l: l, err: err}
	}
}

func (m chatView) botsLoaded(msg botsMsg) chatView {
	m.bots.err = ""
	if msg.err != nil {
		m.bots.err = msg.err.Error()
		return m
	}
	m.bots.l = &msg.l
	n := len(msg.l.Bots)
	if b := m.bots.bot(); b != nil {
		n = len(botRows(b))
	} else {
		m.bots.name = ""
	}
	m.bots.sel = max(min(m.bots.sel, n-1), 0)
	return m
}

// bot is the one that is open, nil on the list.
func (v botsView) bot() *api.BotInfo {
	if v.l == nil {
		return nil
	}
	if i := slices.IndexFunc(v.l.Bots, func(b api.BotInfo) bool { return b.Name == v.name }); i >= 0 {
		return &v.l.Bots[i]
	}
	return nil
}

// botRows are the rows of b's view that can be selected, in the order botItems draws them.
func botRows(b *api.BotInfo) (out []botRow) {
	for _, s := range b.Sessions {
		out = append(out, botRow{session: s.ID})
	}
	for i := range b.Routines {
		out = append(out, botRow{routine: &b.Routines[i]})
	}
	return out
}

func (m chatView) botsBox(screen []string, w, h int) []string {
	t, v := m.th, m.bots
	bw, bh := m.boxSize(w, h)
	title, foot := "Bots", "  "+keyHints(t, "↑↓", "move", "enter", "open", "esc", "close")
	var items []boxItem
	switch b := v.bot(); {
	case v.err != "":
		items = m.wrapped(t.G.Fail, t.Err, v.err, bw)
	case v.l == nil:
		items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: "reading the bots…", static: true})
	case b != nil:
		title += " " + t.G.Dot + " " + b.Name
		items = m.botItems(b, bw)
		foot = "  " + keyHints(t, "enter", "open", "r", "run routine now", "p", "pause or resume it", "esc", "back")
	default:
		for _, b := range v.l.Bots {
			g, c, word := t.G.Off, t.Muted, "idle"
			switch b.State {
			case "off":
				g, c, word = t.G.Fail, t.Err, "off"
			case daemon.StatusNeedsYou:
				g, c, word = t.G.Wait, t.Warn, "needs you"
			case daemon.StatusWorking:
				g, c, word = t.G.Half, t.Info, "working"
			}
			hint := b.About
			if b.Error != "" {
				hint = b.Error
			}
			items = append(items, boxItem{glyph: g, color: c, label: b.Name, hint: strings.Join(append([]string{hint}, botWhere(b)...), " "+t.G.Dot+" "), key: word})
		}
		items = append(items, blankRow)
		items = append(items, m.wrapped(t.G.Dot, t.Muted, "A bot is a file in "+v.l.Dir+". Write one, and name it in a channel with /channels.", bw)...)
	}
	return m.overBox(screen, m.floatBox(bw, bh, "", title, items, v.sel, foot), w)
}

// botWhere says where b answers and how many routines it has on.
func botWhere(b api.BotInfo) (out []string) {
	for _, c := range b.Channels {
		if c.Error == "" {
			out = append(out, "#"+c.Name)
		}
	}
	n := 0
	for _, r := range b.Routines {
		if r.Enabled {
			n++
		}
	}
	switch {
	case n == 1:
		out = append(out, "1 routine")
	case n > 1:
		out = append(out, strconv.Itoa(n)+" routines")
	}
	return out
}

func (m chatView) botItems(b *api.BotInfo, bw int) (items []boxItem) {
	t := m.th
	line := func(label, hint string) {
		items = append(items, boxItem{glyph: " ", color: t.Muted, label: label, hint: hint, static: true})
	}
	if b.About != "" {
		items = append(items, m.wrapped("", t.Muted, b.About, bw)...)
	}
	if b.Error != "" {
		items = append(items, m.wrapped(t.G.Fail, t.Err, b.Error, bw)...)
	}
	items = append(items, boxItem{group: "Conversations"})
	if len(b.Sessions) == 0 {
		line("none yet", "")
	}
	for _, s := range b.Sessions {
		state := s.Status
		if slices.ContainsFunc(b.Waiting, func(d api.Decision) bool { return d.Session == s.ID }) {
			state = "waiting"
		}
		g, c := m.sessionGlyph(state)
		hint := ago(m.clockNow().Sub(s.Updated))
		if s.Routine != "" {
			hint = "routine " + s.Routine + " " + t.G.Dot + " " + hint
		}
		items = append(items, boxItem{glyph: g, color: c, label: s.Title, hint: hint})
	}
	items = append(items, boxItem{group: "Routines"})
	if len(b.Routines) == 0 {
		line("none", "ask it in the chat for something regular")
	}
	for _, r := range b.Routines {
		g, c, key := t.G.Off, t.Muted, "paused"
		if r.Enabled {
			g, c, key = t.G.On, t.Ok, "on"
		}
		hint := r.Every
		if r.Next != nil && r.Enabled {
			hint += " " + t.G.Dot + " next " + r.Next.Local().Format("Mon 15:04")
		}
		if r.Last != nil && r.Last.Status != workflow.StatusOK {
			hint += " " + t.G.Dot + " last " + r.Last.Status
		}
		items = append(items, boxItem{glyph: g, color: c, label: r.Name, hint: hint, key: key})
	}
	items = append(items, boxItem{group: "Settings"})
	for _, c := range b.Channels {
		if c.Error != "" {
			line("Channel "+c.Name, "off: "+c.Error)
		} else {
			line("Channel "+c.Name, c.App)
		}
	}
	if len(b.Channels) == 0 {
		line("Channel", "none: name it in one with /channels")
	}
	line("Runs on", or(strings.TrimSpace(b.Runs+" "+b.Effort), "the default model"))
	line("Merges", map[bool]string{true: "by itself, once the checks pass", false: "after you say yes"}[b.Merges == "auto"])
	if len(b.Skills) > 0 {
		line("Skills", strings.Join(b.Skills, ", "))
	}
	if b.Ours {
		line("File", "comes with smithy; yours would be "+b.Path)
	} else {
		line("File", b.Path)
	}
	return items
}

func (m chatView) botsKey(k string) (tea.Model, tea.Cmd) {
	v := &m.bots
	b := v.bot()
	n := 0
	if b != nil {
		n = len(botRows(b))
	} else if v.l != nil {
		n = len(v.l.Bots)
	}
	switch k {
	case "esc", "q", "left":
		if b == nil {
			m.overlay = overlayNone
			return m, nil
		}
		v.sel = max(slices.IndexFunc(v.l.Bots, func(o api.BotInfo) bool { return o.Name == b.Name }), 0)
		v.name = ""
		return m, nil
	case "up", "k":
		v.sel = max(v.sel-1, 0)
		return m, nil
	case "down", "j":
		v.sel = max(min(v.sel+1, n-1), 0)
		return m, nil
	}
	if v.sel >= n {
		return m, nil
	}
	if b == nil {
		if k == "enter" || k == "right" {
			v.name, v.sel = v.l.Bots[v.sel].Name, 0
		}
		return m, nil
	}
	row := botRows(b)[v.sel]
	if row.routine == nil {
		if k == "enter" {
			m.overlay = overlayNone
			m.visit(row.session)
		}
		return m, nil
	}
	name, on, c := row.routine.Name, !row.routine.Enabled, m.flows
	switch k {
	case "enter":
		return m, func() tea.Msg {
			ctx, cancel := daemonCtx()
			defer cancel()
			d, err := c.Schedule(ctx, name)
			return workflowDetailMsg{sd: &d, err: err}
		}
	case "r":
		m.status("running " + name)
		return m, func() tea.Msg {
			ctx, cancel := daemonCtx()
			defer cancel()
			return workflowDoneMsg{what: "started: it answers in its channel", name: name, err: c.RunCron(ctx, name)}
		}
	case "p", "space":
		return m, func() tea.Msg {
			ctx, cancel := daemonCtx()
			defer cancel()
			_, err := c.SetSchedule(ctx, name, on)
			return workflowDoneMsg{what: map[bool]string{true: "resumed", false: "paused"}[on], name: name, err: err}
		}
	}
	return m, nil
}
