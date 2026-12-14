package apiloop

import (
	"context"
	"errors"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

const compactAt = 80

func compactPercent(o Options) int {
	if o.CompactPercent > 0 && o.CompactPercent < 100 {
		return o.CompactPercent
	}
	return compactAt
}

const compactPrompt = "Stop using tools. Write a summary of the work so far for yourself to continue from: the goal, what was done (files changed, commands run and their outcomes), what is left, and any facts you still need. Plain text only."

type nopSink struct{}

func (nopSink) Text(string)                       {}
func (nopSink) Tool(ToolCall, ToolResult)         {}
func (nopSink) Permission(ToolCall, bool, string) {}
func (nopSink) Usage(usage.Usage)                 {}

func compact(ctx context.Context, p Provider, req Request, o Options) ([]Message, usage.Usage, error) {
	if len(req.Messages) < 2 {
		return nil, usage.Usage{}, errors.New("nothing to compact")
	}
	msgs := make([]Message, len(req.Messages), len(req.Messages)+1)
	copy(msgs, req.Messages)
	if last := msgs[len(msgs)-1]; last.Role == RoleUser {
		msgs[len(msgs)-1] = Message{Role: RoleUser, Parts: append(append([]Part{}, last.Parts...), Part{Text: compactPrompt})}
	} else {
		msgs = append(msgs, UserText(compactPrompt))
	}
	req.Messages = msgs
	rep, err := stream(ctx, p, req, nopSink{}, o)
	if err != nil {
		return nil, usage.Usage{}, err
	}
	var sum strings.Builder
	for _, part := range rep.Parts {
		sum.WriteString(part.Text)
	}
	if strings.TrimSpace(sum.String()) == "" {
		return nil, rep.Usage, errors.New("empty summary")
	}
	var first strings.Builder
	for _, part := range req.Messages[0].Parts {
		first.WriteString(part.Text)
	}
	text := first.String() + "\n\n[The earlier work was compacted. Summary of it:]\n" + strings.TrimSpace(sum.String()) + "\n\nContinue the task from here."
	return []Message{UserText(text)}, rep.Usage, nil
}
