//go:build harness

package api

import (
	"context"
	"net/url"
)

type MCPEntry struct {
	Name      string `json:"name"`
	Transport string `json:"transport,omitempty"`
	Enabled   bool   `json:"enabled"`
}

type MCPState struct {
	Tools    []MCPEntry `json:"tools"`
	AllTools bool       `json:"allTools,omitempty"`
	Servers  []MCPEntry `json:"servers"`
}

type MCPChange struct {
	Kind    string   `json:"kind"`
	Action  string   `json:"action"`
	Name    string   `json:"name"`
	Argv    []string `json:"argv,omitempty"`
	Tools   []string `json:"tools"`
	URL     string   `json:"url,omitempty"`
	Enabled bool     `json:"enabled"`
}

func (c *Client) MCPSettings(ctx context.Context) (MCPState, error) {
	var out MCPState
	err := c.call(ctx, "GET", "/v1/mcp", nil, &out)
	return out, err
}

func (c *Client) ChangeMCP(ctx context.Context, change MCPChange) (MCPState, error) {
	var out MCPState
	err := c.call(ctx, "PUT", "/v1/mcp", change, &out)
	return out, err
}

func (c *Client) ExternalMCPTools(ctx context.Context, name string) (MCPState, error) {
	var out MCPState
	err := c.call(ctx, "GET", "/v1/mcp/"+url.PathEscape(name)+"/tools", nil, &out)
	return out, err
}
