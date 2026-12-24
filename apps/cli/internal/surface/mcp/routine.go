package mcp

import (
	"context"
	"errors"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// RoutineTool lets a bot do something again and again: a schedule that starts it, and posts what it says in
// the channel. A person turns each one on with a button.
func RoutineTool(connect func() (Chat, error)) Tool {
	return Tool{Name: "routine", Description: "Your routines in this channel: things you do on a schedule, each run in a thread of its own. Use it when the person asks for something to happen regularly or at a set time. add writes one (or changes the one of that name) and on turns a stopped one on: both post a button, and it runs only once a person presses it. off stops one at once. list shows them. Ask for the person's time zone when you do not know it. Tell them what it returned.",
		Schema: Object(map[string]any{"action": Str("add, on, off or list"),
			"name":   Str("short name in lowercase letters, digits and -; for add, on and off"),
			"prompt": Str("add: what to do each time, complete in itself: that run does not know this conversation. Say when there is nothing worth telling"),
			"cron":   Str("add: five fields, minute hour day month weekday, in the time zone of tz; at most every 15 minutes"),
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
			}{{&q.Name, "name", 40, q.Action != "list"}, {&q.Cron, "cron", 100, add}, {&q.TZ, "tz", 60, add}} {
				if *f.to, err = a.Line(f.name, f.max, f.need); err != nil {
					return "", err
				}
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
