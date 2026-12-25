package chat

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
)

// botAPI starts a conversation with a bot.
type botAPI interface {
	StartBot(ctx context.Context, bot, dir, msg string) (api.Session, error)
}

// botsView is /bots, the other view of the sessions panel: every bot, or one of them (name) with its
// conversations, routines and settings. pick is the bot the list is on, which keeps it when the order
// changes and while the panel is closed; sel is the row in a bot's own view.
type botsView struct {
	l    *api.BotList
	pick string
	sel  int
	name string
	err  string
}

// botNow is a bot as it stands: its conversations are the ones the chat holds, so it is as live as they are.
type botNow struct {
	api.BotInfo
	talks  []chatSession // the last used first
	unread int           // what the inbox holds about them that nobody read, as the web counts it
}

// webSeat is the channel of a conversation held in smithy itself and not in a chat app.
const webSeat = "web"

// botsNow lists the bots: the one that needs you first, then who works, then the last one used.
func (m *chatView) botsNow() []botNow {
	if m.bots.l == nil {
		return nil
	}
	talks := map[string][]chatSession{}
	for _, s := range m.sessions {
		if s.bot != "" && !s.archived {
			talks[s.bot] = append(talks[s.bot], s)
		}
	}
	unread := map[string]int{}
	for _, n := range m.inbox.list {
		if !n.Read && n.Server == "" {
			unread[n.Session]++
		}
	}
	out := make([]botNow, 0, len(m.bots.l.Bots))
	for _, b := range m.bots.l.Bots {
		o := botNow{BotInfo: b, talks: talks[b.Name]}
		slices.SortStableFunc(o.talks, func(a, b chatSession) int { return lastActivity(b).Compare(lastActivity(a)) })
		if o.State != "off" {
			o.State = "idle"
		}
		for _, s := range o.talks {
			o.unread += unread[s.id]
			switch {
			case o.State == "off" || o.State == daemon.StatusNeedsYou:
			case m.needs(s.id) != "":
				o.State = daemon.StatusNeedsYou
			case s.state == "running":
				o.State = daemon.StatusWorking
			}
		}
		out = append(out, o)
	}
	rank := func(b botNow) int {
		return map[string]int{daemon.StatusNeedsYou: -2, daemon.StatusWorking: -1}[b.State]
	}
	slices.SortStableFunc(out, func(a, b botNow) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), b.last().Compare(a.last()), strings.Compare(a.Name, b.Name))
	})
	return out
}

// last is when something was last said in one of its conversations.
func (b botNow) last() time.Time {
	if len(b.talks) == 0 {
		return time.Time{}
	}
	return lastActivity(b.talks[0])
}

// chat is where you talk with the bot here: the newest conversation you started in smithy, as in the web app.
func (b botNow) chat() string {
	for _, s := range b.talks {
		if s.channel == webSeat && s.routine == "" && s.parent == "" && !s.cut {
			return s.id
		}
	}
	return ""
}

// lastWord is the last thing said in a conversation, in one line.
func (m chatView) lastWord(id string) string {
	msgs := m.convs[id]
	if id == m.current {
		msgs = m.msgs
	}
	for _, c := range slices.Backward(msgs) {
		if text := c.kind == "" && c.tool == nil && c.sh == nil; !text || c.who != "agent" && c.who != "you" && c.who != "daemon" {
			continue // "daemon" text is what the agent says while it works
		}
		for l := range strings.Lines(c.text) {
			if l = strings.Trim(strings.TrimSpace(kit.Clean(l)), "#*`> "); l == "" {
				continue
			}
			if c.who == "you" {
				l = "you: " + l
			}
			return l
		}
	}
	return ""
}

// withBot is the bot the open conversation is with, or the one your next message starts one with.
func (m chatView) withBot() string {
	if s, ok := m.session(); ok {
		return s.bot
	}
	return m.toBot
}

// nameOf is how a line about another session calls it: its bot, else its id.
func (m chatView) nameOf(id string) string {
	if i := m.sessionAt(id); i >= 0 && m.sessions[i].bot != "" {
		return m.sessions[i].bot
	}
	return id
}

// between is the text inside the tag that smithy wraps what another agent wrote in; ok false without one.
func between(s, tag string) (string, bool) {
	_, s, ok := strings.Cut(s, "\n<"+tag+" from=")
	if !ok {
		return "", false
	}
	_, s, _ = strings.Cut(s, ">\n")
	if i := strings.LastIndex(s, "\n</"+tag+">"); i >= 0 {
		s = s[:i]
	}
	return strings.ReplaceAll(s, "<\\/"+tag, "</"+tag), true
}

// unwritten is the line for a message no person wrote: another agent's, a wake's or a routine's, without the
// words smithy puts around it for the agent. "" is one that another line shows already; ok false is a person's.
func (m *chatView) unwritten(id, by, text string) (line string, ok bool) {
	kind, from, _ := strings.Cut(by, ":")
	dot := m.th.G.Dot + " "
	switch {
	case kind == "session":
		if strings.HasPrefix(text, "Message from session ") || strings.HasPrefix(text, "The bot ") {
			return "", true // the message itself comes as mail
		}
		if q, ok := between(text, "question"); ok {
			q = kit.Clean(q)
			m.into(from, chatMsg{who: "daemon", kind: "system", text: "→ " + m.nameOf(id) + ": " + q})
			return "← " + m.nameOf(from) + ": " + q, true
		}
		return dot + "started by " + m.nameOf(from) + ": " + kit.Clean(text), true
	case by == "wake":
		var notes []string
		for l := range strings.Lines(text) {
			if n, ok := strings.CutPrefix(strings.TrimRight(l, "\n"), "- "); ok {
				notes = append(notes, n)
			}
		}
		return dot + "came back by itself: " + kit.Clean(cmp.Or(strings.Join(notes, "\n"), text)), true
	case kind == "routine":
		text, _, _ = strings.Cut(text, "\n\nThis is your routine ")
		return dot + "started by its routine " + from + ": " + kit.Clean(text), true
	}
	return "", false
}

// told is a bot's answer without the line that keeps it out of its channel.
func told(s string) string {
	s = strings.TrimSpace(s)
	i := strings.LastIndexByte(s, '\n') + 1
	if strings.Trim(s[i:], " `*.") != "NO_REPLY" {
		return s
	}
	return cmp.Or(strings.TrimSpace(s[:i]), "Nothing to tell.")
}

// hushed takes that line out of the last answer of session id.
func (m *chatView) hushed(id string) {
	msgs := m.convs[id]
	if id == m.current {
		msgs = m.msgs
	}
	if n := len(msgs); n > 0 && msgs[n-1].who == "agent" {
		if t := told(msgs[n-1].text); t != msgs[n-1].text {
			msgs[n-1].text, msgs[n-1].lines = t, nil
		}
	}
}

// readHere marks what the inbox holds about the conversation on screen as read: it is no news to who looks at it.
func (m *chatView) readHere() tea.Cmd {
	if m.current == "" || m.inbox.unread == 0 || m.away {
		return nil
	}
	var ids []int64
	for i, n := range m.inbox.list {
		if n.Read || n.Server != "" || n.Session != m.current {
			continue
		}
		if ids == nil {
			m.inbox.list = slices.Clone(m.inbox.list)
		}
		m.inbox.list[i].Read = true
		ids = append(ids, n.ID)
	}
	if ids == nil {
		return nil
	}
	m.inbox.unread = max(m.inbox.unread-len(ids), 0)
	return m.readNotices(ids)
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
	if m.overlay != overlayAgents {
		m.agentSel = max(m.listedAt(m.current), 0)
	}
	m.overlay, m.botsOn = overlayBots, true
	m.bots.name, m.bots.sel, m.bots.err = "", 0, ""
	if m.bots.pick == "" {
		m.bots.pick = m.withBot()
	}
	return m, tea.Batch(m.loadBots(), m.loadInbox())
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
	if b := m.bots.bot(); b != nil {
		m.bots.sel = max(min(m.bots.sel, len(botRows(b))-1), 0)
	} else {
		m.bots.name = ""
	}
	return m
}

// picked is where the list is in bs.
func (v botsView) picked(bs []botNow) int {
	return max(slices.IndexFunc(bs, func(b botNow) bool { return b.Name == v.pick }), 0)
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
	title, foot, sel := "Bots", "  "+keyHints(t, "esc", "close"), v.sel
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
		bs := m.botsNow()
		sel = v.picked(bs)
		need, wide := 0, 0
		for _, b := range bs {
			wide = max(wide, len(b.Name))
			if b.State == daemon.StatusNeedsYou {
				need++
			}
		}
		title = fmt.Sprintf("Bots %s %d", t.G.Dot, len(bs))
		if need > 0 {
			title += fmt.Sprintf(" %s %d need%s you", t.G.Dot, need, map[bool]string{true: "s"}[need == 1])
		}
		for _, b := range bs {
			items = append(items, m.botLine(b, wide))
		}
		items = append(items, blankRow)
		items = append(items, m.wrapped(t.G.Dot, t.Muted, "A bot is a file in "+v.l.Dir+". Write one, and name it in a channel with /channels.", bw)...)
		foot = "  " + keyHints(t, "↑↓", "move", "enter", "talk", "tab", "sessions", "n", "new topic", "→", "all about it", "esc", "close")
	}
	return m.overBox(screen, m.floatBox(bw, bh, "", title, items, sel, foot), w)
}

// botLine is one bot in the list: how it stands, its last word and what is new. wide is the longest name.
func (m chatView) botLine(b botNow, wide int) boxItem {
	t := m.th
	it := boxItem{glyph: t.G.Off, color: t.Muted, label: b.Name + strings.Repeat(" ", max(wide-len(b.Name), 0))}
	var key []string
	switch b.State {
	case "off":
		it.glyph, it.color = m.sessionGlyph("failed")
		key = append(key, "off")
	case daemon.StatusNeedsYou:
		it.glyph, it.color = m.sessionGlyph("waiting")
		key = append(key, "needs you")
	case daemon.StatusWorking:
		it.glyph, it.color = m.sessionGlyph("running")
		key = append(key, "working")
	}
	if b.unread > 0 {
		key = append(key, fmt.Sprintf("%d new", b.unread))
		if b.State == "idle" {
			it.glyph, it.color = t.G.On, t.Info
		}
	}
	if len(b.talks) > 0 {
		it.hint = cmp.Or(m.lastWord(b.talks[0].id), b.talks[0].title)
		key = append(key, ago(m.since(b.last())))
	}
	if b.Error != "" {
		it.hint = b.Error
	}
	if it.hint == "" {
		it.hint = strings.Join(append(nonEmpty(b.About), botWhere(b.BotInfo)...), " "+t.G.Dot+" ")
	}
	it.key = strings.Join(key, " "+t.G.Dot+" ")
	return it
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

// talkTo opens the conversation you have with a bot, or the start of one: the next message starts it. A bot
// that others talked with and you did not shows those conversations.
func (m chatView) talkTo(b botNow, fresh bool) (tea.Model, tea.Cmd) {
	id := b.chat()
	if !fresh && id == "" && len(b.talks) > 0 && b.State == daemon.StatusNeedsYou {
		id = b.talks[slices.IndexFunc(b.talks, func(s chatSession) bool { return m.needs(s.id) != "" })].id
	}
	switch {
	case b.State == "off":
		m.status(b.Name + " is off: " + b.Error)
		return m, nil
	case !fresh && id == "" && len(b.talks) > 0: // only others talked with it: which one to open is yours to pick
		m.bots.name, m.bots.sel = b.Name, 0
		return m, nil
	case fresh || id == "":
		m.overlay = overlayNone
		m.newSession()
		m.toBot = b.Name
		return m, nil
	}
	m.overlay = overlayNone
	m.visit(id)
	return m, nil
}

func (m chatView) botsKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if m.bots.name == "" {
		return m.botListKey(k)
	}
	v := &m.bots
	b := v.bot()
	if b == nil {
		v.name = ""
		return m, nil
	}
	n := len(botRows(b))
	switch k {
	case "esc", "q", "left":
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

// botListKey moves in the list of bots, talks with one, or goes to the sessions.
func (m chatView) botListKey(k string) (tea.Model, tea.Cmd) {
	bs := m.botsNow()
	i := m.bots.picked(bs)
	switch k {
	case "esc", "q":
		m.overlay = overlayNone
		return m, nil
	case "tab":
		m.overlay, m.botsOn = overlayAgents, false // the list stays on the session it was on
		return m, nil
	}
	if len(bs) == 0 {
		return m, nil
	}
	switch k {
	case "up", "k":
		i = wrapStep(i, -1, len(bs))
	case "down", "j":
		i = wrapStep(i, 1, len(bs))
	case "home":
		i = 0
	case "end":
		i = len(bs) - 1
	}
	m.bots.pick = bs[i].Name
	switch k {
	case "enter":
		return m.talkTo(bs[i], false)
	case "n":
		return m.talkTo(bs[i], true)
	case "right", "l":
		m.bots.name, m.bots.sel = bs[i].Name, 0
	}
	return m, nil
}
