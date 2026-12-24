package mcp

import (
	"context"
	"errors"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// RoutineTool lets a bot do something again and again: a schedule or an event that starts it, and posts what it
// says in the channel. A person turns each one on with a button, unless the bot works in auto mode.
func RoutineTool(connect func() (Chat, error)) Tool {
	return Tool{Name: "routine", Description: "Your routines in this channel: things you do at set times or each time something happens in the repository, each run in a thread of its own. Use it when the person asks for something regular, and offer it when the same thing keeps being asked. add writes one (or changes the one of that name) and on turns a stopped one on: a person presses a button to start it, or it starts at once when you work in auto mode. off stops one at once. list shows them. Ask for the person's time zone when you do not know it. Tell them what it returned.",
		Schema: Object(map[string]any{"action": Str("add, on, off or list"),
			"name":   Str("short name in lowercase letters, digits and -; for add, on and off"),
			"prompt": Str("add: what to do each time, complete in itself: that run does not know this conversation. Say when there is nothing worth telling"),
			"cron":   Str("add: five fields, minute hour day month weekday, in the time zone of tz; at most every 15 minutes. Leave it out with event"),
			"event":  Str("add, instead of cron: pr_opened, pr_red (the checks of a pull request failed), issue_labeled (with label) or dependabot_alert. Looked at every 15 minutes; the run gets the addresses of what is new"),
			"label":  Str("add with event issue_labeled: the label"),
			"tz":     Str("add: the person's time zone, such as America/Bogota")}, "action"),
		Call: func(ctx context.Context, a Args) (string, error) {
			var q api.RoutineReq
			var err error
			if q.Action, err = a.Line("action", 10, true); err != nil {
				return "", err
			}
			add := q.Action == "add"
			for _, f := range []struct {
				to   *string
				name string
				max  int
				need bool
			}{{&q.Name, "name", 40, q.Action != "list"}, {&q.Cron, "cron", 100, false}, {&q.TZ, "tz", 60, false}, {&q.Event, "event", 30, false}, {&q.Label, "label", 50, false}} {
				if *f.to, err = a.Line(f.name, f.max, f.need); err != nil {
					return "", err
				}
			}
			if add && (q.Cron == "") == (q.Event == "") {
				return "", errors.New("add needs cron, or event instead of it")
			}
			if q.Cron != "" && q.TZ == "" {
				return "", errors.New("cron needs tz, the person's time zone")
			}
			if q.Prompt, err = a.String("prompt", 4000, add); err != nil {
				return "", err
			}
			c, err := connect()
			if err != nil {
				return "", errors.New("routine needs smithy daemon running (" + err.Error() + ")")
			}
			return c.Routine(ctx, q)
		}}
}
