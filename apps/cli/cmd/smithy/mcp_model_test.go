package main

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/work/tasktree"
)

// Only the session that answers in a chat thread can name a model: no worker, planner or subagent.
func TestOnlyAChatSessionGetsTheModelTool(t *testing.T) {
	h := t.TempDir()
	base := []string{"HOME=" + h, "SMITHY_HOME=" + h, "SMITHY_EVENTS=off", "PATH=/usr/bin:/bin", "SMITHY_SESSION=s-1", "SMITHY_SESSION_KEY=k"}
	chat := agents.ChatEnv + "=1"
	for _, c := range []struct {
		name string
		env  []string
		args []string
		want bool
	}{
		{"chat session", []string{chat}, nil, true},
		{"other session", nil, nil, false},
		{"planner", []string{chat}, []string{"--readonly"}, false},
		{"worker", []string{chat, "SMITHY_MCP_WORKER=1"}, nil, false},
		{"worker with a card", []string{chat, "SMITHY_MCP_CARD=b/i"}, nil, false},
		{"warden item", []string{chat, agents.WorkerEnv + "=b/i"}, nil, false},
		{"subagent", []string{chat, tasktree.TaskEnv + "=t"}, nil, false},
	} {
		cmd := exec.Command(bin, append([]string{"mcp"}, c.args...)...)
		cmd.Dir, cmd.Env = h, append(append([]string{}, base...), c.env...)
		cmd.Stdin = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}` + "\n" + `{"jsonrpc":"2.0","id":2,"method":"tools/list"}` + "\n")
		out, err := cmd.Output()
		if err != nil || !strings.Contains(string(out), `"name":"search"`) {
			t.Fatalf("%s: %v %s", c.name, err, out)
		}
		if got := strings.Contains(string(out), `"name":"model"`); got != c.want {
			t.Errorf("%s: has the tool model = %v", c.name, got)
		}
	}
}
