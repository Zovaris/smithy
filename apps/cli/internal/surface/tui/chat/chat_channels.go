package chat

import (
	"errors"
	"image/color"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
	"github.com/charmbracelet/x/ansi"
)

// channelsView is the open /channels: the channels and bots, and the form or question over them.
type channelsView struct {
	l        *api.ChannelList
	projects []string // the folders the project field cycles through
	sel      int
	form     *channelForm
	remove   bool // the selected row's removal waits for y
	busy     string
	note     string // the last action's result
	err      string
}

// channelForm adds or edits a channel, or replaces a bot's token (botOnly).
type channelForm struct {
	was     *api.Channel // the edited channel, nil for a new one
	botOnly bool
	v       map[string]string
	kinds   map[string]bool
	sel     string // the field typed into
	picking bool   // the kinds list is open
	pick    int
	errs    map[string]string
	err     string
}

const newBotOpt = "new bot…"

type channelsMsg struct {
	l        api.ChannelList
	projects []string
	err      error
}

// channelSavedMsg is a finished save or removal: bot is the list after the bot's tokens were
// stored, which may have worked when the channel after it did not.
type channelSavedMsg struct {
	what string
	s    api.ChannelsSaved
	bot  *api.ChannelList
	err  error
}

type channelTestMsg struct {
	name string
	r    api.ConnectTestResult
	err  error
}

func (m chatView) openChannels() (tea.Model, tea.Cmd) {
	m.overlay, m.chans = overlayChannels, channelsView{}
	return m, m.loadChannels()
}

func (m chatView) loadChannels() tea.Cmd {
	cfg, sess := m.cfg, m.sess
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		l, err := cfg.Channels(ctx)
		out := channelsMsg{l: l, err: err}
		if pa, ok := sess.(projectAPI); ok && err == nil {
			ps, _ := pa.Projects(ctx) // without them the folder is typed
			for _, p := range ps.Known {
				out.projects = append(out.projects, p.Dir)
			}
		}
		return out
	}
}

func (m chatView) channelsLoaded(msg channelsMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.chans.err = msg.err.Error()
		return m, nil
	}
	m.chans.setList(msg.l)
	m.chans.err, m.chans.projects = "", msg.projects
	return m, nil
}

// setList takes a fresh list, the selection staying on its row.
func (v *channelsView) setList(l api.ChannelList) {
	key := ""
	if v.l != nil && v.sel < v.rows() {
		key = v.rowKey(v.sel)
	}
	v.l = &l
	for i := range v.rows() {
		if v.rowKey(i) == key {
			v.sel = i
			return
		}
	}
	v.sel, v.remove = min(v.sel, max(v.rows()-1, 0)), false
}

// The rows are the channels, then the bots.
func (v channelsView) rows() int {
	if v.l == nil {
		return 0
	}
	return len(v.l.Channels) + len(v.l.Bots)
}

func (v channelsView) channel() *api.Channel {
	if v.l == nil || v.sel >= len(v.l.Channels) {
		return nil
	}
	return &v.l.Channels[v.sel]
}

func (v channelsView) bot() *api.ChatBot {
	if v.l == nil || v.sel < len(v.l.Channels) || v.sel >= v.rows() {
		return nil
	}
	return &v.l.Bots[v.sel-len(v.l.Channels)]
}

func (v channelsView) rowKey(i int) string {
	if i < len(v.l.Channels) {
		return "channel " + v.l.Channels[i].Key
	}
	b := v.l.Bots[i-len(v.l.Channels)]
	return "bot " + b.App + ":" + b.Name
}

func (v channelsView) app(name string) api.ChatApp {
	if v.l != nil {
		for _, a := range v.l.Apps {
			if a.Name == name {
				return a
			}
		}
	}
	return api.ChatApp{Name: name, Label: name}
}

// channelWords is one line on what a channel does and who it hears.
func channelWords(c api.Channel) string {
	what := []string{c.Mode}
	switch c.Trigger {
	case "all":
		what = append(what, "all messages")
	case "tag":
		what = append(what, "#smithy only")
	}
	if c.Project != "" {
		what = append(what, "in "+filepath.Base(c.Project))
	} else if c.Mode != "notify" {
		what = append(what, "default project")
	}
	if c.Bot != "" && c.Bot != "default" {
		what = append(what, "bot "+c.Bot)
	}
	if len(c.Users) == 0 {
		what = append(what, "hears nobody")
	}
	return strings.Join(what, " · ")
}

// blankRow is one empty row between two parts of a box.
var blankRow = boxItem{label: " ", static: true}

// wrapped are static rows with a long text under the row they belong to.
func (m chatView) wrapped(glyph string, c color.Color, s string, bw int) (out []boxItem) {
	for _, l := range strings.Split(ansi.Wordwrap(text.Clean(s), max(bw-12, 16), ""), "\n") {
		out = append(out, boxItem{glyph: or(glyph, " "), color: c, label: l, static: true})
		glyph = ""
	}
	return out
}

func (m chatView) channelsBox(screen []string, w, h int) []string {
	v := m.chans
	if v.form != nil {
		return m.channelFormBox(screen, w, h)
	}
	t := m.th
	bw, bh := m.boxSize(w, h)
	var items []boxItem
	if v.err != "" {
		items = append(items, m.wrapped(t.G.Fail, t.Err, v.err, bw)...)
	} else if v.l == nil {
		items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: "reading the channels…", static: true})
	}
	if v.l != nil {
		items = append(items, m.channelItems(bw)...)
	}
	switch {
	case v.busy != "":
		items = append(items, blankRow, boxItem{glyph: t.G.Wait, color: t.Muted, label: v.busy, static: true})
	case v.note != "":
		items = append(items, blankRow)
		for _, l := range strings.Split(v.note, "\n") {
			items = append(items, m.wrapped(t.G.Dot, t.Muted, l, bw)...)
		}
	}
	foot := "  " + keyHints(t, "n", "new", "enter", "edit", "t", "test", "D", "remove", "r", "refresh")
	switch {
	case v.remove:
		foot = "  " + keyHints(t, "y", "remove", "esc", "keep")
	case v.l != nil && !v.l.Editable:
		foot = "  " + keyHints(t, "↑↓", "move", "r", "refresh", "esc", "close")
	case v.bot() != nil:
		foot = "  " + keyHints(t, "n", "new channel", "enter", "replace token", "D", "remove", "r", "refresh")
	}
	return m.overBox(screen, m.floatBox(bw, bh, "", "Chat channels", items, v.sel, foot), w)
}

func (m chatView) channelItems(bw int) (items []boxItem) {
	t, v := m.th, m.chans
	app := ""
	for i, c := range v.l.Channels {
		if c.App != app {
			app = c.App
			items = append(items, boxItem{group: v.app(app).Label})
		}
		it := boxItem{glyph: t.G.On, color: t.Ok, label: c.Name, hint: channelWords(c)}
		if len(c.Users) == 0 && c.Mode != "notify" {
			it.glyph, it.color = t.G.Wait, t.Warn
		}
		if c.Error != "" {
			it.glyph, it.color, it.hint = t.G.Fail, t.Err, "off: "+c.Error
		}
		items = append(items, it)
		if i != v.sel {
			continue
		}
		if v.remove {
			items = append(items, m.wrapped(t.G.Wait, t.Warn, channelRemoval(c), bw)...)
			continue
		}
		if c.Error != "" {
			items = append(items, m.wrapped("", t.Muted, c.Error, bw)...)
		}
		if c.Shared != "" {
			items = append(items, m.wrapped("", t.Muted, c.Shared, bw)...)
		}
		if c.From != "" {
			items = append(items, m.wrapped("", t.Muted, "from the setting "+c.From, bw)...)
		}
	}
	if len(v.l.Channels) == 0 {
		items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: "no channels yet", hint: "n adds one: alerts, chats or ideas in Telegram, Slack or Discord", static: true})
	}
	if len(v.l.Bots) > 0 {
		items = append(items, boxItem{group: "Bots"})
	}
	for i, b := range v.l.Bots {
		it := boxItem{glyph: t.G.On, color: t.Ok, label: v.app(b.App).Label + " " + b.Name, hint: countOf(b.Channels, "channel")}
		if b.Channels == 0 {
			it.glyph, it.color, it.hint = t.G.Off, t.Muted, "no channel uses it"
		}
		if b.Error != "" {
			it.glyph, it.color, it.hint = t.G.Fail, t.Err, "off: "+b.Error
		}
		items = append(items, it)
		if len(v.l.Channels)+i != v.sel {
			continue
		}
		if v.remove {
			items = append(items, m.wrapped(t.G.Wait, t.Warn, "Remove this bot? Its token is deleted from smithy's key store.", bw)...)
		} else if b.Error != "" {
			items = append(items, m.wrapped("", t.Muted, b.Error, bw)...)
		}
	}
	if v.l.Error != "" {
		items = append(items, boxItem{group: "Problems"})
		for _, e := range strings.Split(v.l.Error, "\n") {
			items = append(items, m.wrapped(t.G.Fail, t.Err, e, bw)...)
		}
	}
	if !v.l.Editable {
		items = append(items, blankRow, boxItem{glyph: t.G.Dot, color: t.Muted, label: "only the daemon's own machine can change these", static: true})
	}
	return items
}

func countOf(n int, what string) string {
	switch n {
	case 0:
		return "no " + what + "s"
	case 1:
		return "1 " + what
	}
	return strconv.Itoa(n) + " " + what + "s"
}

// channelRemoval says what removing c does.
func channelRemoval(c api.Channel) string {
	s := "Remove this channel? smithy stops posting and listening there; messages and sessions stay."
	if len(c.Older) > 0 {
		s += " It also removes " + strings.Join(c.Older, " and ") + "."
	}
	return s
}

func (m chatView) channelsKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	v := &m.chans
	if v.form != nil {
		return m.channelFormKey(msg)
	}
	k := msg.String()
	if v.remove {
		v.remove = false
		if k == "y" {
			return m.removeRow()
		}
		return m, nil
	}
	switch k {
	case "esc", "q":
		m.overlay = overlayNone
		return m, nil
	case "up", "k":
		v.sel = max(v.sel-1, 0)
		return m, nil
	case "down", "j":
		v.sel = min(v.sel+1, max(v.rows()-1, 0))
		return m, nil
	case "r":
		v.note = ""
		return m, m.loadChannels()
	}
	if v.l == nil || !v.l.Editable || v.busy != "" {
		return m, nil
	}
	c, b := v.channel(), v.bot()
	switch {
	case k == "n":
		v.note, v.form = "", newChannelForm(*v, nil)
	case (k == "enter" || k == "e") && c != nil && c.Locked:
		v.note = "smithy cannot read all of this entry, so it does not edit it: change connect.channels in your config file, or remove it here"
	case (k == "enter" || k == "e") && c != nil:
		v.note, v.form = "", newChannelForm(*v, c)
	case (k == "enter" || k == "e") && b != nil:
		v.note, v.form = "", &channelForm{botOnly: true, sel: "token", v: map[string]string{"app": b.App, "bot": b.Name}, errs: map[string]string{}}
	case k == "D" && (c != nil || b != nil):
		v.note, v.remove = "", true
	case k == "t" && c != nil:
		v.note, v.busy = "", "sending a test message to "+c.Name+"…"
		cfg, name, key := m.cfg, c.Name, c.Key
		return m, func() tea.Msg {
			ctx, cancel := daemonCtx()
			defer cancel()
			r, err := cfg.ConnectTest(ctx, key)
			return channelTestMsg{name: name, r: r, err: err}
		}
	}
	return m, nil
}

func (m chatView) removeRow() (tea.Model, tea.Cmd) {
	v, cfg := &m.chans, m.cfg
	c, b := v.channel(), v.bot()
	if c == nil && b == nil {
		return m, nil
	}
	v.busy = "removing…"
	if b != nil {
		app, name := b.App, b.Name
		return m, func() tea.Msg {
			ctx, cancel := daemonCtx()
			defer cancel()
			s, err := cfg.RemoveBot(ctx, app, name)
			return channelSavedMsg{what: "bot removed", s: s, err: err}
		}
	}
	e := api.ChannelEdit{Rev: v.l.Rev, At: c.At, Key: c.Key}
	name := c.Name
	return m, func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		s, err := cfg.RemoveChannel(ctx, e)
		return channelSavedMsg{what: name + " removed", s: s, err: err}
	}
}

func (m chatView) channelTested(msg channelTestMsg) (tea.Model, tea.Cmd) {
	v := &m.chans
	v.busy = ""
	lines := msg.r.Results
	if msg.r.Error != "" {
		lines = append(lines, msg.r.Error)
	}
	if msg.err != nil {
		lines = []string{msg.name + ": " + msg.err.Error()}
	}
	v.note = strings.Join(lines, "\n")
	return m, nil
}

func (m chatView) channelSaved(msg channelSavedMsg) (tea.Model, tea.Cmd) {
	v := &m.chans
	v.busy = ""
	if msg.bot != nil {
		v.setList(*msg.bot)
		if f := v.form; f != nil {
			f.v["token"], f.v["socket"] = "", ""
			if f.v["bot"] == newBotOpt {
				f.v["bot"], f.v["botname"] = strings.TrimSpace(f.v["botname"]), ""
			}
		}
	}
	var fe *api.FieldError
	stale := errors.As(msg.err, &fe) && fe.Field == "rev"
	if msg.err != nil && v.form == nil {
		v.note = msg.err.Error()
		if stale {
			return m, m.loadChannels()
		}
		return m, nil
	}
	if msg.err != nil {
		f := v.form
		f.err, f.errs = "", map[string]string{}
		switch {
		case stale:
			f.err = msg.err.Error()
			return m, m.loadChannels()
		case fe != nil && slices.Contains(f.shown(*v), f.field(fe.Field)):
			f.sel = f.field(fe.Field)
			f.errs[f.sel] = msg.err.Error()
		default:
			f.err = msg.err.Error()
		}
		return m, nil
	}
	v.form = nil
	v.setList(msg.s.List)
	for i := range v.rows() {
		if v.rowKey(i) == "channel "+msg.s.Key {
			v.sel = i
		}
	}
	v.note = msg.what
	if msg.s.Restart {
		v.note += "; it counts after smithy daemon restarts"
		return m, nil
	}
	// How the app takes it shows a moment later.
	load := m.loadChannels()
	return m, func() tea.Msg { time.Sleep(channelsSettle); return load() }
}

// channelsSettle is how long after a change the list is read again.
var channelsSettle = 3 * time.Second

func newChannelForm(v channelsView, c *api.Channel) *channelForm {
	f := &channelForm{sel: "name", v: map[string]string{"app": "telegram", "mode": "chat", "trigger": "all"}, kinds: map[string]bool{}, errs: map[string]string{}}
	if c == nil {
		if len(v.l.Bots) > 0 {
			f.v["app"] = v.l.Bots[0].App
		}
		f.v["bot"] = f.bots(v)[0]
		return f
	}
	was := *c
	f.was = &was
	for k, s := range map[string]string{"name": c.Name, "app": c.App, "bot": c.Bot, "channel": c.Channel, "mode": c.Mode, "trigger": c.Trigger,
		"project": c.Project, "users": strings.Join(c.Users, ", "), "prompt": c.Prompt, "as": c.As} {
		f.v[k] = s
	}
	for _, k := range c.Kinds {
		f.kinds[k] = true
	}
	return f
}

// bots are the choices of the bot field: the app's bots, or its first one, and a new one.
func (f *channelForm) bots(v channelsView) (out []string) {
	for _, b := range v.l.Bots {
		if b.App == f.v["app"] {
			out = append(out, b.Name)
		}
	}
	if len(out) == 0 {
		return []string{"default"}
	}
	return append(out, newBotOpt)
}

// needsToken reports a chosen bot that has no token yet (a default one may have it from the environment).
func (f *channelForm) needsToken(v channelsView) bool {
	if f.v["bot"] == newBotOpt {
		return true
	}
	for _, b := range v.l.Bots {
		if b.App == f.v["app"] && b.Name == f.v["bot"] {
			return strings.HasPrefix(b.Error, "no ")
		}
	}
	return true
}

// field is the form's row for a field the daemon names.
func (f *channelForm) field(name string) string {
	if name == "bot" && f.v["bot"] == newBotOpt {
		return "botname"
	}
	return name
}

// shown are the rows the chosen app, bot and mode use.
func (f *channelForm) shown(v channelsView) (out []string) {
	socket := v.app(f.v["app"]).Socket != ""
	if f.botOnly {
		if out = []string{"token"}; socket {
			out = append(out, "socket")
		}
		return out
	}
	out = []string{"name"}
	if f.was == nil {
		out = append(out, "app")
	}
	out = append(out, "bot")
	if f.v["bot"] == newBotOpt {
		out = append(out, "botname")
	}
	if f.needsToken(v) {
		if out = append(out, "token"); socket {
			out = append(out, "socket")
		}
	}
	out = append(out, "channel", "mode")
	if f.v["mode"] != "notify" {
		out = append(out, "trigger", "project")
	}
	out = append(out, "users", "kinds")
	if f.v["mode"] == "chat" {
		out = append(out, "as", "prompt")
	}
	return out
}

var channelLabels = map[string]string{"name": "Name", "app": "App", "bot": "Bot", "botname": "New bot's name", "token": "Bot token", "socket": "App-level token",
	"channel": "Channel id", "mode": "Mode", "trigger": "Hears", "project": "Project", "users": "User ids", "kinds": "Alerts", "prompt": "Prompt", "as": "Answers as"}

// The choices of the fields that are cycled, by stored value.
var channelOpts = map[string][][2]string{
	"mode":    {{"chat", "chat"}, {"ideas", "ideas"}, {"notify", "alerts only"}},
	"trigger": {{"all", "every message"}, {"tag", "#smithy or a mention"}},
}

func (f *channelForm) opts(v channelsView, field string) (out [][2]string) {
	switch field {
	case "app":
		for _, a := range v.l.Apps {
			out = append(out, [2]string{a.Name, a.Label})
		}
		return out
	case "bot":
		for _, b := range f.bots(v) {
			out = append(out, [2]string{b, b})
		}
		return out
	}
	return channelOpts[field]
}

// help is the line under the field typed into.
func (f *channelForm) help(v channelsView, field string) string {
	a := v.app(f.v["app"])
	switch field {
	case "name":
		return "What you call it here and in /channels test."
	case "bot":
		if f.was != nil && f.was.Bot != f.v["bot"] {
			return "The new bot must be in the channel too; open threads go over to it."
		}
		return "The connection it uses. Each bot has its own token."
	case "botname":
		return "Lowercase letters, digits, - and _."
	case "token":
		return a.Token + " It is kept in smithy's key store and not shown again."
	case "socket":
		return a.Socket
	case "channel":
		return a.Channel
	case "mode":
		return map[string]string{"chat": "A message starts a session, and its thread carries it on.", "ideas": "A message becomes a draft task for you to approve.",
			"notify": "It posts alerts and starts nothing."}[f.v["mode"]]
	case "project":
		return "The folder its sessions run in; empty is the daemon's own. ←→ goes through your projects."
	case "users":
		s := "Who it hears, separated by commas; empty is nobody. "
		if f.v["mode"] == "notify" {
			s = "Who may answer from there, separated by commas; empty is nobody. "
		}
		return s + a.Users
	case "kinds":
		if f.v["mode"] == "notify" {
			return "enter chooses; none chosen sends the usual ones."
		}
		return "enter chooses alerts about other work to post there too; none by default."
	case "as":
		return "The bot: a file in ~/.smithy/bots, without .md. Empty is smithy itself."
	case "prompt":
		return "Instructions for the sessions it starts. It grants no permission."
	}
	return ""
}

func (f *channelForm) kindList(v channelsView) (out []string) {
	for _, k := range v.l.Kinds {
		if f.kinds[k] {
			out = append(out, k)
		}
	}
	for k, on := range f.kinds {
		if on && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// shownValue is a field as it is drawn. A token never is: dots, and how many characters came in.
func (m chatView) shownValue(f *channelForm, field string) string {
	val, v := f.v[field], m.chans
	cur := ""
	if field == f.sel {
		cur = "▏"
		if !m.th.G.Unicode {
			cur = "_"
		}
	}
	switch field {
	case "token", "socket":
		n := len([]rune(val))
		if n == 0 {
			if slices.ContainsFunc(v.l.Bots, func(b api.ChatBot) bool { return b.App == f.v["app"] && b.Name == f.v["bot"] && b.Stored }) {
				return cur + "(empty keeps what is stored)"
			}
			return cur
		}
		dot := "•"
		if !m.th.G.Unicode {
			dot = "*"
		}
		return strings.Repeat(dot, min(n, 12)) + cur + " " + countOf(n, "character")
	case "kinds":
		if ks := f.kindList(v); len(ks) > 0 {
			return strings.Join(ks, ", ")
		}
		if f.v["mode"] == "notify" {
			return "the usual ones"
		}
		return "none"
	}
	if opts := f.opts(v, field); opts != nil {
		for _, o := range opts {
			if o[0] == val {
				val = o[1]
			}
		}
		return "‹ " + val + " ›"
	}
	return strings.ReplaceAll(val, "\n", " ⏎ ") + cur
}

func (m chatView) channelFormBox(screen []string, w, h int) []string {
	t, v := m.th, m.chans
	f := v.form
	bw, bh := m.boxSize(w, h)
	title := "New channel"
	switch {
	case f.botOnly:
		title = "New token for " + v.app(f.v["app"]).Label + " " + f.v["bot"]
	case f.was != nil:
		title = "Edit " + f.was.Name
	}
	var items []boxItem
	sel := 0
	if f.picking {
		for _, k := range v.l.Kinds {
			it := boxItem{glyph: t.G.Off, color: t.Muted, label: k}
			if f.kinds[k] {
				it.glyph, it.color = t.G.On, t.Ok
			}
			items = append(items, it)
		}
		foot := "  " + keyHints(t, "↑↓", "move", "space", "on or off", "esc", "back")
		return m.overBox(screen, m.floatBox(bw, bh, "", title+" "+t.G.Dot+" alerts", items, f.pick, foot), w)
	}
	for i, k := range f.shown(v) {
		val := m.shownValue(f, k)
		if room := bw - 26; ansi.StringWidth(val) > room && room > 8 {
			val = "…" + ansi.TruncateLeft(val, ansi.StringWidth(val)-room+1, "")
		}
		label := channelLabels[k]
		items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: label + strings.Repeat(" ", max(15-len(label), 0)), hint: val})
		if k == f.sel {
			sel = i
		}
		if e := f.errs[k]; e != "" {
			items = append(items, m.wrapped(t.G.Fail, t.Err, e, bw)...)
		}
		if k == f.sel {
			if s := f.help(v, k); s != "" {
				items = append(items, m.wrapped("", t.Muted, s, bw)...)
			}
		}
	}
	if f.was != nil && f.was.From != "" {
		s := "It comes from the setting " + f.was.From + ". Saving makes it an entry of connect.channels, which goes before that setting."
		if f.was.App == "telegram" && f.was.Mode == "notify" {
			s += " An alerts channel of the list does not take idea: and /server messages."
		}
		items = append(items, blankRow)
		items = append(items, m.wrapped(t.G.Dot, t.Muted, s, bw)...)
	}
	if f.err != "" {
		items = append(items, blankRow)
		items = append(items, m.wrapped(t.G.Fail, t.Err, f.err, bw)...)
	}
	if v.busy != "" {
		items = append(items, blankRow, boxItem{glyph: t.G.Wait, color: t.Muted, label: v.busy, static: true})
	}
	foot := "  " + keyHints(t, "ctrl+s", "save", "↑↓", "field", "←→", "choose", "esc", "back")
	return m.overBox(screen, m.floatBox(bw, bh, "", title, items, sel, foot), w)
}

func (m chatView) channelFormKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	v := &m.chans
	f, k := v.form, msg.String()
	if v.busy != "" { // the answer is on its way, and it is about what was sent
		return m, nil
	}
	if f.picking {
		switch k {
		case "esc", "q":
			f.picking = false
		case "up", "k":
			f.pick = max(f.pick-1, 0)
		case "down", "j":
			f.pick = min(f.pick+1, len(v.l.Kinds)-1)
		case "space", "enter":
			f.kinds[v.l.Kinds[f.pick]] = !f.kinds[v.l.Kinds[f.pick]]
		}
		return m, nil
	}
	shown := f.shown(*v)
	pos := max(slices.Index(shown, f.sel), 0)
	opts := f.opts(*v, f.sel)
	typed := opts == nil && f.sel != "kinds"
	switch k {
	case "esc":
		v.form = nil
	case "up", "shift+tab":
		f.sel = shown[max(pos-1, 0)]
	case "enter":
		if f.sel == "kinds" {
			f.picking, f.pick = true, 0
			return m, nil
		}
		f.sel = shown[min(pos+1, len(shown)-1)]
	case "down", "tab":
		f.sel = shown[min(pos+1, len(shown)-1)]
	case "left", "right":
		d := map[string]int{"left": -1, "right": 1}[k]
		if f.sel == "project" && len(v.projects) > 0 {
			ps := append([]string{""}, v.projects...)
			f.v["project"] = ps[wrapStep(max(slices.Index(ps, f.v["project"]), 0), d, len(ps))]
		}
		if opts == nil {
			return m, nil
		}
		at := slices.IndexFunc(opts, func(o [2]string) bool { return o[0] == f.v[f.sel] })
		f.choose(*v, f.sel, opts[wrapStep(max(at, 0), d, len(opts))][0])
	case "backspace":
		if r := []rune(f.v[f.sel]); typed && len(r) > 0 {
			f.v[f.sel] = string(r[:len(r)-1])
		}
	case "ctrl+u":
		if typed {
			f.v[f.sel] = ""
		}
	case "ctrl+s":
		return m.saveForm()
	default:
		if typed && msg.Text != "" {
			f.v[f.sel] += msg.Text
			delete(f.errs, f.sel)
		}
	}
	return m, nil
}

// choose sets a cycled field and what hangs on it: another app has other bots and other ids, and
// each mode has its own usual trigger.
func (f *channelForm) choose(v channelsView, field, val string) {
	f.v[field] = val
	delete(f.errs, field)
	switch field {
	case "app":
		f.v["bot"], f.v["token"], f.v["socket"] = f.bots(v)[0], "", ""
	case "bot":
		f.v["token"], f.v["socket"] = "", ""
	case "mode":
		f.v["trigger"] = map[string]string{"chat": "all", "ideas": "tag"}[val]
	}
}

// channelPaste puts pasted text in the field typed into: it never reaches the composer, where a
// token would be shown and sent.
func (m chatView) channelPaste(s string) chatView {
	f := m.chans.form
	if f == nil || m.chans.busy != "" || f.picking || f.sel == "kinds" || f.opts(m.chans, f.sel) != nil {
		return m
	}
	if f.sel != "prompt" {
		s = strings.Join(strings.Fields(s), " ")
	}
	f.v[f.sel] += strings.ReplaceAll(s, "\r\n", "\n")
	delete(f.errs, f.sel)
	return m
}

// saveForm stores the bot's tokens when some were typed, then the channel.
func (m chatView) saveForm() (tea.Model, tea.Cmd) {
	v := &m.chans
	f, cfg := v.form, m.cfg
	shown := f.shown(*v)
	val := func(k string) string {
		if !slices.Contains(shown, k) {
			return ""
		}
		return strings.TrimSpace(f.v[k])
	}
	app, bot := f.v["app"], f.v["bot"]
	if bot == newBotOpt {
		bot = val("botname")
		if bot == "" {
			f.sel, f.errs = "botname", map[string]string{"botname": "the bot needs a name"}
			return m, nil
		}
		if slices.Contains(f.bots(*v), bot) {
			f.sel, f.errs = "botname", map[string]string{"botname": "there is a bot with this name already: choose it above"}
			return m, nil
		}
	}
	tok := api.BotTokens{Token: val("token"), Socket: val("socket")}
	putBot := slices.Contains(shown, "token")
	if f.botOnly && tok == (api.BotTokens{}) {
		f.errs = map[string]string{"token": "type the new token"}
		return m, nil
	}
	c := api.Channel{Name: val("name"), App: app, Bot: bot, Channel: val("channel"), Mode: f.v["mode"], Trigger: val("trigger"), Project: val("project"), Prompt: val("prompt"), As: val("as"),
		Users: strings.FieldsFunc(f.v["users"], func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }), Kinds: f.kindList(*v)}
	e := api.ChannelEdit{Rev: v.l.Rev, At: -1, Channel: c}
	if f.was != nil {
		i := slices.IndexFunc(v.l.Channels, func(x api.Channel) bool { return x.Key == f.was.Key })
		if i < 0 {
			f.err = "this channel was removed meanwhile; esc leaves the form"
			return m, nil
		}
		e.At, e.Key = v.l.Channels[i].At, f.was.Key
	}
	f.err, f.errs = "", map[string]string{}
	v.busy = "saving…"
	only := f.botOnly
	return m, func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		out := channelSavedMsg{what: c.Name + " saved; t sends a test message"}
		if putBot {
			s, err := cfg.SaveBot(ctx, app, bot, tok)
			if only || err != nil {
				return channelSavedMsg{what: "token replaced", s: s, err: err}
			}
			out.bot = &s.List
		}
		out.s, out.err = cfg.SaveChannel(ctx, e)
		return out
	}
}
