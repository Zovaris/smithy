package agents

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

// fakeACP is the ACP agent the tests run (the test binary with SMITHY_TEST_FAKE_ACP=1): it streams
// an answer, asks one permission, reports usage, ends the turn and then waits on stdin as a real
// ACP server does, until smithy closes it.
func fakeACP() {
	in := bufio.NewScanner(os.Stdin)
	send := func(v any) {
		b, _ := json.Marshal(v)
		os.Stdout.Write(append(b, '\n'))
	}
	update := func(u map[string]any) {
		send(map[string]any{"jsonrpc": "2.0", "method": "session/update", "params": map[string]any{"sessionId": "s", "update": u}})
	}
	os.Stderr.WriteString("fake agent starting\n")
	for in.Scan() {
		var m map[string]any
		json.Unmarshal(in.Bytes(), &m)
		switch m["method"] {
		case "initialize":
			send(map[string]any{"jsonrpc": "2.0", "id": m["id"], "result": map[string]any{"protocolVersion": 1}})
		case "session/new":
			if path := os.Getenv("SMITHY_TEST_CAPTURE_ACP_SESSION"); path != "" {
				b, _ := json.Marshal(m["params"])
				_ = os.WriteFile(path, b, 0o600)
			}
			send(map[string]any{"jsonrpc": "2.0", "id": m["id"], "result": map[string]any{"sessionId": "s"}})
		case "session/prompt":
			text := m["params"].(map[string]any)["prompt"].([]any)[0].(map[string]any)["text"].(string)
			update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "t", "title": "Edit main.go", "kind": "edit", "status": "pending"})
			send(map[string]any{"jsonrpc": "2.0", "id": "p1", "method": "session/request_permission", "params": map[string]any{
				"sessionId": "s", "toolCall": map[string]any{"toolCallId": "t"},
				"options": []any{map[string]any{"optionId": "ok", "kind": "allow_once"}, map[string]any{"optionId": "nope", "kind": "reject_once"}},
			}})
			in.Scan()
			var ans map[string]any
			json.Unmarshal(in.Bytes(), &ans)
			picked := ans["result"].(map[string]any)["outcome"].(map[string]any)["optionId"]
			status := "completed"
			if picked != "ok" {
				status = "failed"
			}
			update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "t", "status": status})
			update(map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": "answer to: " + text}})
			send(map[string]any{"jsonrpc": "2.0", "id": m["id"], "result": map[string]any{"stopReason": "end_turn", "usage": map[string]any{"inputTokens": 11, "outputTokens": 5}}})
		}
	}
}

func TestExplicitACPReceivesSmithyAndFilteredExternalMCP(t *testing.T) {
	old := KitMCP
	t.Cleanup(func() { KitMCP = old })
	exe, _ := os.Executable()
	KitMCP = []string{exe, "mcp"}
	home := t.TempDir()
	cfg := filepath.Join(home, "config.json")
	t.Setenv("HOME", home)
	t.Setenv("SMITHY_CONFIG", cfg)
	t.Setenv("SMITHY_HOME", filepath.Join(home, "smithy"))
	t.Setenv("SMITHY_TEST_FAKE_ACP", "1")
	t.Setenv("AGENT_PROTOCOL", "acp")
	t.Setenv("AGENT_CMD", "'"+exe+"'")
	capture := filepath.Join(home, "session.json")
	t.Setenv("SMITHY_TEST_CAPTURE_ACP_SESSION", capture)
	if err := config.Set(cfg, "kit.mcp", "true"); err != nil {
		t.Fatal(err)
	}
	if err := config.ChangeMCPServer("filtered", "add", config.MCPServer{URL: "https://example.test/mcp", Tools: []string{"selected"}}); err != nil {
		t.Fatal(err)
	}
	if err := config.ChangeMCPServer("filtered", "enable", config.MCPServer{Enabled: true}); err != nil {
		t.Fatal(err)
	}
	prompt := filepath.Join(home, "prompt.md")
	if err := os.WriteFile(prompt, []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if rc := AgentMain([]string{"--timeout", "1", "--log", filepath.Join(home, "run.log"), prompt}); rc != 0 {
		t.Fatalf("AgentMain rc = %d", rc)
	}
	b, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	var params struct {
		MCPServers []map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(b, &params); err != nil {
		t.Fatal(err)
	}
	byName := map[string]map[string]any{}
	for _, server := range params.MCPServers {
		byName[server["name"].(string)] = server
	}
	if got := byName["smithy"]; got["command"] != exe || !reflect.DeepEqual(got["args"], []any{"mcp"}) {
		t.Fatalf("smithy MCP = %#v", got)
	}
	if got := byName["filtered"]; got["url"] != nil || got["command"] != exe || !reflect.DeepEqual(got["args"], []any{"mcp", "--external", "filtered"}) {
		t.Fatalf("filtered HTTPS MCP bypassed the Smithy proxy: %#v", got)
	}
}

func acpRun(t *testing.T, extra ...string) (string, string, int) {
	t.Helper()
	exe, _ := os.Executable()
	t.Setenv("SMITHY_HOME", t.TempDir())
	t.Setenv("SMITHY_TEST_FAKE_ACP", "1")
	t.Setenv("AGENT_PROTOCOL", "acp")
	t.Setenv("AGENT_CMD", "'"+exe+"'")
	dir := t.TempDir()
	p := filepath.Join(dir, "prompt.md")
	os.WriteFile(p, []byte("fix it\n"), 0o644)
	log := filepath.Join(dir, "run.log")
	rc := AgentMain(append(append([]string{"--timeout", "1"}, extra...), "--log", log, p))
	b, _ := os.ReadFile(log)
	return string(b), log, rc
}

func TestAgentDrivesAnACPAgent(t *testing.T) {
	old := addDecision
	addDecision = func(q, choice, why, ref string) error {
		t.Errorf("decision recorded for an allowed tool: %s", q)
		return nil
	}
	t.Cleanup(func() { addDecision = old })
	start := time.Now()
	out, log, rc := acpRun(t)
	if rc != 0 {
		t.Fatalf("rc = %d, log:\n%s", rc, out)
	}
	if !strings.Contains(out, "answer to: fix it") || !strings.Contains(out, "fake agent starting") {
		t.Fatalf("log = %q", out)
	}
	if time.Since(start) > 20*time.Second {
		t.Fatal("smithy waited on the ACP server after the turn ended")
	}
	if u, ok := usage.Read(filepath.Join(filepath.Dir(log), "run.log")); !ok || u.Input != 11 {
		t.Fatalf("sidecar = %+v, %v", u, ok)
	}
	es, _ := events.Read(time.Time{}, 100)
	kinds := map[string]events.Event{}
	for _, e := range es {
		kinds[e.Kind] = e
	}
	if e, ok := kinds["usage"]; !ok || e.Usage.Input != 11 || e.Usage.Output != 5 {
		t.Fatalf("usage event = %+v (events %+v)", e, es)
	}
	if e, ok := kinds["tool"]; !ok || e.Detail != "Edit main.go: completed" {
		t.Fatalf("tool event = %+v", e)
	}
	if e, ok := kinds["permission"]; !ok || !strings.Contains(e.Detail, "Edit main.go") || !strings.Contains(e.Detail, "allowed") {
		t.Fatalf("permission event = %+v", e)
	}
}

func TestAgentReadOnlyACPRejectsAndRecordsTheDecision(t *testing.T) {
	var got []string
	old := addDecision
	addDecision = func(q, choice, why, ref string) error { got = append(got, q+" -> "+choice+" ("+why+")"); return nil }
	t.Cleanup(func() { addDecision = old })
	out, _, rc := acpRun(t, "--readonly")
	if rc != 0 {
		t.Fatalf("rc = %d, log:\n%s", rc, out)
	}
	if len(got) != 1 || !strings.Contains(got[0], "Edit main.go") || !strings.Contains(got[0], "rejected") {
		t.Fatalf("decisions = %v", got)
	}
	es, _ := events.Read(time.Time{}, 100)
	for _, e := range es {
		if e.Kind == "tool" && e.Detail != "Edit main.go: failed" {
			t.Fatalf("tool event = %+v", e)
		}
	}
}

func TestACPProtocolErrorStopsTheChild(t *testing.T) {
	old := acpGrace
	acpGrace = 100 * time.Millisecond
	t.Cleanup(func() { acpGrace = old })
	exe, _ := os.Executable()
	t.Setenv("SMITHY_HOME", t.TempDir())
	t.Setenv("SMITHY_TEST_FAKE_ACP", "broken")
	t.Setenv("AGENT_PROTOCOL", "acp")
	t.Setenv("AGENT_CMD", "'"+exe+"'")
	dir := t.TempDir()
	p := filepath.Join(dir, "prompt.md")
	os.WriteFile(p, []byte("fix it\n"), 0o644)
	start := time.Now()
	rc := AgentMain([]string{"--timeout", "1", "--log", filepath.Join(dir, "run.log"), p})
	if rc == 0 {
		t.Fatal("protocol error reported success")
	}
	if time.Since(start) > 20*time.Second {
		t.Fatal("the child kept running after the protocol error")
	}
}

func TestBuildACP(t *testing.T) {
	t.Parallel()
	acp := env(map[string]string{"AGENT_PROTOCOL": "acp"})
	cases := []struct {
		cli  string
		o    Options
		want []string
	}{
		{"agy", Options{Model: "m", ReadOnly: true}, []string{"agy", "acp"}},
		{"copilot", Options{Model: "m"}, []string{"copilot", "--acp"}},
		{"grok", Options{}, []string{"grok", "agent", "stdio"}},
		{"opencode", Options{}, []string{"opencode", "acp"}},
	}
	for _, c := range cases {
		s, err := Build(c.cli, c.o, "P", nil, "", acp)
		if err != nil || !reflect.DeepEqual(s.Argv, c.want) || !s.ACP || s.PromptStdin || s.Model != c.o.Model {
			t.Errorf("Build(%s) = %+v, %v; want %q over ACP with model %q", c.cli, s, err, c.want, c.o.Model)
		}
	}
	if _, err := Build("codex", Options{}, "P", nil, "", acp); err == nil || !strings.Contains(err.Error(), "ACP") {
		t.Fatalf("codex over ACP: err = %v", err)
	}
	s, _ := Build("custom", Options{}, "", nil, "", env(map[string]string{"AGENT_PROTOCOL": "acp", "AGENT_CMD": "x"}))
	if !s.ACP || s.PromptStdin {
		t.Fatalf("custom over ACP = %+v", s)
	}
	if _, err := Build("agy", Options{}, "P", nil, "", env(map[string]string{"AGENT_PROTOCOL": "grpc"})); err == nil {
		t.Fatal("unknown protocol accepted")
	}
}
