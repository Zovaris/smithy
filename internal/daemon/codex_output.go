//go:build harness

package daemon

import (
	"encoding/json"

	"github.com/Zovaris/smithy/internal/usage"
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
