package acp

import (
	"bufio"
	"encoding/json"
	"io"
	"testing"
)

// modelAgent answers session/new with newAnswer and records every request it gets.
func modelAgent(t *testing.T, model string, newAnswer map[string]any) []map[string]any {
	t.Helper()
	toAgentR, toAgentW := io.Pipe()
	fromAgentR, fromAgentW := io.Pipe()
	got := make(chan []map[string]any, 1)
	go func() {
		defer fromAgentW.Close()
		var seen []map[string]any
		reply := func(id any, result any) {
			b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
			_, _ = fromAgentW.Write(append(b, '\n'))
		}
		scan := bufio.NewScanner(toAgentR)
		for scan.Scan() {
			var msg map[string]any
			if json.Unmarshal(scan.Bytes(), &msg) != nil {
				continue
			}
			seen = append(seen, msg)
			switch msg["method"] {
			case "initialize":
				reply(msg["id"], map[string]any{"protocolVersion": 1})
			case "session/new":
				reply(msg["id"], newAnswer)
			case "session/set_model", "session/set_config_option":
				reply(msg["id"], map[string]any{})
			case "session/prompt":
				reply(msg["id"], map[string]any{"stopReason": "end_turn"})
				got <- seen
				return
			}
		}
		got <- seen
	}()
	_, err := Run(fromAgentR, toAgentW, Session{Cwd: "/w", Prompt: "p", Model: model}, &sink{})
	_ = toAgentW.Close()
	if err != nil {
		t.Fatal(err)
	}
	return <-got
}

func methods(msgs []map[string]any) []string {
	var out []string
	for _, m := range msgs {
		out = append(out, m["method"].(string))
	}
	return out
}

func TestRunSetsTheModelThroughTheModelConfigOption(t *testing.T) {
	t.Parallel()
	msgs := modelAgent(t, "big", map[string]any{"sessionId": "s1", "configOptions": []any{
		map[string]any{"id": "model-pick", "category": "model", "currentValue": "small"},
	}})
	if got := methods(msgs); len(got) != 4 || got[2] != "session/set_config_option" {
		t.Fatalf("methods %v", got)
	}
	p := msgs[2]["params"].(map[string]any)
	if p["sessionId"] != "s1" || p["configId"] != "model-pick" || p["value"] != "big" {
		t.Fatalf("params %v", p)
	}
}

func TestRunSetsTheModelWithSetModelOnOlderAgents(t *testing.T) {
	t.Parallel()
	msgs := modelAgent(t, "big", map[string]any{"sessionId": "s1", "models": map[string]any{"currentModelId": "small"}})
	if got := methods(msgs); len(got) != 4 || got[2] != "session/set_model" {
		t.Fatalf("methods %v", got)
	}
	if p := msgs[2]["params"].(map[string]any); p["sessionId"] != "s1" || p["modelId"] != "big" {
		t.Fatalf("params %v", p)
	}
}

func TestRunLeavesTheModelAloneWhenNoneOrAlreadyCurrent(t *testing.T) {
	t.Parallel()
	for _, model := range []string{"", "small"} {
		msgs := modelAgent(t, model, map[string]any{"sessionId": "s1", "models": map[string]any{"currentModelId": "small"}})
		if got := methods(msgs); len(got) != 3 {
			t.Fatalf("model %q: methods %v", model, got)
		}
	}
}
