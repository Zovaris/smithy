package connect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"
)

// What a message in a channel does. Every mode sends the notes its kinds name; a reply in a thread
// smithy opened and an answer to a decision count in all of them.
const (
	ModeNotify = "notify" // starts nothing
	ModeChat   = "chat"   // starts a session in a thread of its own; with #smithy it is an idea
	ModeIdeas  = "ideas"  // goes to Intake, which plans it and asks before it adds anything
)

// Which messages may start something: every one, or only those that call smithy with #smithy, smithy:
// or a mention of the bot. In a chat channel #smithy builds, and the other two talk.
const (
	TriggerAll = "all"
	TriggerTag = "tag"
)

// DefaultBot is an app's first bot, the token under the app's own name in smithy auth.
const DefaultBot = "default"

// MaxPrompt is the longest channel prompt, in characters.
const MaxPrompt = 4000

// Apps are the chat apps, in the order they are listed.
var Apps = []string{"telegram", "slack", "discord"}

// Channel is one place on a chat app and how smithy acts there (one entry of connect.channels).
type Channel struct {
	Name    string   `json:"name"`
	App     string   `json:"app"`
	Bot     string   `json:"bot,omitempty"`
	ID      string   `json:"channel"`
	Mode    string   `json:"mode"`
	Trigger string   `json:"trigger,omitempty"`
	Project string   `json:"project,omitempty"`
	Users   []string `json:"users,omitempty"`
	Kinds   []string `json:"kinds,omitempty"`
	Prompt  string   `json:"prompt,omitempty"`
	As      string   `json:"as,omitempty"` // the bot file that answers here, bots.Main when empty

	// From is the old setting the channel was read from ("" for an entry of connect.channels).
	From string `json:"-"`
	// alerts: it gets notes about work it did not start. commands: idea: and /server work in it.
	alerts, commands bool
	// wasNotify and wasChat mark the places connect.<app>.notify and .chat name: state written
	// under the app's name belongs to them.
	wasNotify, wasChat bool
	// shared: another bot's channel names the same place, so one of them answers (Hub.mine).
	shared bool
}

// Key is what the hub's state files the channel under: its place, so a rename keeps the threads.
func (c Channel) Key() string { return c.BotKey() + "/" + c.ID }

// BotKey names the channel's bot; see BotKey.
func (c Channel) BotKey() string { return BotKey(c.App, c.Bot) }

// place is where the channel is on its app, whatever bot is in it.
func (c Channel) place() string { return c.App + "/" + c.ID }

// allows reports whether user is on the channel's list; an empty list hears nobody.
func (c Channel) allows(user string) bool { return user != "" && slices.Contains(c.Users, user) }

// heard reports whether user counts in channel id, or in any of chs when only the thread is known
// (id ""): the hub then finds the thread's channel and checks that one's list.
func heard(chs []Channel, id, user string) bool {
	return slices.ContainsFunc(chs, func(c Channel) bool { return (id == "" || c.ID == id) && c.allows(user) })
}

func hasChannel(chs []Channel, id string) bool {
	return slices.ContainsFunc(chs, func(c Channel) bool { return c.ID == id })
}

// wants reports whether the channel takes a note of kind; own is a note about a session it started.
func (c Channel) wants(kind string, own bool) bool {
	if !own && !c.alerts {
		return false
	}
	switch {
	case c.From != "":
		return Kinds(c.App)[kind]
	case len(c.Kinds) > 0:
		return slices.Contains(c.Kinds, kind)
	}
	return defaultKinds()[kind]
}

// pinned reports a channel whose sessions run on this server whatever /server says: its project is
// a folder here, and a saved server would not get its prompt or its bot.
func (c Channel) pinned() bool { return c.Project != "" || c.Prompt != "" || c.As != "" }

// Bot is one token's connection, shared by every channel on it. Channel ids are the app's own; a
// thread or ref only means something together with its channel.
type Bot interface {
	Thread(ctx context.Context, channel, title string) (string, error)
	StartChat(ctx context.Context, channel string, in Inbound, title string) (string, error)
	Send(ctx context.Context, channel, thread string, n Note, buttons []Button) (ref string, err error)
	Update(ctx context.Context, channel, ref string, n Note) error
	Receive(ctx context.Context) ([]Inbound, error)
}

// Room is a Channel on its Bot, the Connector the hub sees.
type Room struct {
	Channel
	Bot Bot
}

// Name is the channel's state key.
func (r *Room) Name() string { return r.Key() }

func (r *Room) Thread(ctx context.Context, _, title string) (string, error) {
	return r.Bot.Thread(ctx, r.ID, title)
}

func (r *Room) StartChat(ctx context.Context, in Inbound, title string) (string, error) {
	return r.Bot.StartChat(ctx, r.ID, in, title)
}

func (r *Room) Send(ctx context.Context, thread string, n Note, buttons []Button) (string, error) {
	return r.Bot.Send(ctx, r.ID, thread, n, buttons)
}

func (r *Room) Update(ctx context.Context, ref string, n Note) error {
	return r.Bot.Update(ctx, r.ID, ref, n)
}

// Receive is the bot's: Hub.Run calls it once per bot, not once per channel.
func (r *Room) Receive(ctx context.Context) ([]Inbound, error) { return r.Bot.Receive(ctx) }

func (r *Room) MultiSelect() bool {
	m, ok := r.Bot.(MultiSelect)
	return ok && m.MultiSelect()
}

func (r *Room) Buttons(ctx context.Context, ref string, buttons []Button) error {
	b, ok := r.Bot.(interface {
		Buttons(ctx context.Context, channel, ref string, buttons []Button) error
	})
	if !ok {
		return errors.New(r.App + ": buttons cannot be replaced")
	}
	return b.Buttons(ctx, r.ID, ref, buttons)
}

var (
	tagRe    = lazyre.Lazy(`(?i)(^|\s)#smithy[:,.!?]?(\s|$)`)
	prefixRe = lazyre.Lazy(`(?i)^\s*smithy:`)
)

// Tagged reports whether msg calls smithy (#smithy, a leading smithy:, or mention, the bot mention
// the connector found in it) and returns msg without the tag.
func Tagged(msg, mention string) (string, bool) {
	ok := false
	if mention != "" && strings.Contains(msg, mention) {
		msg, ok = strings.TrimLeft(strings.ReplaceAll(msg, mention, ""), " \t:,"), true
	}
	if m := tagRe.FindStringSubmatchIndex(msg); m != nil {
		msg, ok = msg[:m[2]]+msg[m[4]:], true
	}
	if m := prefixRe.FindStringIndex(msg); m != nil {
		msg, ok = msg[m[1]:], true
	}
	return strings.TrimSpace(msg), ok
}

// hashtag reports whether msg holds #smithy, which asks for a plan and a build wherever it is
// written, and returns msg without it (and without mention).
func hashtag(msg, mention string) (string, bool) {
	if !tagRe.MatchString(msg) {
		return "", false
	}
	msg, _ = Tagged(msg, mention)
	return msg, true
}

// hint is what the channel answers, once a day, to a message it leaves alone; "" for none.
func (c Channel) hint() string {
	switch {
	case c.Mode == ModeIdeas:
		return "Start with #smithy to have it planned."
	case c.Mode == ModeChat && c.Trigger == TriggerTag:
		return "Mention me to talk, or start with #smithy to have it planned."
	}
	return ""
}

// Status is a configured channel and why it is off ("" when it can run).
type Status struct {
	Channel
	Err string
	// At is the entry's index in connect.channels, -1 for a channel of an older setting.
	At int
	// Locked is an entry smithy cannot read whole (a field it does not know, a wrong type): it can
	// be removed but not edited, since saving it would lose what was not read.
	Locked bool
}

// FieldError is what is wrong with one field of a channel or a bot, by its JSON name.
type FieldError struct{ Field, Msg string }

func (e *FieldError) Error() string { return e.Msg }

func bad(field, format string, a ...any) error { return &FieldError{field, fmt.Sprintf(format, a...)} }

var idShape = map[string]struct {
	ok   func(string) bool
	want string
}{
	"telegram": {func(s string) bool { return chatIDRe.MatchString(s) }, "the numeric id of a supergroup with topics"},
	"slack":    {func(s string) bool { return slackChRe.MatchString(s) }, "a channel id (C… or G…), not a name"},
	"discord":  {func(s string) bool { return snowflakeRe.MatchString(s) }, "the numeric id of a server text channel"},
}

// check fills c's defaults and says what is wrong with it.
func (c *Channel) check() error {
	c.Name, c.Project = strings.TrimSpace(c.Name), strings.TrimSpace(c.Project)
	c.Prompt, c.As = strings.TrimSpace(c.Prompt), strings.TrimSpace(c.As)
	if c.Bot == "" {
		c.Bot = DefaultBot
	}
	shape, known := idShape[c.App]
	switch {
	case c.Name == "":
		return bad("name", "name is missing")
	case !known:
		return bad("app", "app must be one of %s", strings.Join(Apps, ", "))
	case !botNameRe.MatchString(c.Bot):
		return bad("bot", "bot %q: %s", c.Bot, botNameWant)
	case !shape.ok(c.ID):
		return bad("channel", "channel must be %s", shape.want)
	}
	switch c.Mode {
	case ModeNotify:
		for _, f := range [][2]string{{"trigger", c.Trigger}, {"project", c.Project}, {"prompt", c.Prompt}, {"as", c.As}} {
			if f[1] != "" {
				return bad(f[0], "a notify channel only sends: trigger, project, prompt and as are for chat and ideas")
			}
		}
	case ModeChat, ModeIdeas:
		if c.Trigger == "" {
			c.Trigger = map[string]string{ModeChat: TriggerAll, ModeIdeas: TriggerTag}[c.Mode]
		}
		if c.Trigger != TriggerAll && c.Trigger != TriggerTag {
			return bad("trigger", "trigger must be all or tag")
		}
		if c.Mode == ModeIdeas && c.Prompt != "" {
			return bad("prompt", "prompt is for chat channels")
		}
		if c.Mode == ModeIdeas && c.As != "" {
			return bad("as", "as is for chat channels")
		}
	default:
		return bad("mode", "mode must be notify, chat or ideas")
	}
	if rest, ok := strings.CutPrefix(c.Project, "~/"); ok {
		if h, err := os.UserHomeDir(); err == nil {
			c.Project = filepath.Join(h, rest)
		}
	}
	if c.Project != "" && !filepath.IsAbs(c.Project) {
		return bad("project", "project must be a full folder path")
	}
	if c.As != "" && !bots.ValidName(c.As) {
		return bad("as", "as is the name of a bot file: up to 32 lowercase letters, digits, - and _")
	}
	if utf8.RuneCountInString(c.Prompt) > MaxPrompt {
		return bad("prompt", "prompt is over %d characters", MaxPrompt)
	}
	c.alerts, c.commands = c.Mode == ModeNotify || len(c.Kinds) > 0, c.Mode != ModeNotify
	return nil
}

// parseChannels reads a connect.channels value. A bad entry comes back with its Err set, so one
// mistake turns off one channel; the error is a value that is no list at all.
func parseChannels(raw string) ([]Status, error) {
	sts, _, err := parseAll(raw)
	return sts, err
}

// parseAll is parseChannels with each entry's own error, which names its field.
func parseAll(raw string) ([]Status, []error, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil, nil, fmt.Errorf("%s must be a JSON list of channels", config.ChannelsKey)
	}
	var out []Status
	var errs []error
	names, keys := map[string]bool{}, map[string]string{}
	for i, it := range items {
		s := Status{At: i}
		d := json.NewDecoder(strings.NewReader(string(it)))
		d.DisallowUnknownFields()
		err := d.Decode(&s.Channel)
		if err != nil {
			s.Locked = true
			var te *json.UnmarshalTypeError
			if errors.As(err, &te) {
				err = fmt.Errorf("%s has the wrong type (ids go in quotes)", te.Field)
			}
		} else {
			err = s.check()
		}
		if s.Name == "" {
			s.Name = fmt.Sprintf("channel %d", i+1)
		}
		if err == nil {
			low := strings.ToLower(s.Name)
			switch other := keys[s.Key()]; {
			case names[low]:
				err = bad("name", "another channel has this name")
			case other != "":
				err = bad("channel", "the same place as %q", other)
			default:
				names[low], keys[s.Key()] = true, s.Name
			}
		}
		if err != nil {
			s.Err = err.Error()
		}
		out, errs = append(out, s), append(errs, err)
	}
	return out, errs, nil
}

func init() {
	config.CheckChannels = func(raw string) error {
		sts, err := parseChannels(raw)
		for _, s := range sts {
			if s.Err != "" {
				err = errors.Join(err, errors.New(s.Name+": "+s.Err))
			}
		}
		return err
	}
}

// noNotify is connect.<app>.notify for an app whose alerts go nowhere, not even to its chat channel.
const noNotify = "none"

// old is app's channels from the settings that came before connect.channels: a notifications
// channel and a chat channel, or one that is both.
func old(d config.Doc, app string) []Status {
	key := oldKey[app]
	get := func(k string) string { return strings.TrimSpace(d.Get(k)) }
	chat, notify := get("connect."+app+".chat"), get("connect."+app+".notify")
	from := "connect." + app + ".notify"
	if notify == "" {
		if notify = get(key); notify != "" {
			from = key
		}
	}
	var users []string
	for _, u := range strings.Split(get("connect."+app+".users"), ",") {
		if u = strings.TrimSpace(u); u != "" {
			users = append(users, u)
		}
	}
	base := Channel{App: app, Bot: DefaultBot, Users: users}
	mk := func(name, id, mode, from, bad string) Status {
		c := base
		c.Name, c.ID, c.Mode, c.From = app+" "+name, id, mode, from
		s := Status{Channel: c, At: -1}
		if !idShape[app].ok(id) {
			s.Err = bad + " must be " + idShape[app].want
		}
		return s
	}
	kinds := Kinds(app)
	var out []Status
	if notify != "" && notify != noNotify && notify != chat {
		s := mk("notifications", notify, ModeNotify, from, "connect."+app+".notify (or "+key+")")
		s.alerts, s.commands, s.wasNotify = true, app == "telegram", true
		s.Kinds = slices.Sorted(maps.Keys(kinds))
		out = append(out, s)
	}
	if chat != "" {
		s := mk("chat", chat, ModeChat, "connect."+app+".chat", "connect."+app+".chat")
		s.Trigger, s.commands, s.wasChat = TriggerAll, true, true
		s.alerts = notify == "" || notify == chat
		s.wasNotify = s.alerts
		if s.alerts {
			s.Kinds = slices.Sorted(maps.Keys(kinds))
		}
		out = append(out, s)
	}
	return out
}

var oldKey = map[string]string{"telegram": "notify.telegram.chat", "slack": "connect.slack.channel", "discord": "connect.discord.channel"}

// View is the chat side of the user's own settings (a repo's are never read), as smithy runs it.
type View struct {
	// Channels are the older connect.<app>.* settings' first, then the entries of connect.channels,
	// app by app, each with why it is off. An entry replaces an older setting for the same place.
	Channels []Status
	Bots     []BotStatus
	// Rev names the settings the view was read from; Save and Remove refuse a change made on others.
	Rev string
	// Err is what belongs to no channel; Broken is settings that could not be read at all.
	Err    error
	Broken bool
}

// List is Read's channels and what belongs to none of them.
func List() ([]Status, error) {
	v := Read()
	return v.Channels, v.Err
}

// Read reads the channels and the bots they need.
func Read() View {
	d, err := config.User()
	if err != nil {
		return View{Err: err, Broken: true}
	}
	v := View{Rev: rev(d)}
	listed, lerr := parseChannels(d.Get(config.ChannelsKey))
	v.Broken = lerr != nil
	errs := []error{lerr}
	stored, nerr := storedBots()
	errs = append(errs, nerr)
	for _, app := range Apps {
		mine := merge(old(d, app), listed, app)
		bots, err := readBots(app, stored[app], mine)
		errs = append(errs, err)
		v.Bots, v.Channels = append(v.Bots, bots...), append(v.Channels, mine...)
	}
	for _, s := range listed {
		if !slices.Contains(Apps, s.App) {
			v.Channels = append(v.Channels, s)
		}
	}
	for i := range v.Channels {
		c := &v.Channels[i].Channel
		c.shared = len(v.Sharing(*c)) > 0
	}
	v.Err = errors.Join(errs...)
	return v
}

// Sharing are the channels other bots have in c's place, on or off, in list order.
func (v View) Sharing(c Channel) (out []Status) {
	for _, s := range v.Channels {
		if s.App != "" && s.ID != "" && s.place() == c.place() && s.BotKey() != c.BotKey() {
			out = append(out, s)
		}
	}
	return out
}

// merge is app's channels: those of its older settings no entry of listed replaces, then its entries.
func merge(was, listed []Status, app string) (mine []Status) {
	for _, o := range was {
		i := slices.IndexFunc(listed, func(s Status) bool { return s.Err == "" && s.Key() == o.Key() })
		if i < 0 {
			mine = append(mine, o)
			continue
		}
		listed[i].wasNotify, listed[i].wasChat = o.wasNotify, o.wasChat
	}
	for _, s := range listed {
		if s.App == app {
			mine = append(mine, s)
		}
	}
	return mine
}
