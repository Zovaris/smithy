package mcp

import (
	"context"
	"errors"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// WakeTool lets a bot come back to the conversation by itself, once, at a time or when a pull request moves.
func WakeTool(connect func() (Chat, error)) Tool {
	return Tool{Name: "wake", Description: "Come back to this conversation by yourself, once, instead of waiting in your turn or leaving it to the person: to merge when the checks end, to answer a review, to see whether something worked, to pick up what they said they would do later. set takes minutes or at, or pr to come back as soon as its checks end or somebody reviews, comments, merges or closes it (then the time is the latest; three days when you give none). You get your note back in this same conversation, so you still know all of it. For something that happens again and again use routine. cancel drops one by its id, list shows them. Tell the person when you come back.",
		Schema: Object(map[string]any{"action": Str("set, cancel or list"),
			"note":    Str("set: what to do then, in one or two sentences"),
			"minutes": Int("set: in how many minutes, 15 or more"),
			"at":      Str("set: a time with its offset instead of minutes, such as 2026-12-24T09:00:00-05:00"),
			"pr":      Str("set: the full address of a pull request to watch"),
			"id":      Str("cancel: the id that list shows")}, "action"),
		Call: func(ctx context.Context, a Args) (string, error) {
			var q api.WakeReq
			var err error
			if q.Action, err = a.Line("action", 10, true); err != nil {
				return "", err
			}
			set := q.Action == "set"
			for _, f := range []struct {
				to   *string
				name string
				max  int
				need bool
			}{{&q.Note, "note", 500, set}, {&q.At, "at", 40, false}, {&q.PR, "pr", 300, false}, {&q.ID, "id", 20, q.Action == "cancel"}} {
				if *f.to, err = a.Line(f.name, f.max, f.need); err != nil {
					return "", err
				}
			}
			if q.Minutes, err = a.Int("minutes", 0, 60*24*60, 0); err != nil {
				return "", err
			}
			c, err := connect()
			if err != nil {
				return "", errors.New("wake needs smithy daemon running (" + err.Error() + ")")
			}
			return c.Wake(ctx, q)
		}}
}
