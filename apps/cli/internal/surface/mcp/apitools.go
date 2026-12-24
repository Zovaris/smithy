package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// APITools offers MCP tools to smithy's API loop with the same validation and output caps, without
// the ones the user turned off (mcp.tools.<name>).
type APITools []Tool

func (t APITools) find(name string) (Tool, bool) {
	i := slices.IndexFunc(t, func(x Tool) bool { return x.Name == name })
	if i < 0 || !config.MCPToolAllowed(name) {
		return Tool{}, false
	}
	return t[i], true
}

// Specs lists the tools.
func (t APITools) Specs() []apiloop.ToolSpec {
	out := make([]apiloop.ToolSpec, 0, len(t))
	for _, x := range t {
		if !config.MCPToolAllowed(x.Name) {
			continue
		}
		s, _ := json.Marshal(x.Schema)
		out = append(out, apiloop.ToolSpec{Name: x.Name, Description: x.Description, Schema: s})
	}
	return out
}

// Permit allows every tool in the set: each validates its own input.
func (t APITools) Permit(_ context.Context, c apiloop.ToolCall) (bool, string) {
	if _, ok := t.find(c.Name); !ok {
		return false, "unknown tool " + c.Name
	}
	return true, ""
}

// Call runs c.
func (t APITools) Call(ctx context.Context, c apiloop.ToolCall) (string, error) {
	x, ok := t.find(c.Name)
	if !ok {
		return "", errors.New("unknown tool " + c.Name)
	}
	var a map[string]any
	if len(c.Args) > 0 {
		if err := json.Unmarshal(c.Args, &a); err != nil {
			return "", errors.New("bad arguments: " + err.Error())
		}
	}
	out, isErr := call(ctx, x, a)
	if isErr {
		return "", errors.New(out)
	}
	return out, nil
}
