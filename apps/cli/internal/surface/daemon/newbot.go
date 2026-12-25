package daemon

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/work/proof"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// This file is the tool bot: a session lists the bots, asks one of them something, or proposes a new one with
// the channel it answers in. Only a person's press creates either.

const (
	createBot = "Create it"
	leaveBot  = "Leave it"
)

// Bot is the MCP tool bot.
func (sv *Server) Bot(_ context.Context, key string, q api.BotReq) (string, error) {
	s, err := sv.chatSession(key)
	switch {
	case err != nil:
		return "", err
	case q.Action == "list":
		return sv.botLines(), nil
	case q.Action == "ask":
		return sv.askBot(s, q)
	case q.Action != "propose":
		return "", fmt.Errorf("%w: action must be list, ask or propose", errBadRequest)
	case sv.alone(s):
		return "", fmt.Errorf("%w: no person is in this conversation to propose a bot to", errBusDenied)
	}
	m := api.NewBot{Name: q.Name, Dir: s.Dir, Channel: q.Channel, New: q.NewChannel, Text: bots.File([][2]string{{"about", q.About}, {"model", q.Model},
		{"effort", q.Effort}, {"skills", q.Skills}, {"autonomy", q.Autonomy}, {"face", q.Face}}, q.Instructions)}
	b, err := sv.newBot(m)
	if err == nil {
		m, err = botPlace(m, s.Channel, q.App)
	}
	if err != nil {
		return "", fmt.Errorf("%w: %v", errBadRequest, err)
	}
	h := make([]byte, 6)
	_, _ = rand.Read(h)
	err = sv.askDecision(Decision{ID: "bot:" + m.Name + "/" + hex.EncodeToString(h), Question: botQuestion(m, b), Options: []string{createBot, leaveBot}, Session: s.ID, Makes: &m})
	return "Asked with a button in this conversation. The bot exists only once a person presses it.", err
}

// newBot is the bot m would create, or why it cannot be.
func (sv *Server) newBot(m api.NewBot) (bots.Bot, error) {
	b, err := bots.Check(m.Name, m.Text)
	if err != nil {
		return b, err
	}
	if slices.Contains(bots.Names(), m.Name) {
		return b, errors.New("there is a bot " + m.Name + " already; use another name")
	}
	if why := proof.Secret(m.Text + "\n" + m.New); why != "" {
		return b, fmt.Errorf("it looks like it carries a secret (%s); leave that out", why)
	}
	agent := b.Model.Agent
	if agent == "" {
		agent, _, _, _ = sv.botDefaults()
	}
	return b, cmp.Or(ValidAgent(agent), ValidEffort(agent, b.Effort))
}

// botPlace is m with the keys of its channels, found from the names a session gave: the channel there is, or
// the one to make a new one beside, which is the conversation's own (from) unless app is another.
func botPlace(m api.NewBot, from, app string) (api.NewBot, error) {
	switch {
	case m.Channel != "" && m.New != "":
		return m, errors.New("give channel or new_channel, not both")
	case m.Channel != "":
		c, err := freeChannel(m.Channel)
		m.Channel = c.Key()
		return m, err
	case m.New == "":
		return m, nil
	}
	near, err := connect.Find(from)
	if app = cmp.Or(strings.ToLower(app), near.App); app == "" {
		return m, errors.New("say on which app: " + strings.Join(connect.Apps, ", "))
	}
	chs := connect.Read().Channels
	if err != nil || near.App != app {
		i := slices.IndexFunc(chs, func(c connect.Status) bool {
			return c.App == app && c.Mode == connect.ModeChat && c.Err == ""
		})
		if i < 0 {
			return m, fmt.Errorf("smithy has no chat channel on %s to make another beside; a person adds the first one in Settings", cmp.Or(connect.AppName(app), app))
		}
		near = chs[i].Channel
	}
	m.Near, m.New = near.Key(), connect.ChannelName(app, m.New)
	if m.New == "" {
		return m, errors.New("the new channel needs a name with letters or digits")
	}
	if slices.ContainsFunc(chs, func(c connect.Status) bool { return strings.EqualFold(c.Name, m.New) }) {
		return m, errors.New("smithy has a channel " + m.New + " already: give it as channel, or use another name")
	}
	return m, nil
}

// freeChannel is the chat channel s when no other bot than the default one answers there.
func freeChannel(s string) (connect.Channel, error) {
	c, err := connect.Find(s)
	if err == nil && cmp.Or(c.As, bots.Main) != bots.Main {
		err = fmt.Errorf("the bot %s answers in %s already, and a channel has one bot", c.As, c.Name)
	}
	return c, err
}

// maxBotLines is how many lines of its instructions a new bot is shown with.
const maxBotLines = 6

// botQuestion is what a person reads before the yes: what the bot is for, where it answers, whether it merges
// by itself, and how its instructions begin.
func botQuestion(m api.NewBot, b bots.Bot) string {
	q := "Create the bot " + m.Name + "?\n" + line1(b.About, 200) + "\n"
	switch {
	case m.New != "":
		near, _ := connect.Find(m.Near)
		kind := "channel"
		if near.App == "telegram" {
			kind = "topic"
		}
		q += "It answers in a new " + kind + " on " + connect.AppName(near.App) + ", " + m.New + "."
	case m.Channel != "":
		c, _ := connect.Find(m.Channel)
		q += "It answers in the channel " + line1(c.Name, 80) + " on " + connect.AppName(c.App) + ", where " + bots.Main + " does now."
	default:
		q += "It gets no chat channel."
	}
	if merges(b) {
		q += "\nIt merges what it builds by itself, once the checks pass."
	} else {
		q += "\nIt asks before each merge."
	}
	if b.Model.Agent != "" {
		q += " It runs on " + b.Model.String() + "."
	}
	ls := strings.Split(b.Instructions, "\n")
	said := text.Clip(strings.Join(ls[:min(len(ls), maxBotLines)], "\n"), 500)
	if len(ls) > maxBotLines && !strings.HasSuffix(said, "…") {
		said += "…"
	}
	return q + "\nIts instructions:\n" + said
}

// answerBot carries out a person's answer to a proposed bot and says in the conversation what came of it.
func (sv *Server) answerBot(d Decision, o Outcome) {
	if d.Makes == nil || o.Answer != createBot {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	said := sv.createBot(ctx, *d.Makes, o.By)
	sv.mu.Lock()
	defer sv.mu.Unlock()
	sv.tellChatLocked(d.Session, said)
}

// createBot writes the bot and gives it its channel. A bot whose channel fails stays, without one.
func (sv *Server) createBot(ctx context.Context, m api.NewBot, by string) string {
	b, err := sv.newBot(m)
	if err == nil {
		err = bots.Save(m.Name, m.Text)
	}
	if err != nil {
		return "The bot " + m.Name + " was not created: " + line1(err.Error(), 400) + "."
	}
	said := "The bot " + m.Name + " is ready"
	if m.Channel == "" && m.New == "" {
		return said + ". It has no channel: talk with it under Bots in the web app, or give it one in Settings."
	}
	return sv.giveChannel(ctx, said, m, b.About, by)
}

// giveChannel gives the bot of m its channel and says after said how that went.
func (sv *Server) giveChannel(ctx context.Context, said string, m api.NewBot, about, by string) string {
	where, note, err := sv.placeBot(ctx, m, about, by)
	if err != nil {
		return said + ", but without a channel: " + line1(err.Error(), 400) + ". Once that is fixed, give it one in Settings."
	}
	if !sv.applyChannels() {
		note += " It starts to answer there once the daemon restarts."
	}
	return said + " and answers in " + where + "." + note
}

// placeBot gives the bot of m its channel, made first when it is a new one, and says where that is and what
// is left for a person to do. by is who pressed the button ("<app>:<user>").
func (sv *Server) placeBot(ctx context.Context, m api.NewBot, about, by string) (where, note string, err error) {
	if m.Channel != "" {
		c, err := freeChannel(m.Channel)
		if err == nil {
			err = connect.Give(m.Channel, m.Name)
		}
		return c.Name + " on " + connect.AppName(c.App), "", err
	}
	near, err := connect.Find(m.Near)
	if err != nil {
		return "", "", err
	}
	if sv.Chat == nil {
		return "", "", errors.New("this daemon serves no chat channels")
	}
	app, who, _ := strings.Cut(by, ":")
	if app != near.App {
		who = ""
	}
	id, err := sv.Chat.hub.NewChannel(ctx, near.Key(), m.New, about, cmp.Or(who, strings.Join(near.Users, ",")))
	if id == "" {
		return "", "", err
	}
	if err != nil {
		note = " You were not let in there, so join it yourself: " + line1(err.Error(), 300) + "."
	}
	c := connect.Channel{Name: m.New, App: near.App, Bot: near.Bot, ID: id, Mode: connect.ModeChat, Project: cmp.Or(m.Dir, near.Project), Users: slices.Clone(near.Users), As: m.Name}
	if who != "" && !slices.Contains(c.Users, who) {
		c.Users = append(c.Users, who)
	}
	if len(c.Users) == 0 {
		note += " Nobody is heard there yet: say who in Settings."
	}
	if _, _, err = connect.Save(connect.Read().Rev, connect.Target{At: -1}, c); err != nil {
		return "", "", fmt.Errorf("%s was made on %s, but smithy could not add it: %w", m.New, connect.AppName(near.App), err)
	}
	return m.New + " on " + connect.AppName(near.App), note, nil
}

// botLines lists the bots for a session, each with its channels and routines.
func (sv *Server) botLines() string {
	var out []string
	for _, b := range sv.botList(new(http.Request), nil).Bots {
		l := "- " + b.Name + ": " + cmp.Or(b.About, "says nothing about itself")
		if b.Error != "" {
			l += " It is off: " + line1(b.Error, 200) + "."
		}
		var chs, runs []string
		for _, c := range b.Channels {
			chs = append(chs, c.Name+" ("+connect.AppName(c.App)+")")
		}
		for _, t := range b.Routines {
			on := "off"
			if t.Enabled {
				on = "on"
			}
			runs = append(runs, t.Name+" ("+t.Every+", "+on+")")
		}
		out = append(out, l+" Channels: "+cmp.Or(strings.Join(chs, ", "), "none")+". Routines: "+cmp.Or(strings.Join(runs, ", "), "none")+".")
	}
	return strings.Join(out, "\n")
}
