//go:build harness

package chat

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/internal/agents"
	"github.com/Zovaris/smithy/internal/api"
	"github.com/Zovaris/smithy/internal/tui/kit"
)

type mcpSettingsAPI interface {
	MCPSettings(context.Context) (api.MCPState, error)
	ChangeMCP(context.Context, api.MCPChange) (api.MCPState, error)
}

type mcpPanel struct {
	servers bool
	sel     int
	request int
	busy    bool
	state   api.MCPState
	note    string
}

type mcpSettingsMsg struct {
	request int
	state   api.MCPState
	err     error
}

func (m chatView) mcpCommand(servers bool, arg string) (chatView, tea.Cmd) {
	if _, ok := m.cfg.(mcpSettingsAPI); !ok {
		m.status("MCP settings are unavailable")
		return m, nil
	}
	var change api.MCPChange
	if arg != "" {
		args := agents.SplitArgs(arg)
		switch {
		case servers && len(args) >= 3 && args[0] == "add":
			change = api.MCPChange{Kind: "server", Action: "add", Name: args[1], Argv: args[2:]}
			if strings.Contains(args[2], "://") {
				change.URL, change.Argv = args[2], args[3:]
			}
		case servers && len(args) == 2 && args[0] == "remove":
			change = api.MCPChange{Kind: "server", Action: "remove", Name: args[1]}
		default:
			m.status("Use /tools, /mcps, /mcps add NAME COMMAND [ARGS] or HTTPS_URL, or /mcps remove NAME")
			return m, nil
		}
	}
	m.overlay = overlayMCP
	m.mcp = mcpPanel{servers: servers, request: m.mcp.request}
	cmd := m.loadMCP(change)
	return m, cmd
}

func (m *chatView) loadMCP(change api.MCPChange) tea.Cmd {
	client, ok := m.cfg.(mcpSettingsAPI)
	if !ok {
		return nil
	}
	m.mcp.request++
	m.mcp.busy = true
	m.mcp.note = ""
	id := m.mcp.request
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		var msg mcpSettingsMsg
		msg.request = id
		if change.Action == "" {
			msg.state, msg.err = client.MCPSettings(ctx)
		} else {
			msg.state, msg.err = client.ChangeMCP(ctx, change)
		}
		return msg
	}
}

func (m mcpPanel) entries() []api.MCPEntry {
	if m.servers {
		return m.state.Servers
	}
	return m.state.Tools
}

func (m chatView) mcpKey(k string) (chatView, tea.Cmd) {
	entries := m.mcp.entries()
	switch k {
	case "esc":
		m.overlay = overlayNone
	case "up":
		m.mcp.sel = wrapStep(m.mcp.sel, -1, len(entries))
	case "down":
		m.mcp.sel = wrapStep(m.mcp.sel, 1, len(entries))
	case "enter", "space":
		if !m.mcp.busy && m.mcp.sel < len(entries) {
			row := entries[m.mcp.sel]
			kind := "tool"
			if m.mcp.servers {
				kind = "server"
			}
			cmd := m.loadMCP(api.MCPChange{Kind: kind, Name: row.Name, Action: "enable", Enabled: !row.Enabled})
			return m, cmd
		}
	case "a", "x":
		if m.mcp.servers && !m.mcp.busy {
			line := "/mcps add "
			if k == "x" {
				if m.mcp.sel >= len(entries) {
					return m, nil
				}
				line = "/mcps remove " + entries[m.mcp.sel].Name
			}
			m.overlay = overlayNone
			m.setFocus(-1)
			m.input.SetValue(line)
			m.input.CursorEnd()
		}
	case "ctrl+r":
		if !m.mcp.busy {
			cmd := m.loadMCP(api.MCPChange{})
			return m, cmd
		}
	}
	return m, nil
}

func (m chatView) mcpBox(screen []string, w, h int) []string {
	bw, bh := m.boxSize(w, h)
	t := m.th
	title := "Smithy tools"
	var rows []boxItem
	foot := "  " + keyHints(t, "↑↓", "move", "enter", "toggle", "ctrl+r", "refresh", "esc", "close")
	if m.mcp.servers {
		title = "External MCP servers · Codex and Claude Code"
		foot = "  " + keyHints(t, "↑↓", "move", "enter", "toggle", "a", "add", "x", "remove", "esc", "close")
	}
	for _, entry := range m.mcp.entries() {
		state := "off"
		if entry.Enabled {
			state = "on"
		}
		rows = append(rows, boxItem{label: entry.Name, hint: entry.Transport, key: state})
	}
	switch {
	case m.mcp.note != "":
		rows = append(rows, boxItem{label: kit.Clean(m.mcp.note), static: true})
	case m.mcp.busy:
		rows = append(rows, boxItem{label: "Loading…", static: true})
	case m.mcp.servers && len(rows) == 0:
		rows = append(rows, boxItem{label: "No external servers configured", static: true})
	}
	return m.overBox(screen, m.floatBox(bw, bh, title, "", rows, m.mcp.sel, foot), w)
}
