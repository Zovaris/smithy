package acp

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"testing"
)

// resumeAgent replays an old answer when it loads a session, then answers the prompt.
func resumeAgent(t *testing.T, caps map[string]any, refuse bool) ([]string, *sink, Result, error) {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	got := make(chan []string, 1)
	go func() {
		defer outW.Close()
		var seen []string
		defer func() { got <- seen }()
		write := func(m map[string]any) {
			m["jsonrpc"] = "2.0"
			b, _ := json.Marshal(m)
			_, _ = outW.Write(append(b, '\n'))
		}
		say := func(s string) {
			write(map[string]any{"method": "session/update", "params": map[string]any{"sessionId": "old", "update": map[string]any{
				"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": s}}}})
		}
		scan := bufio.NewScanner(inR)
		for scan.Scan() {
			var m map[string]any
			_ = json.Unmarshal(scan.Bytes(), &m)
			method, _ := m["method"].(string)
			seen = append(seen, method)
			switch method {
			case "initialize":
				write(map[string]any{"id": m["id"], "result": map[string]any{"protocolVersion": 1, "agentCapabilities": caps}})
			case "session/load", "session/resume":
				if refuse {
					write(map[string]any{"id": m["id"], "error": map[string]any{"code": -32002, "message": "not found"}})
					continue
				}
				say("an old answer")
				write(map[string]any{"id": m["id"], "result": nil})
			case "session/prompt":
				if p := m["params"].(map[string]any); p["sessionId"] != "old" {
					t.Errorf("prompt went to %v", p["sessionId"])
				}
				say("new")
				write(map[string]any{"id": m["id"], "result": map[string]any{"stopReason": "end_turn"}})
				return
			}
		}
	}()
	s := &sink{}
	res, err := Run(outR, inW, Session{Cwd: "/w", Prompt: "p", Resume: "old"}, s)
	_ = inW.Close()
	return <-got, s, res, err
}

func TestRunContinuesASession(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		caps map[string]any
		want string
	}{
		"load":              {map[string]any{"loadSession": true}, "session/load"},
		"resume over load":  {map[string]any{"loadSession": true, "sessionCapabilities": map[string]any{"resume": map[string]any{}}}, "session/resume"},
		"resume alone":      {map[string]any{"sessionCapabilities": map[string]any{"resume": map[string]any{}}}, "session/resume"},
		"resume that is no": {map[string]any{"loadSession": true, "sessionCapabilities": map[string]any{"resume": nil}}, "session/load"},
	} {
		seen, s, res, err := resumeAgent(t, c.caps, false)
		if err != nil || res.SessionID != "old" || !slices.Equal(seen, []string{"initialize", c.want, "session/prompt"}) {
			t.Errorf("%s: seen %v, res %+v, err %v", name, seen, res, err)
		}
		if got := s.text.String(); got != "new" {
			t.Errorf("%s: the replayed answer was told again: %q", name, got)
		}
	}
}

func TestRunSaysTheSessionIsLost(t *testing.T) {
	t.Parallel()
	for name, caps := range map[string]map[string]any{"cannot": {}, "refused": {"loadSession": true}} {
		seen, _, _, err := resumeAgent(t, caps, true)
		if !errors.Is(err, ErrLost) || slices.Contains(seen, "session/prompt") || slices.Contains(seen, "session/new") {
			t.Errorf("%s: seen %v, err %v", name, seen, err)
		}
	}
}
