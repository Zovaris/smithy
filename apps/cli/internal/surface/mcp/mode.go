package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
)

// ModeTool lets a chat session ask the person there who merges what it builds. The daemon writes the
// question and carries out the answer; the session only names the mode.
func ModeTool(connect func() (Asker, error)) Tool {
	return Tool{Name: "mode", Description: "Change who merges what you build, when the person asks for it in the chat. auto: the tool merge merges once the checks pass. manual: it asks them first. It posts a button for them to confirm and returns at once; use it only when they ask.",
		Schema: Object(map[string]any{"mode": Str("auto or manual")}, "mode"),
		Call: func(ctx context.Context, a Args) (string, error) {
			m, err := a.Line("mode", 10, true)
			if err != nil {
				return "", err
			}
			if m != "auto" && m != "manual" {
				return "", errors.New("mode must be auto or manual")
			}
			asker, err := connect()
			if err != nil {
				return "", errors.New("mode needs smithy daemon running: " + err.Error())
			}
			b := make([]byte, 6)
			_, _ = rand.Read(b)
			if err := asker.AskSpec(ctx, AskSpec{ID: "mode:" + m + "/" + hex.EncodeToString(b), Question: "mode"}); err != nil {
				return "", err
			}
			return "Asked with a button in the chat. The mode changes only when a person presses it.", nil
		}}
}
