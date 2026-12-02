//go:build harness

package daemon

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/Zovaris/smithy/internal/store"
	"github.com/Zovaris/smithy/internal/usage"
)

var codexLogHeader = regexp.MustCompile(`(?m)^OpenAI Codex v[0-9][^\n]*\n-{8}\nworkdir: `)
var codexLogFooter = regexp.MustCompile(`(?m)^tokens used\n[0-9,]+\n`)

func codexLegacyReply(text string) string {
	header := codexLogHeader.FindStringIndex(text)
	if header == nil {
		return text
	}
	footers := codexLogFooter.FindAllStringIndex(text[header[1]:], -1)
	if len(footers) == 0 {
		return ""
	}
	return strings.TrimSpace(text[header[1]+footers[len(footers)-1][1]:])
}

func (sv *Server) cleanCodexEvent(e *store.Event) bool {
	if e.Kind != KindSessionText && e.Kind != KindSessionMessage {
		return true
	}
	sv.mu.Lock()
	l := sv.sessions[e.Session]
	codex := l != nil && l.s.Agent == "codex"
	sv.mu.Unlock()
	if !codex {
		return true
	}
	if e.Kind == KindSessionText {
		return false
	}
	var fields map[string]string
	if json.Unmarshal(e.Data, &fields) == nil && fields["role"] == "agent" {
		clean := codexLegacyReply(fields["text"])
		if clean != fields["text"] {
			fields["text"] = clean
			e.Data, _ = json.Marshal(fields)
		}
	}
	return true
}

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
