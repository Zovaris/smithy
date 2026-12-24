package mcp

import (
	"context"
	"errors"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// Merger merges a pull request for one daemon session (the key it holds), or asks the person.
type Merger interface {
	Merge(ctx context.Context, q api.MergeReq) (string, error)
}

// MergeTool is how a bot merges what it built. The daemon checks the pull request and decides, by the
// bot's autonomy, whether to merge it or to ask; the session only says it is ready.
func MergeTool(connect func() (Merger, error)) Tool {
	return Tool{Name: "merge", Description: "Merge a pull request you made here, once it is ready. smithy checks it first: with a failed or unfinished check it does not merge and says so. Then it merges it, or posts a button for the person, as this bot is set up. Tell the person what it returned.",
		Schema: Object(map[string]any{"pr": Str("the pull request's full address"),
			"checked": Str("what you ran on it and what came out, in a sentence or two; say it when something was not tested")}, "pr", "checked"),
		Call: func(ctx context.Context, a Args) (string, error) {
			var q api.MergeReq
			var err error
			if q.PR, err = a.Line("pr", 300, true); err != nil {
				return "", err
			}
			if q.Checked, err = a.Line("checked", 600, true); err != nil {
				return "", err
			}
			m, err := connect()
			if err != nil {
				return "", errors.New("merge needs smithy daemon running (" + err.Error() + ")")
			}
			return m.Merge(ctx, q)
		}}
}
