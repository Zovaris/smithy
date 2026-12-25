package mcp

import (
	"context"
	"errors"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// BotTool lets a bot ask another one, or propose a new one, which a person creates with a button.
func BotTool(connect func() (Chat, error)) Tool {
	return Tool{Name: "bot", Description: "The bots here: each has a name, instructions of its own, and maybe a chat channel where it answers. list shows them with their channels and routines. ask sends one of them a question or a piece of work when it is the one for it: it works in a conversation of its own, which the person can open, and its answer comes back to you here as a message. When the person writes @name, ask that bot; with several names, ask each and tell what all of them said. propose asks the person, with a button in this conversation, whether to create a new one: nothing exists until they press it. Tell them what it returned.",
		Schema: Object(map[string]any{"action": Str("list, ask or propose"),
			"text":         Str("ask: what you want from it, complete in itself: it does not know this conversation"),
			"name":         Str("ask: the bot. propose: up to 32 lowercase letters, digits, - and _"),
			"about":        Str("propose: what it is for, in one line"),
			"instructions": Str("propose: markdown telling it what it does, how, and what it leaves alone. Complete in itself: it does not know this conversation"),
			"autonomy":     Str("propose, optional: auto merges what it builds by itself, manual asks each time. Unset, it follows smithy's setting"),
			"model":        Str("propose, optional: <agent>:<model>, only when the person named one"),
			"effort":       Str("propose, optional: only when the person named one"),
			"skills":       Str("propose, optional: names of skills it works with, separated by commas"),
			"face":         Str("propose, optional: its face in the web app, as shape-color-hair-eyes-mouth-extra (round-iris-none-dots-smile-none), only when the person described one; a wrong part is answered with the ones there are. Unset, it gets a face no other bot has"),
			"channel":      Str("propose, optional: the channel it answers in, one that list shows under smithy"),
			"new_channel":  Str("propose, optional: the name of a channel to make for it, instead of channel"),
			"app":          Str("propose, with new_channel: discord, slack or telegram, where it is a topic of the group. Unset, the app of this conversation")}, "action"),
		Call: func(ctx context.Context, a Args) (string, error) {
			var q api.BotReq
			var err error
			if q.Action, err = a.Line("action", 10, true); err != nil {
				return "", err
			}
			add := q.Action == "propose"
			if q.Text, err = a.String("text", 8000, q.Action == "ask"); err != nil {
				return "", err
			}
			for _, f := range []struct {
				to   *string
				name string
				max  int
				need bool
			}{{&q.Name, "name", 40, q.Action != "list"}, {&q.About, "about", 200, add}, {&q.Autonomy, "autonomy", 10, false}, {&q.Model, "model", 200, false},
				{&q.Effort, "effort", 20, false}, {&q.Skills, "skills", 1000, false}, {&q.Face, "face", 80, false},
				{&q.Channel, "channel", 200, false}, {&q.NewChannel, "new_channel", 80, false}, {&q.App, "app", 20, false}} {
				if *f.to, err = a.Line(f.name, f.max, f.need); err != nil {
					return "", err
				}
			}
			if q.Instructions, err = a.String("instructions", bots.MaxInstructions, add); err != nil {
				return "", err
			}
			c, err := connect()
			if err != nil {
				return "", errors.New("bot needs smithy daemon running (" + err.Error() + ")")
			}
			return c.Bot(ctx, q)
		}}
}
