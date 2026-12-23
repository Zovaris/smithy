package connect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"
)

// What a message in a channel does. Every mode sends the notes its kinds name; a reply in a thread
// smithy opened and an answer to a decision count in all of them.
const (
	ModeNotify = "notify" // starts nothing
	ModeChat   = "chat"   // starts a session in a thread of its own
	ModeIdeas  = "ideas"  // goes to Intake, which plans it and asks before it adds anything
)

// Which messages may start something: every one, or only those tagged #smithy, smithy: or with a
// mention of the bot.
const (
	TriggerAll = "all"
	TriggerTag = "tag"
)

// DefaultBot is an app's one bot, the token under the app's own name in smithy auth.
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

	// From is the old setting the channel was read from ("" for an entry of connect.channels).
	From string `json:"-"`
	// alerts: it gets notes about work it did not start. commands: idea: and /server work in it.
	alerts, commands bool
	// wasNotify and wasChat mark the places connect.<app>.notify and .chat name: state written
	// under the app's name belongs to them.
	wasNotify, wasChat bool
}

// Key is what the hub's state files the channel under: its place, so a rename keeps the threads.
func (c Channel) Key() string {
	if c.Bot == "" || c.Bot == DefaultBot {
		return c.App + "/" + c.ID
	}
	return c.App + ":" + c.Bot + "/" + c.ID
}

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
// a folder here, and a saved server would not get its prompt.
func (c Channel) pinned() bool { return c.Project != "" || c.Prompt != "" }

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

// Status is a configured channel and why it is off ("" when it can run).
type Status struct {
	Channel
	Err string
}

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
	c.Prompt = strings.TrimSpace(c.Prompt)
	shape, known := idShape[c.App]
	switch {
	case c.Name == "":
		return errors.New("name is missing")
	case !known:
		return fmt.Errorf("app must be one of %s", strings.Join(Apps, ", "))
	case c.Bot != "" && c.Bot != DefaultBot:
		return fmt.Errorf("bot %q: only one bot per app works for now; leave bot out", c.Bot)
	case !shape.ok(c.ID):
		return fmt.Errorf("channel must be %s", shape.want)
	}
	c.Bot = DefaultBot
	switch c.Mode {
	case ModeNotify:
		if c.Trigger != "" || c.Project != "" || c.Prompt != "" {
			return errors.New("a notify channel only sends: trigger, project and prompt are for chat and ideas")
		}
	case ModeChat, ModeIdeas:
		if c.Trigger == "" {
			c.Trigger = map[string]string{ModeChat: TriggerAll, ModeIdeas: TriggerTag}[c.Mode]
		}
		if c.Trigger != TriggerAll && c.Trigger != TriggerTag {
			return errors.New("trigger must be all or tag")
		}
		if c.Mode == ModeIdeas && c.Prompt != "" {
			return errors.New("prompt is for chat channels")
		}
	default:
		return errors.New("mode must be notify, chat or ideas")
	}
	if rest, ok := strings.CutPrefix(c.Project, "~/"); ok {
		if h, err := os.UserHomeDir(); err == nil {
			c.Project = filepath.Join(h, rest)
		}
	}
	if c.Project != "" && !filepath.IsAbs(c.Project) {
		return errors.New("project must be a full folder path")
	}
	if utf8.RuneCountInString(c.Prompt) > MaxPrompt {
		return fmt.Errorf("prompt is over %d characters", MaxPrompt)
	}
	c.alerts, c.commands = c.Mode == ModeNotify || len(c.Kinds) > 0, c.Mode != ModeNotify
	return nil
}

// parseChannels reads a connect.channels value. A bad entry comes back with its Err set, so one
// mistake turns off one channel; the error is a value that is no list at all.
func parseChannels(raw string) ([]Status, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil, fmt.Errorf("%s must be a JSON list of channels", config.ChannelsKey)
	}
	var out []Status
	names, keys := map[string]bool{}, map[string]string{}
	for i, it := range items {
		var s Status
		d := json.NewDecoder(strings.NewReader(string(it)))
		d.DisallowUnknownFields()
		err := d.Decode(&s.Channel)
		if err != nil {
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
				err = errors.New("another channel has this name")
			case other != "":
				err = fmt.Errorf("the same place as %q", other)
			default:
				names[low], keys[s.Key()] = true, s.Name
			}
		}
		if err != nil {
			s.Err = err.Error()
		}
		out = append(out, s)
	}
	return out, nil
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

// old is app's channels from the settings that came before connect.channels: a notifications
// channel and a chat channel, or one that is both.
func old(app string) ([]Status, error) {
	key := oldKey[app]
	var err error
	get := func(k string) string {
		v, e := config.UserGet(k, "")
		if e != nil {
			err = e
		}
		return strings.TrimSpace(v)
	}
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
	if err != nil || notify == "" && chat == "" {
		return nil, err
	}
	base := Channel{App: app, Bot: DefaultBot, Users: users}
	mk := func(name, id, mode, from, bad string) Status {
		c := base
		c.Name, c.ID, c.Mode, c.From = app+" "+name, id, mode, from
		s := Status{Channel: c}
		if !idShape[app].ok(id) {
			s.Err = bad + " must be " + idShape[app].want
		}
		return s
	}
	var out []Status
	if notify != "" && notify != chat {
		s := mk("notifications", notify, ModeNotify, from, "connect."+app+".notify (or "+key+")")
		s.alerts, s.commands, s.wasNotify = true, app == "telegram", true
		out = append(out, s)
	}
	if chat != "" {
		s := mk("chat", chat, ModeChat, "connect."+app+".chat", "connect."+app+".chat")
		s.Trigger, s.commands, s.wasChat = TriggerAll, true, true
		s.alerts = notify == "" || notify == chat
		s.wasNotify = s.alerts
		out = append(out, s)
	}
	return out, nil
}

var oldKey = map[string]string{"telegram": "notify.telegram.chat", "slack": "connect.slack.channel", "discord": "connect.discord.channel"}

// List is every channel in the user's own settings (a repo's are never read), those of the older
// connect.<app>.* settings first, each with why it is off. An entry of connect.channels replaces an
// older setting that names the same place. The error is what belongs to no channel.
func List() ([]Status, error) {
	var errs []error
	raw, err := config.UserGet(config.ChannelsKey, "")
	if err != nil {
		return nil, err
	}
	listed, err := parseChannels(raw)
	errs = append(errs, err)
	var out []Status
	for _, app := range Apps {
		was, err := old(app)
		errs = append(errs, err)
		var mine []Status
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
		_, _, terr := token(app, len(mine) > 0)
		if terr != nil && len(mine) == 0 {
			errs = append(errs, terr)
		}
		for i := range mine {
			if mine[i].Err == "" && terr != nil {
				mine[i].Err = strings.TrimPrefix(terr.Error(), app+": ")
			}
		}
		out = append(out, mine...)
	}
	for _, s := range listed {
		if !slices.Contains(Apps, s.App) {
			out = append(out, s)
		}
	}
	return out, errors.Join(errs...)
}
