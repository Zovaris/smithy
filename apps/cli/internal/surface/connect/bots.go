package connect

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"
)

var botNameRe = lazyre.Lazy(`^[a-z0-9][a-z0-9_-]{0,31}$`)

const botNameWant = "a bot's name is up to 32 lowercase letters, digits, - and _"

// BotKey names a bot of app: the bare app for its default bot, else app:bot. It starts the state
// key of the bot's channels and is the name of its token in smithy auth.
func BotKey(app, bot string) string {
	if bot == "" || bot == DefaultBot {
		return app
	}
	return app + ":" + bot
}

// socketKey is where smithy auth keeps a Slack bot's app-level token.
func socketKey(bot string) string { return BotKey("slack_app", bot) }

// BotStatus is a bot connection: one with a stored token, or one a channel names.
type BotStatus struct {
	App, Name string
	Err       string // why it is off
	Stored    bool   // its token is in the key store (the default bot's may come from an env var)
	Channels  int

	tok, socket string
}

func (b BotStatus) Key() string { return BotKey(b.App, b.Name) }

// secret reads a bot's token. Only a default bot's may come from an env var, which agents.Scrub
// keeps from every agent; a named bot's is in the key store alone.
func secret(app, bot string) (string, error) {
	svc := BotKey(app, bot)
	if svc != app {
		return auth.FromFile(svc)
	}
	tok, _, err := auth.Get(svc)
	return tok, err
}

// checkToken returns a pasted or stored token of app as the connector sends it.
func checkToken(app, tok string) (string, error) {
	tok = strings.TrimSpace(tok)
	switch app {
	case "telegram":
		if !botTokenRe.MatchString(tok) {
			return "", errors.New("the stored token is not a bot token")
		}
	case "discord":
		if tok = strings.TrimPrefix(tok, "Bot "); !discordRe.MatchString(tok) {
			return "", errors.New("the stored token is not a bot token")
		}
	case "slack":
		if !slackBotRe.MatchString(tok) {
			return "", errors.New("the stored slack token is not a bot token (xoxb-)")
		}
	}
	return tok, nil
}

// token is a bot's token (and Slack's app-level one), from smithy auth only, never from config.
// "" with no error is a bot with none.
func token(app, bot string) (tok, socket string, err error) {
	if tok, err = secret(app, bot); err != nil || tok == "" {
		return "", "", err
	}
	if tok, err = checkToken(app, tok); err != nil || app != "slack" {
		return tok, "", err
	}
	if socket, err = secret("slack_app", bot); err != nil {
		return "", "", err
	}
	if socket == "" {
		err = fmt.Errorf("no app-level token for Socket Mode (smithy auth set %s)", socketKey(bot))
	} else if !slackAppRe.MatchString(socket) {
		err = errors.New("the stored slack_app token is not an app-level token (xapp-)")
	}
	return tok, socket, err
}

// storedBots are the bot names with a token in the key store, by app.
func storedBots() (map[string][]string, error) {
	names, err := auth.Names()
	out := map[string][]string{}
	for _, svc := range names {
		app, bot, _ := strings.Cut(svc, ":")
		if bot = cmp.Or(bot, DefaultBot); slices.Contains(Apps, app) && botNameRe.MatchString(bot) {
			out[app] = append(out[app], bot)
		}
	}
	return out, err
}

// readBots are app's bots, those stored and those chs name, the default one first. A bot that cannot
// run turns off its own channels in chs and no other's. The error is a stored default token that no
// channel uses.
func readBots(app string, stored []string, chs []Status) (out []BotStatus, err error) {
	names := slices.Clone(stored)
	used := map[string]int{}
	for _, s := range chs {
		if s.Bot != "" && botNameRe.MatchString(s.Bot) {
			names = append(names, s.Bot)
			used[s.Bot]++
		}
	}
	if tok, e := secret(app, DefaultBot); tok != "" || e != nil && len(chs) == 0 {
		names = append(names, DefaultBot)
	}
	slices.SortFunc(names, func(a, b string) int {
		if (a == DefaultBot) != (b == DefaultBot) {
			return map[bool]int{true: -1, false: 1}[a == DefaultBot]
		}
		return cmp.Compare(a, b)
	})
	first := map[string]string{}
	for _, name := range slices.Compact(names) {
		b := BotStatus{App: app, Name: name, Stored: slices.Contains(stored, name), Channels: used[name]}
		tok, socket, terr := token(app, name)
		switch {
		case terr != nil:
			b.Err = terr.Error()
		case tok == "":
			b.Err = "no bot token (smithy auth set " + b.Key() + ")"
		case first[tok] != "":
			b.Err = "it has the same token as the bot " + first[tok] + ", and a token answers only one connection"
		default:
			first[tok] = name
			b.tok, b.socket = tok, socket
			if name == DefaultBot && len(chs) == 0 && app != "slack" {
				err = errors.New(app + ": a token is stored but no channel is set (connect.channels, or connect." + app + ".notify)")
			}
		}
		if b.Err != "" && name == DefaultBot && len(chs) == 0 && app != "slack" {
			err = errors.New(app + ": " + b.Err)
		}
		out = append(out, b)
		for i := range chs {
			if chs[i].Err == "" && chs[i].Bot == name {
				chs[i].Err = b.Err
			}
		}
	}
	return out, err
}

// FromConfig builds a Room for every channel that can run, one Bot per token; the error says why
// the others are off.
func FromConfig() ([]Connector, error) { return Build(nil) }

// Build is FromConfig on top of the connectors that run now: a bot whose token and channels are the
// same keeps its connection (the same Bot and Rooms). Settings that cannot be read change nothing.
func Build(prev []Connector) ([]Connector, error) {
	v := Read()
	if v.Broken && prev != nil {
		return prev, v.Err
	}
	errs := []error{v.Err}
	seen := map[string]bool{}
	chs := map[string][]Channel{}
	for _, s := range v.Channels {
		if s.Err == "" {
			chs[s.BotKey()] = append(chs[s.BotKey()], s.Channel)
			continue
		}
		where := s.App
		if slices.Contains(Apps, s.App) {
			where += ": "
		} else {
			where = ""
		}
		if k := s.BotKey() + s.Err; !seen[k] {
			seen[k] = true
			errs = append(errs, errors.New(where+s.Name+": "+s.Err))
		}
	}
	var cs []Connector
	for _, st := range v.Bots {
		if len(chs[st.Key()]) == 0 {
			continue
		}
		b := newBot(st, chs[st.Key()])
		for _, c := range prev {
			if r, ok := c.(*Room); ok && sameBot(r.Bot, b) {
				b = r.Bot
				break
			}
		}
		for _, c := range chs[st.Key()] {
			cs = append(cs, &Room{Channel: c, Bot: b})
		}
	}
	return inOrder(cs, v.Channels, prev), errors.Join(errs...)
}

// inOrder puts the rooms in the order of the list, which says who answers in a shared place, and
// keeps the room of prev that is the same one.
func inOrder(cs []Connector, list []Status, prev []Connector) []Connector {
	at := func(c Connector) int {
		return slices.IndexFunc(list, func(s Status) bool { return s.Err == "" && s.Key() == c.Name() })
	}
	slices.SortStableFunc(cs, func(a, b Connector) int { return cmp.Compare(at(a), at(b)) })
	for i, c := range cs {
		for _, p := range prev {
			if r, ok := p.(*Room); ok && r.Bot == c.(*Room).Bot && reflect.DeepEqual(r.Channel, c.(*Room).Channel) {
				cs[i] = p
			}
		}
	}
	return cs
}

func newBot(st BotStatus, chs []Channel) Bot {
	switch st.App {
	case "telegram":
		f := "telegram.offset"
		if st.Name != DefaultBot {
			f = "telegram-" + st.Name + ".offset"
		}
		return &Telegram{Token: st.tok, Channels: chs, OffsetFile: filepath.Join(layout.Home(), f)}
	case "slack":
		return &Slack{Token: st.tok, AppToken: st.socket, Channels: chs}
	}
	return &Discord{Token: st.tok, Channels: chs}
}

// sameBot reports two connections that would do the same: one token, one set of channels.
func sameBot(a, b Bot) bool {
	switch x := a.(type) {
	case *Telegram:
		y, ok := b.(*Telegram)
		return ok && x.Token == y.Token && x.OffsetFile == y.OffsetFile && reflect.DeepEqual(x.Channels, y.Channels)
	case *Slack:
		y, ok := b.(*Slack)
		return ok && x.Token == y.Token && x.AppToken == y.AppToken && reflect.DeepEqual(x.Channels, y.Channels)
	case *Discord:
		y, ok := b.(*Discord)
		return ok && x.Token == y.Token && reflect.DeepEqual(x.Channels, y.Channels)
	}
	return false
}
