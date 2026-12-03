package models

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// claudeProbe starts Claude Code in stream-json mode; claudeModels sends it only an initialize
// control request, whose answer carries the model picker's list. No user message is sent, so no
// turn runs.
var claudeProbe = []string{"claude", "-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose"}

const claudeRequest = "smithy-models"

// claudeModels reads the models Claude Code's initialize answer lists, in its order: its own
// "default" entry first and marked default, each alias naming the model it runs today.
func claudeModels(from io.Reader, to io.Writer) ([]Model, error) {
	req := map[string]any{"type": "control_request", "request_id": claudeRequest, "request": map[string]string{"subtype": "initialize"}}
	if err := json.NewEncoder(to).Encode(req); err != nil {
		return nil, err
	}
	in := bufio.NewScanner(from)
	in.Buffer(make([]byte, 64<<10), 16<<20)
	for in.Scan() {
		var msg struct {
			Type     string `json:"type"`
			Response struct {
				Subtype   string `json:"subtype"`
				RequestID string `json:"request_id"`
				Error     string `json:"error"`
				Response  struct {
					Models []struct {
						Value         string `json:"value"`
						ResolvedModel string `json:"resolvedModel"`
						DisplayName   string `json:"displayName"`
					} `json:"models"`
				} `json:"response"`
			} `json:"response"`
		}
		if json.Unmarshal(in.Bytes(), &msg) != nil || msg.Type != "control_response" || msg.Response.RequestID != claudeRequest {
			continue
		}
		if msg.Response.Subtype != "success" {
			return nil, fmt.Errorf("claude initialize: %s", msg.Response.Error)
		}
		var ms []Model
		for _, m := range msg.Response.Response.Models {
			if m.Value == "" {
				continue
			}
			x := Model{ID: m.Value, Name: m.DisplayName, Default: m.Value == "default"}
			if m.ResolvedModel != m.Value {
				x.Alias = m.ResolvedModel
			}
			ms = append(ms, x)
		}
		if len(ms) == 0 {
			return nil, errors.New("claude initialize listed no models")
		}
		return ms, nil
	}
	if err := in.Err(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("claude initialize: %w", io.ErrUnexpectedEOF)
}
