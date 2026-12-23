// Package aiwire is the protocol between smithy and its smithy-ai helper. smithy writes one Call
// as JSON to the helper's stdin, and the helper writes Events to stdout, one JSON object per line:
// "text" as the reply streams, then exactly one "done" (with the Reply) or "error". The key travels
// in stdin, never in argv or the environment. This package imports no provider client, so
// smithy can use it without linking one.
package aiwire

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
)

// Name is the helper's file name; smithy finds it next to itself or on PATH.
const Name = "smithy-ai"

// Call is one provider request.
type Call struct {
	Provider string          `json:"provider"`
	Key      string          `json:"key"`
	BaseURL  string          `json:"base_url,omitempty"`
	Request  apiloop.Request `json:"request"`
}

// Event is one line of the helper's output.
type Event struct {
	Type  string         `json:"type"` // "text", "done" or "error"
	Text  string         `json:"text,omitempty"`
	Reply *apiloop.Reply `json:"reply,omitempty"`
	Error *Error         `json:"error,omitempty"`
}

// Error is a provider failure. Code is the HTTP status (0 when there is none); RetryAfterMS
// carries the Retry-After header, so the loop backs off the same way it does in-process.
type Error struct {
	Code         int    `json:"code,omitempty"`
	RetryAfterMS int64  `json:"retry_after_ms,omitempty"`
	Message      string `json:"message"`
}

// Writer writes events as lines. It is not safe for concurrent use.
type Writer struct{ enc *json.Encoder }

// NewWriter wraps w.
func NewWriter(w io.Writer) *Writer { return &Writer{enc: json.NewEncoder(w)} }

// Send writes one event as a line.
func (w *Writer) Send(e Event) error { return w.enc.Encode(e) }

// ReadEvents calls fn for each event line in r until it ends or fn returns an error. A line that
// isn't a valid event is an error: the helper and smithy must agree on the protocol.
func ReadEvents(r io.Reader, fn func(Event) error) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 16<<20) // a whole reply can be one long line
	for sc.Scan() {
		var e Event
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return fmt.Errorf("smithy-ai: bad event line: %w", err)
		}
		if err := fn(e); err != nil {
			return err
		}
	}
	return sc.Err()
}

// RetryAfter converts the wire form back to a duration.
func (e *Error) RetryAfter() time.Duration { return time.Duration(e.RetryAfterMS) * time.Millisecond }
