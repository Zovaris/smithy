package daemon

import (
	"bytes"
	"encoding/json"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

func codexTurnUpdate(line []byte) (*usage.Usage, string) {
	var event struct {
		Type    string `json:"type"`
		Message string `json:"message"`
		Error   struct {
			Message string `json:"message"`
		} `json:"error"`
		Usage *struct {
			Input  int64  `json:"input_tokens"`
			Cached *int64 `json:"cached_input_tokens"`
			Output int64  `json:"output_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(line, &event) != nil {
		return nil, ""
	}
	switch event.Type {
	case "turn.completed":
		if u := event.Usage; u != nil {
			result := &usage.Usage{Input: u.Input, Output: u.Output}
			if u.Cached != nil && *u.Cached >= 0 && *u.Cached <= u.Input {
				result.Input -= *u.Cached
				result.CacheRead = *u.Cached
				result.CacheReadKnown = true
			}
			return result, ""
		}
	case "turn.failed":
		return nil, event.Error.Message
	case "error":
		return nil, event.Message
	}
	return nil, ""
}

// codexStarted reports a turn.started event. codex's events carry no times and its answer comes
// whole at the end, so the daemon times a turn by when it reads turn.started and turn.completed.
func codexStarted(line []byte) bool {
	var ev struct {
		Type string `json:"type"`
	}
	return bytes.Contains(line, []byte(`"turn.started"`)) && json.Unmarshal(line, &ev) == nil && ev.Type == "turn.started"
}

// codexGen is a turn's time in milliseconds from turn.started to turn.completed as read; 0 when
// turn.started was not seen. The log is read every 250ms, so it is that close.
func codexGen(start, end time.Time) int64 {
	if start.IsZero() || end.Before(start) {
		return 0
	}
	return end.Sub(start).Milliseconds()
}
