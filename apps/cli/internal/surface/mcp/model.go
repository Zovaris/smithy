package mcp

import (
	"context"
	"errors"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// Modeler sets the model a person named in the chat of one daemon session (the key it holds).
type Modeler interface {
	Model(ctx context.Context, q api.ModelReq) (string, error)
}

// ModelTool lets a chat session pass on which model a person wants. The daemon finds it among the models
// of this machine and asks the person where that needs a yes.
func ModelTool(connect func() (Modeler, error)) Tool {
	return Tool{Name: "model", Description: "Set which model does the work, only when the person names one in the chat. Pass their own words; smithy finds the model on this machine and returns the closest ones when it is not clear: then ask the person, never pick one yourself. " +
		"scope conversation: this chat goes on with it. idea: it builds the idea of this thread (\"build this with …\"). default: new chats and builds use it from now on. When the scope is not clear, ask. Then tell the person what it returned.",
		Schema: Object(map[string]any{"agent": Str("the agent or provider they named, such as OpenCode or OpenRouter; leave out when they named none"),
			"model": Str("the model as they named it, such as Opus 5.6; empty for the agent's own default"), "effort": Str("the effort they named, such as low or max"),
			"scope": Str("conversation, idea or default")}, "model", "scope"),
		Call: func(ctx context.Context, a Args) (string, error) {
			var q api.ModelReq
			for _, f := range []struct {
				name string
				to   *string
				must bool
			}{{"agent", &q.Agent, false}, {"model", &q.Model, false}, {"effort", &q.Effort, false}, {"scope", &q.Scope, true}} {
				v, err := a.Line(f.name, 120, f.must)
				if err != nil {
					return "", err
				}
				*f.to = v
			}
			m, err := connect()
			if err != nil {
				return "", errors.New("model needs smithy daemon running (" + err.Error() + ")")
			}
			return m.Model(ctx, q)
		}}
}
