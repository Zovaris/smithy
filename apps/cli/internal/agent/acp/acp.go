// Package acp drives one prompt turn of an Agent Client Protocol agent (JSON-RPC 2.0, one message
// per line on the agent's stdin and stdout) and maps what it reports to smithy's terms: answer
// text, tool calls, usage and permission requests. The client offers no file system or terminal
// capability, so the agent uses its own tools and every request for ours is refused.
package acp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

// ProtocolVersion is the ACP major version this client speaks.
const ProtocolVersion = 1

// Session is one run: the agent's working directory and the prompt text.
type Session struct {
	Cwd        string
	Prompt     string
	MCPServers []MCPServer
	Resume     string // the agent's own session to continue; "" opens a new one
	Model      string // the model the session runs; "" leaves the agent's own
}

type MCPServer struct {
	Name    string
	Command string
	Args    []string
	Env     map[string]string
	URL     string
}

// Tool is a tool call the agent reported or updated (title and kind carried over from the first report).
type Tool struct {
	ID, Title, Kind, Status string
}

// Option is one answer a permission request offers (kind: allow_once, allow_always, reject_once, reject_always).
type Option struct {
	ID   string `json:"optionId"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// Permission is the agent asking to run a tool call.
type Permission struct {
	Tool    string
	Title   string
	Options []Option
	Kind    string   // the tool kind (read, edit, execute, fetch, ...), "" when the agent never said
	Command string   // rawInput.command of an execute tool, joined when it came as a list
	Paths   []string // the tool's locations and rawInput file paths
}

// Sink receives what the agent reports. Permit returns the chosen option id, "" to cancel.
type Sink interface {
	Text(string)
	Tool(Tool)
	Permit(Permission) string
}

// Result is how the turn ended and the usage the agent reported (HasUsage false when none).
type Result struct {
	SessionID  string
	StopReason string
	Usage      usage.Usage
	HasUsage   bool
}

// ErrLost is a session to continue that the agent does not have, or cannot open again. Nothing was sent.
var ErrLost = errors.New("acp: the session to continue is not there")

// Choose picks the one-time option of the wanted kind (allow or reject), else the lasting one,
// else "" (cancel): a run never grants more than it was asked for.
func Choose(opts []Option, allow bool) string {
	want := "reject"
	if allow {
		want = "allow"
	}
	for _, k := range []string{want + "_once", want + "_always"} {
		for _, o := range opts {
			if o.Kind == k {
				return o.ID
			}
		}
	}
	return ""
}

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type client struct {
	in      *bufio.Scanner
	out     io.Writer
	next    int
	sink    Sink
	tools   map[string]Tool
	res     Result
	httpMCP bool
	replay  bool // a session is being loaded: what the agent reports was already told
}

// Run initializes the agent, opens a session in s.Cwd with its MCP servers, sends s.Prompt and
// returns when the prompt turn ends. from is the agent's stdout, to its stdin.
func Run(from io.Reader, to io.Writer, s Session, sink Sink) (Result, error) {
	c := newClient(from, to, sink)
	var sess struct {
		SessionID     string         `json:"sessionId"`
		ConfigOptions []configOption `json:"configOptions"`
		Models        *struct {
			Current string `json:"currentModelId"`
		} `json:"models"`
	}
	if err := c.open(s.Cwd, s.Resume, s.MCPServers, &sess); err != nil {
		return c.res, err
	}
	if s.Resume != "" {
		sess.SessionID = s.Resume
	}
	if sess.SessionID == "" {
		return c.res, errors.New("acp: session/new returned no sessionId")
	}
	c.res.SessionID = sess.SessionID
	if s.Model != "" {
		var err error
		if i := slices.IndexFunc(sess.ConfigOptions, isModelOption); i >= 0 {
			if o := sess.ConfigOptions[i]; o.CurrentValue != s.Model {
				err = c.call("session/set_config_option", map[string]any{"sessionId": sess.SessionID, "configId": o.ID, "value": s.Model}, nil)
			}
		} else if sess.Models == nil || sess.Models.Current != s.Model {
			err = c.call("session/set_model", map[string]any{"sessionId": sess.SessionID, "modelId": s.Model}, nil)
		}
		if err != nil {
			return c.res, fmt.Errorf("acp: set model %s: %w", s.Model, err)
		}
	}
	var done struct {
		StopReason string `json:"stopReason"`
		Usage      *struct {
			Input      int64 `json:"inputTokens"`
			Output     int64 `json:"outputTokens"`
			CacheRead  int64 `json:"cachedReadTokens"`
			CacheWrite int64 `json:"cachedWriteTokens"`
		} `json:"usage"`
	}
	err := c.call("session/prompt", map[string]any{
		"sessionId": sess.SessionID,
		"prompt":    []map[string]string{{"type": "text", "text": s.Prompt}},
	}, &done)
	if err != nil {
		return c.res, err
	}
	c.res.StopReason = done.StopReason
	if u := done.Usage; u != nil {
		c.res.HasUsage = true
		c.res.Usage.Input, c.res.Usage.Output, c.res.Usage.CacheRead, c.res.Usage.CacheWrite = u.Input, u.Output, u.CacheRead, u.CacheWrite
	}
	return c.res, nil
}

func newClient(from io.Reader, to io.Writer, sink Sink) *client {
	in := bufio.NewScanner(from)
	in.Buffer(make([]byte, 64<<10), 16<<20)
	return &client{in: in, out: to, sink: sink, tools: map[string]Tool{}}
}

// open initializes the agent and opens a session in cwd with the supported MCP servers, or the
// earlier one resume names; sess gets the answer.
func (c *client) open(cwd, resume string, servers []MCPServer, sess any) error {
	var init struct {
		ProtocolVersion   int `json:"protocolVersion"`
		AgentCapabilities struct {
			LoadSession         bool `json:"loadSession"`
			SessionCapabilities struct {
				Resume json.RawMessage `json:"resume"`
			} `json:"sessionCapabilities"`
			MCPCapabilities struct {
				HTTP bool `json:"http"`
			} `json:"mcpCapabilities"`
		} `json:"agentCapabilities"`
	}
	err := c.call("initialize", map[string]any{
		"protocolVersion":    ProtocolVersion,
		"clientCapabilities": map[string]any{"fs": map[string]bool{"readTextFile": false, "writeTextFile": false}, "terminal": false},
		"clientInfo":         map[string]string{"name": "smithy"},
	}, &init)
	if err != nil {
		return err
	}
	if init.ProtocolVersion != ProtocolVersion {
		return fmt.Errorf("acp: agent speaks protocol version %d, smithy speaks %d", init.ProtocolVersion, ProtocolVersion)
	}
	c.httpMCP = init.AgentCapabilities.MCPCapabilities.HTTP
	mcp, err := c.mcpServers(servers)
	if err != nil {
		return err
	}
	if resume == "" {
		return c.call("session/new", map[string]any{"cwd": cwd, "mcpServers": mcp}, sess)
	}
	method := "session/load"
	if r := init.AgentCapabilities.SessionCapabilities.Resume; len(r) > 0 && string(r) != "null" && string(r) != "false" {
		method = "session/resume" // the same without the replay
	} else if !init.AgentCapabilities.LoadSession {
		return ErrLost
	}
	c.replay = true
	defer func() { c.replay = false }()
	if err := c.call(method, map[string]any{"sessionId": resume, "cwd": cwd, "mcpServers": mcp}, sess); err != nil {
		return fmt.Errorf("%w: %v", ErrLost, err)
	}
	return nil
}

func (c *client) mcpServers(servers []MCPServer) ([]any, error) {
	out := make([]any, 0, len(servers))
	for _, s := range servers {
		if s.URL != "" {
			if c.httpMCP {
				out = append(out, map[string]any{"type": "http", "name": s.Name, "url": s.URL, "headers": []any{}})
				continue
			}
			if s.Command == "" {
				continue
			}
		}
		if s.Command == "" {
			return nil, fmt.Errorf("acp: MCP server %q has no supported transport", s.Name)
		}
		args := s.Args
		if args == nil {
			args = []string{}
		}
		type variable struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		}
		env := make([]variable, 0, len(s.Env))
		for name, value := range s.Env {
			env = append(env, variable{Name: name, Value: value})
		}
		slices.SortFunc(env, func(a, b variable) int {
			return strings.Compare(a.Name, b.Name)
		})
		out = append(out, map[string]any{"name": s.Name, "command": s.Command, "args": args, "env": env})
	}
	return out, nil
}

func (c *client) send(m message) error {
	m.JSONRPC = "2.0"
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	_, err = c.out.Write(append(b, '\n'))
	return err
}

// call sends one request and serves the agent's notifications and requests until its answer.
func (c *client) call(method string, params, result any) error {
	c.next++
	id := json.RawMessage(fmt.Sprint(c.next))
	p, err := json.Marshal(params)
	if err != nil {
		return err
	}
	if err := c.send(message{ID: id, Method: method, Params: p}); err != nil {
		return fmt.Errorf("acp: %s: %w", method, err)
	}
	for c.in.Scan() {
		var m message
		if json.Unmarshal(c.in.Bytes(), &m) != nil {
			continue
		}
		switch {
		case m.Method != "" && len(m.ID) > 0:
			if err := c.request(m); err != nil {
				return err
			}
		case m.Method != "":
			c.notify(m)
		case string(m.ID) == string(id):
			if m.Error != nil {
				return fmt.Errorf("acp: %s: %s (%d)", method, m.Error.Message, m.Error.Code)
			}
			if result != nil && len(m.Result) > 0 {
				return json.Unmarshal(m.Result, result)
			}
			return nil
		}
	}
	if err := c.in.Err(); err != nil {
		return fmt.Errorf("acp: %s: %w", method, err)
	}
	return fmt.Errorf("acp: %s: agent closed its output before answering", method)
}

// request answers what the agent asks of the client: permissions through the sink, the rest refused.
func (c *client) request(m message) error {
	if m.Method != "session/request_permission" {
		return c.send(message{ID: m.ID, Error: &struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}{-32601, "method not supported by smithy: " + m.Method}})
	}
	var p struct {
		ToolCall struct {
			ID        string          `json:"toolCallId"`
			Title     string          `json:"title"`
			Kind      string          `json:"kind"`
			RawInput  json.RawMessage `json:"rawInput"`
			Locations []struct {
				Path string `json:"path"`
			} `json:"locations"`
		} `json:"toolCall"`
		Options []Option `json:"options"`
	}
	_ = json.Unmarshal(m.Params, &p)
	title := p.ToolCall.Title
	if title == "" {
		title = c.tools[p.ToolCall.ID].Title
	}
	perm := Permission{Tool: p.ToolCall.ID, Title: title, Options: p.Options, Kind: p.ToolCall.Kind}
	if perm.Kind == "" {
		perm.Kind = c.tools[p.ToolCall.ID].Kind
	}
	for _, l := range p.ToolCall.Locations {
		if l.Path != "" {
			perm.Paths = append(perm.Paths, l.Path)
		}
	}
	var raw map[string]any
	_ = json.Unmarshal(p.ToolCall.RawInput, &raw)
	switch v := raw["command"].(type) {
	case string:
		perm.Command = v
	case []any:
		var parts []string
		for _, x := range v {
			if s, ok := x.(string); ok {
				parts = append(parts, s)
			}
		}
		perm.Command = strings.Join(parts, " ")
	}
	for _, k := range []string{"file_path", "filePath", "path", "abs_path"} {
		if v, ok := raw[k].(string); ok && v != "" {
			perm.Paths = append(perm.Paths, v)
		}
	}
	outcome := map[string]string{"outcome": "cancelled"}
	if id := c.sink.Permit(perm); id != "" {
		outcome = map[string]string{"outcome": "selected", "optionId": id}
	}
	r, _ := json.Marshal(map[string]any{"outcome": outcome})
	return c.send(message{ID: m.ID, Result: r})
}

// notify maps a session/update: message text to the sink, tool calls merged by id, cost in USD.
// Thoughts, plans and other updates are not part of the answer and are dropped.
func (c *client) notify(m message) {
	if m.Method != "session/update" {
		return
	}
	var p struct {
		Update struct {
			Kind    string `json:"sessionUpdate"`
			Content struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			ToolCallID string `json:"toolCallId"`
			Title      string `json:"title"`
			ToolKind   string `json:"kind"`
			Status     string `json:"status"`
			Cost       *struct {
				Amount   float64 `json:"amount"`
				Currency string  `json:"currency"`
			} `json:"cost"`
		} `json:"update"`
	}
	if json.Unmarshal(m.Params, &p) != nil {
		return
	}
	u := p.Update
	if c.replay && u.Kind != "usage_update" {
		return
	}
	switch u.Kind {
	case "agent_message_chunk":
		if u.Content.Type == "text" {
			c.sink.Text(u.Content.Text)
		}
	case "tool_call", "tool_call_update":
		t := c.tools[u.ToolCallID]
		t.ID = u.ToolCallID
		for dst, v := range map[*string]string{&t.Title: u.Title, &t.Kind: u.ToolKind, &t.Status: u.Status} {
			if v != "" {
				*dst = v
			}
		}
		c.tools[t.ID] = t
		c.sink.Tool(t)
	case "usage_update":
		if u.Cost != nil && strings.EqualFold(u.Cost.Currency, "USD") {
			v := u.Cost.Amount
			c.res.Usage.CostUSD = &v
			c.res.HasUsage = true
		}
	}
}
