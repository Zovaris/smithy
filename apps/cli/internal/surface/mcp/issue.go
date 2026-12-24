package mcp

import (
	"context"
	"errors"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// Chat is what the daemon does for a bot in a chat thread, in one daemon session (the key it holds).
type Chat interface {
	Model(ctx context.Context, q api.ModelReq) (string, error)
	Merge(ctx context.Context, q api.MergeReq) (string, error)
	Issue(ctx context.Context, q api.IssueReq) (string, error)
	Routine(ctx context.Context, q api.RoutineReq) (string, error)
	Wake(ctx context.Context, q api.WakeReq) (string, error)
	Bot(ctx context.Context, q api.BotReq) (string, error)
}

// ChatTools are the tools only the session of a chat thread has.
func ChatTools(connect func() (Chat, error)) []Tool {
	return []Tool{ModelTool(connect), MergeTool(connect), IssueTool(connect), RoutineTool(connect), WakeTool(connect), BotTool(connect)}
}

// IssueTool lets a bot file work in the project's tracker without holding its key.
func IssueTool(connect func() (Chat, error)) Tool {
	return Tool{Name: "issue", Description: "Create an issue in this project's tracker (Linear, or smithy's board when Linear is not set up), when the person wants something written down instead of built now. It waits there until a person approves it. Returns its id, its link and how to approve it: pass that on. Look for one about the same thing first.",
		Schema: Object(map[string]any{"title": Str("what will be different once it is done, in one line"),
			"body": Str("markdown: what to do, why, and how to tell that it is done")}, "title", "body"),
		Call: func(ctx context.Context, a Args) (string, error) {
			var q api.IssueReq
			var err error
			if q.Title, err = a.Line("title", 200, true); err != nil {
				return "", err
			}
			if q.Body, err = a.String("body", 20000, true); err != nil {
				return "", err
			}
			c, err := connect()
			if err != nil {
				return "", errors.New("issue needs smithy daemon running (" + err.Error() + ")")
			}
			return c.Issue(ctx, q)
		}}
}
