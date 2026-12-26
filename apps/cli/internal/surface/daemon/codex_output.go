package daemon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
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

// codexTools reports the calls of a codex turn: each item of its JSON log that is one, when it
// starts and when it ends. It holds when each began, as read.
type codexTools map[string]time.Time

type codexItem struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	Status    string          `json:"status"`
	Command   string          `json:"command"`
	Output    string          `json:"aggregated_output"`
	Server    string          `json:"server"`
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments"`
	Query     string          `json:"query"`
	Changes   []struct {
		Path string `json:"path"`
	} `json:"changes"`
	Result struct {
		Content json.RawMessage `json:"content"`
	} `json:"result"`
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
}

// calls is the item as tool calls with the names the transcript groups and labels; none for what is
// not a call (its answer, its reasoning, its list of tasks).
func (it codexItem) calls() []ToolEvent {
	args := func(k, v string) json.RawMessage { b, _ := json.Marshal(map[string]string{k: v}); return b }
	t := ToolEvent{ID: it.ID, IsError: it.Status == "failed" || it.Status == "declined"}
	switch it.Type {
	case "command_execution":
		t.Name, t.Args, t.Output = "Bash", args("command", plainCommand(it.Command)), it.Output
	case "web_search":
		t.Name, t.Args = "WebSearch", args("query", it.Query)
	case "mcp_tool_call":
		t.Name, t.Args, t.Output = "mcp__"+it.Server+"__"+it.Tool, it.Arguments, blockText(it.Result.Content)
		if it.Error.Message != "" {
			t.Output = it.Error.Message
		}
	case "file_change":
		var out []ToolEvent
		for i, c := range it.Changes {
			f := t
			f.ID, f.Name, f.Args = it.ID+"/"+strconv.Itoa(i), "Edit", args("file_path", c.Path)
			out = append(out, f)
		}
		return out
	default:
		return nil
	}
	return []ToolEvent{t}
}

func (c codexTools) line(l []byte, e Emit, now time.Time) {
	var ev struct {
		Type string    `json:"type"`
		Item codexItem `json:"item"`
	}
	if !bytes.Contains(l, []byte(`"item.`)) || json.Unmarshal(l, &ev) != nil {
		return
	}
	for _, t := range ev.Item.calls() {
		switch ev.Type {
		case "item.started":
			c[t.ID] = now
			toolStart(e, t)
		case "item.completed":
			if at, ok := c[t.ID]; ok {
				t.Took = fmt.Sprintf("%.1fs", now.Sub(at).Seconds())
				delete(c, t.ID)
			}
			e.Tool(t)
		}
	}
}

var shellWrap = regexp.MustCompile(`(?s)^\S*\b(?:ba|z)?sh -l?c (.+)$`)

// plainCommand is what a person would have typed: the command without the shell codex wraps it in.
func plainCommand(s string) string {
	m := shellWrap.FindStringSubmatch(s)
	if m == nil {
		return s
	}
	in := m[1]
	if n := len(in); n > 1 && (in[0] == '\'' || in[0] == '"') && in[n-1] == in[0] && !strings.ContainsRune(in[1:n-1], rune(in[0])) {
		return in[1 : n-1]
	}
	return in
}
