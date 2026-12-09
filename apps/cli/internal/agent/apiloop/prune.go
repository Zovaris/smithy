package apiloop

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ForgetTool is the loop's own tool for dropping old tool results from the history.
const ForgetTool = "forget_results"

// ForgottenNote replaces the output of a result the model chose to forget.
const ForgottenNote = "[result forgotten]"

var forgetSpec = ToolSpec{
	Name:        ForgetTool,
	Description: "Drop old tool results from the conversation to free context. from and to are 1-based positions of tool results in the order they were produced (inclusive). The calls stay, only their output is replaced. If the provider rejects the shortened history it is restored.",
	Schema:      json.RawMessage(`{"type":"object","properties":{"from":{"type":"integer"},"to":{"type":"integer"}},"required":["from","to"]}`),
}

// undo remembers the outputs a prune replaced, so a rejected history can be put back.
type undo struct {
	saved []saved
}

type saved struct {
	msg, part int
	output    string
}

// forget replaces the outputs of tool results from..to (1-based, inclusive) in msgs and returns
// how to undo it and how many it changed.
func forget(msgs []Message, from, to int) (*undo, int, error) {
	if from < 1 || to < from {
		return nil, 0, fmt.Errorf("bad range %d-%d: want 1 <= from <= to", from, to)
	}
	u := &undo{}
	n := 0
	for mi := range msgs {
		for pi := range msgs[mi].Parts {
			r := msgs[mi].Parts[pi].ToolResult
			if r == nil {
				continue
			}
			n++
			if n < from || n > to || r.Output == ForgottenNote {
				continue
			}
			u.saved = append(u.saved, saved{mi, pi, r.Output})
			c := *r
			c.Output = ForgottenNote
			msgs[mi].Parts[pi].ToolResult = &c
		}
	}
	if n < from {
		return nil, 0, fmt.Errorf("only %d tool results exist", n)
	}
	if len(u.saved) == 0 {
		return nil, 0, errors.New("those results are already forgotten")
	}
	return u, len(u.saved), nil
}

func (u *undo) revert(msgs []Message) {
	for _, s := range u.saved {
		r := *msgs[s.msg].Parts[s.part].ToolResult
		r.Output = s.output
		msgs[s.msg].Parts[s.part].ToolResult = &r
	}
}

type forgetArgs struct{ From, To int }

// runForget answers a forget_results call; the loop keeps the undo until the next reply succeeds.
func runForget(msgs []Message, c ToolCall) (ToolResult, *undo) {
	r := ToolResult{ID: c.ID, Name: c.Name}
	var a forgetArgs
	if err := json.Unmarshal(c.Args, &a); err != nil {
		r.Output, r.IsError = "bad arguments: "+err.Error(), true
		return r, nil
	}
	u, n, err := forget(msgs, a.From, a.To)
	if err != nil {
		r.Output, r.IsError = err.Error(), true
		return r, nil
	}
	r.Output = fmt.Sprintf("forgot %d tool results", n)
	return r, u
}

// rejected reports whether err is the provider refusing the request itself (not a rate limit or
// a server fault), the case where an edited history is put back.
func rejected(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Code >= 400 && se.Code < 500 && se.Code != 429
}

// overflow reports whether err says the prompt does not fit the context window.
func overflow(err error) bool {
	var se *StatusError
	if !errors.As(err, &se) || (se.Code != 400 && se.Code != 413) {
		return false
	}
	s := strings.ToLower(err.Error())
	for _, k := range []string{"too long", "context length", "context_length", "context window", "maximum context", "too many tokens", "exceeds the", "request too large", "prompt is too"} {
		if strings.Contains(s, k) {
			return true
		}
	}
	return se.Code == 413
}
