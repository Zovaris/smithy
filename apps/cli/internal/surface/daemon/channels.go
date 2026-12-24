package daemon

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// ChatRun keeps the running chat hub on the channels and bots the settings name, so a change counts
// without a restart: threads and sessions stay, and a bot nothing changed for keeps its connection.
type ChatRun struct {
	hub  *connect.Hub
	own  []connect.Connector // the daemon's own (inbox, push), always on
	kick chan struct{}
}

// NewChatRun is the ChatRun of hub, whose Conns are the configured channels and then own.
func NewChatRun(hub *connect.Hub, own []connect.Connector) *ChatRun {
	return &ChatRun{hub: hub, own: own, kick: make(chan struct{}, 1)}
}

// Watch applies the settings every time they change, however they were edited, until ctx ends.
func (c *ChatRun) Watch(ctx context.Context, every time.Duration) {
	cur := slices.Clone(c.hub.Conns[:len(c.hub.Conns)-len(c.own)])
	was := ""
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-c.kick:
		}
		next, err := connect.Build(cur)
		if msg := errText(err); msg != was {
			if was = msg; msg != "" && c.hub.Log != nil {
				c.hub.Log("chat channels: " + msg)
			}
		}
		if !slices.Equal(next, cur) {
			cur = next
			c.hub.Reload(append(slices.Clone(next), c.own...))
		}
	}
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return text.Clean(err.Error())
}

// applyChannels makes a saved change count now. False: nothing runs here that could take it.
func (sv *Server) applyChannels() bool {
	if sv.Chat == nil {
		return false
	}
	select {
	case sv.Chat.kick <- struct{}{}:
	default: // one is waiting already, and it will read the newest settings
	}
	return true
}

var chatApps = []api.ChatApp{
	{Name: "telegram", Label: "Telegram",
		Channel: "Open the group at web.telegram.org: its id is the number after # in the address, minus sign included (-100…). The group needs Topics on and the bot as an admin that can manage topics. For one topic of it, add / and the number after _ in the topic's address (-100…/77).",
		Users:   "Numbers, not @names: a bot such as @userinfobot (not smithy's) answers a message with the sender's id.",
		Token:   "@BotFather gives it when you make the bot with /newbot, or with /token later."},
	{Name: "slack", Label: "Slack", //nolint:gosec // help text on where a token is, no token
		Channel: "Open the channel, click its name, and copy the Channel ID at the bottom of About (C…). Then /invite the bot there.",
		Users:   "On a person's profile, ⋮ → Copy member ID (U…).",
		Token:   "api.slack.com/apps → your app → OAuth & Permissions → Bot User OAuth Token (xoxb-…).",
		Socket:  "The same app → Basic Information → App-Level Tokens, with connections:write (xapp-…). Socket Mode must be on."},
	{Name: "discord", Label: "Discord", //nolint:gosec // help text on where a token is, no token
		Channel: "Turn on User Settings → Advanced → Developer Mode, then right-click the channel → Copy Channel ID.",
		Users:   "With Developer Mode on, right-click a person → Copy User ID.",
		Token:   "discord.com/developers/applications → your app → Bot → Reset Token. Turn on Message Content Intent on the same page."},
}

// channelList is the chat side of the settings with how each part runs now.
func (sv *Server) channelList(r *http.Request) api.ChannelList {
	v := connect.Read()
	out := api.ChannelList{Channels: []api.Channel{}, Bots: []api.ChatBot{}, Apps: chatApps, Kinds: append(connect.DefaultKinds(), "report"),
		Rev: v.Rev, Editable: r.Header.Get("X-Smithy-Who") == "local", Error: errText(v.Err)}
	for _, s := range v.Channels {
		c := api.Channel{Key: s.Key(), At: s.At, Name: text.Clean(s.Name), App: text.Clean(s.App), Bot: text.Clean(s.Bot), Channel: text.Clean(s.ID),
			Mode: text.Clean(s.Mode), Trigger: text.Clean(s.Trigger), Project: text.Clean(s.Project), Prompt: s.Prompt, As: text.Clean(s.As),
			Users: append([]string{}, s.Users...), Kinds: append([]string{}, s.Kinds...), From: s.From, Error: text.Clean(s.Err),
			Locked: s.Locked, Older: s.Older(), Shared: sharedNote(v, s)}
		if c.Error == "" && sv.Chat != nil {
			c.Error = text.Clean(sv.Chat.hub.Problem(c.Key))
		}
		out.Channels = append(out.Channels, c)
	}
	for _, b := range v.Bots {
		o := api.ChatBot{App: b.App, Name: b.Name, Channels: b.Channels, Stored: b.Stored, Error: text.Clean(b.Err)}
		if o.Error == "" && sv.Chat != nil {
			o.Error = text.Clean(sv.Chat.hub.BotProblem(b.Key()))
		}
		out.Bots = append(out.Bots, o)
	}
	return out
}

// sharedNote says who answers in a place that several bots have a channel in.
func sharedNote(v connect.View, s connect.Status) string {
	with := v.Sharing(s.Channel)
	if len(with) == 0 {
		return ""
	}
	var names []string
	for _, o := range v.Channels { // in list order, s in its place
		if o.Key() == s.Key() || slices.ContainsFunc(with, func(w connect.Status) bool { return w.Key() == o.Key() }) {
			names = append(names, text.Clean(o.Name))
		}
	}
	return "Several bots share this place. A mention picks the bot; any other message goes to the first that takes it: " + strings.Join(names, ", ") + "."
}

// listChannels is GET /v1/connect/channels: the channels and bots of the current config, on or off.
func (sv *Server) listChannels(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, sv.channelList(r))
}

// maxChannelBody holds a channel with the longest prompt, escaped, and a long list of users.
const maxChannelBody = 64 << 10

// refuseChange answers a change that was not made: 409 when the settings moved on, else 400 with
// the field that is wrong.
func refuseChange(w http.ResponseWriter, err error) {
	var fe *connect.FieldError
	switch {
	case errors.Is(err, connect.ErrStale):
		writeJSON(w, 409, api.FieldError{Field: "rev", Msg: err.Error()})
	case errors.As(err, &fe):
		writeJSON(w, 400, api.FieldError{Field: fe.Field, Msg: text.Clean(fe.Msg)})
	default:
		writeJSON(w, 400, map[string]string{"error": text.Clean(err.Error())})
	}
}

func (sv *Server) saved(w http.ResponseWriter, r *http.Request, key string) {
	restart := !sv.applyChannels()
	writeJSON(w, 200, api.ChannelsSaved{Key: key, Restart: restart, List: sv.channelList(r)})
}

// saveChannel is POST /v1/connect/channels. Like the setting it writes, only this machine's token
// may: the list decides who drives agents.
func (sv *Server) saveChannel(w http.ResponseWriter, r *http.Request) {
	if !settingsGuard(w, r) {
		return
	}
	q := api.ChannelEdit{At: -1}
	if !readBodyN(w, r, &q, `{"rev":…,"at":-1,"channel":{…}}`, maxChannelBody) {
		return
	}
	c := q.Channel
	from, to, err := connect.Save(q.Rev, connect.Target{At: q.At, Key: q.Key}, connect.Channel{Name: c.Name, App: c.App, Bot: c.Bot, ID: strings.TrimSpace(c.Channel),
		Mode: c.Mode, Trigger: c.Trigger, Project: c.Project, Users: c.Users, Kinds: c.Kinds, Prompt: c.Prompt, As: c.As})
	if err != nil {
		refuseChange(w, err)
		return
	}
	if sv.Chat != nil && connect.SamePlace(from, to) {
		go sv.Chat.hub.Rekey(from, to) // it waits for a message being sent
	}
	sv.saved(w, r, to)
}

// removeChannel is DELETE /v1/connect/channels.
func (sv *Server) removeChannel(w http.ResponseWriter, r *http.Request) {
	if !settingsGuard(w, r) {
		return
	}
	q := api.ChannelEdit{At: -1}
	if !readBodyN(w, r, &q, `{"rev":…,"at":0,"key":…}`, maxChannelBody) {
		return
	}
	key, err := connect.Remove(q.Rev, connect.Target{At: q.At, Key: q.Key})
	if err != nil {
		refuseChange(w, err)
		return
	}
	sv.saved(w, r, key)
}

// saveBot is PUT /v1/connect/bots/{app}/{bot}: its tokens go to the key store and are never sent back.
func (sv *Server) saveBot(w http.ResponseWriter, r *http.Request) {
	if !settingsGuard(w, r) {
		return
	}
	var q api.BotTokens
	if !readBody(w, r, &q, `{"token":…}`) {
		return
	}
	app, bot := r.PathValue("app"), r.PathValue("bot")
	if err := connect.SaveBot(app, bot, q.Token, q.Socket); err != nil {
		refuseChange(w, err)
		return
	}
	sv.saved(w, r, connect.BotKey(app, bot))
}

// removeBot is DELETE /v1/connect/bots/{app}/{bot}.
func (sv *Server) removeBot(w http.ResponseWriter, r *http.Request) {
	if !settingsGuard(w, r) {
		return
	}
	app, bot := r.PathValue("app"), r.PathValue("bot")
	if _, err := connect.RemoveBot(app, bot); err != nil {
		refuseChange(w, err)
		return
	}
	sv.saved(w, r, connect.BotKey(app, bot))
}
