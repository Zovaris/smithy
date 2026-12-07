package models

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// codexRPC speaks to `codex app-server` over its pipes: initialize, then call sends one request
// and reads to its answer, passing over the notices in between.
func codexRPC(from io.Reader, to io.Writer) (call func(id int, method string, params, result any) error, err error) {
	in := bufio.NewScanner(from)
	in.Buffer(make([]byte, 64<<10), 4<<20)
	out := json.NewEncoder(to)
	call = func(id int, method string, params, result any) error {
		if err := out.Encode(map[string]any{"id": id, "method": method, "params": params}); err != nil {
			return err
		}
		for in.Scan() {
			var msg struct {
				ID     int                       `json:"id"`
				Result json.RawMessage           `json:"result"`
				Error  *struct{ Message string } `json:"error"`
			}
			if json.Unmarshal(in.Bytes(), &msg) != nil || msg.ID != id {
				continue
			}
			if msg.Error != nil {
				return fmt.Errorf("codex %s: %s", method, msg.Error.Message)
			}
			return json.Unmarshal(msg.Result, result)
		}
		if err := in.Err(); err != nil {
			return err
		}
		return fmt.Errorf("codex %s: %w", method, io.ErrUnexpectedEOF)
	}
	var initialized json.RawMessage
	info := map[string]string{"name": "smithy", "version": "1"}
	if err := call(1, "initialize", map[string]any{"clientInfo": info}, &initialized); err != nil {
		return nil, err
	}
	return call, out.Encode(map[string]string{"method": "initialized"})
}

func codexModels(from io.Reader, to io.Writer) ([]Model, error) {
	call, err := codexRPC(from, to)
	if err != nil {
		return nil, err
	}
	var models []Model
	cursor := ""
	for id := 2; ; id++ {
		var page struct {
			Data []struct {
				Model   string `json:"model"`
				Name    string `json:"displayName"`
				Default bool   `json:"isDefault"`
				Hidden  bool   `json:"hidden"`
			} `json:"data"`
			Next string `json:"nextCursor"`
		}
		params := map[string]any{"limit": 100}
		if cursor != "" {
			params["cursor"] = cursor
		}
		if err := call(id, "model/list", params, &page); err != nil {
			return nil, err
		}
		for _, m := range page.Data {
			if m.Model != "" && !m.Hidden {
				models = append(models, Model{ID: m.Model, Name: m.Name, Default: m.Default})
			}
		}
		if page.Next == "" {
			return defaultFirst(models), nil
		}
		if page.Next == cursor {
			return nil, errors.New("codex model/list: repeated cursor")
		}
		cursor = page.Next
	}
}
