package mcp

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
)

func FilterExternalTools(clientIn io.Reader, clientOut io.Writer, upstreamIn io.WriteCloser, upstreamOut io.Reader, allowed []string) error {
	var mu sync.Mutex
	pending := make(map[string]bool)
	write := func(line []byte) error {
		mu.Lock()
		defer mu.Unlock()
		_, err := clientOut.Write(append(line, '\n'))
		return err
	}
	reject := func(id json.RawMessage, code int, message string) error {
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "error": rpcError{Code: code, Message: message}})
		return write(b)
	}
	go func() {
		defer upstreamIn.Close()
		input := bufio.NewScanner(clientIn)
		input.Buffer(make([]byte, 16<<10), MaxRequest)
		for input.Scan() {
			line := input.Bytes()
			var msg map[string]json.RawMessage
			if json.Unmarshal(line, &msg) != nil || msg == nil {
				if reject(json.RawMessage("null"), -32600, "expected one JSON-RPC message") != nil {
					return
				}
				continue
			}
			for key := range msg {
				if key != strings.ToLower(key) && slices.Contains([]string{"method", "params", "id"}, strings.ToLower(key)) {
					delete(msg, key)
				}
			}
			var method string
			_ = json.Unmarshal(msg["method"], &method)
			id := msg["id"]
			if method == "tools/call" {
				var p map[string]json.RawMessage
				var name string
				if json.Unmarshal(msg["params"], &p) != nil || json.Unmarshal(p["name"], &name) != nil || !slices.Contains(allowed, name) {
					if len(id) > 0 && reject(id, -32602, "tool is disabled in Smithy") != nil {
						return
					}
					continue
				}
				for key := range p {
					if key != "name" && strings.EqualFold(key, "name") {
						delete(p, key)
					}
				}
				msg["params"], _ = json.Marshal(p)
			}
			if method == "tools/list" && len(id) != 0 {
				mu.Lock()
				pending[toolReplyID(id)] = true
				mu.Unlock()
			}
			line, _ = json.Marshal(msg)
			if _, err := upstreamIn.Write(append(line, '\n')); err != nil {
				return
			}
		}
	}()
	output := bufio.NewScanner(upstreamOut)
	output.Buffer(make([]byte, 16<<10), MaxRequest)
	for output.Scan() {
		line := output.Bytes()
		var msg map[string]json.RawMessage
		if json.Unmarshal(line, &msg) != nil {
			return errors.New("invalid JSON from external MCP server")
		}
		id := toolReplyID(msg["id"])
		if len(msg["method"]) == 0 {
			mu.Lock()
			listResponse := pending[id]
			delete(pending, id)
			mu.Unlock()
			if listResponse && msg["result"] != nil {
				result, err := filterToolList(msg["result"], allowed)
				if err != nil {
					if err := reject(msg["id"], -32603, "invalid tool list from MCP server"); err != nil {
						return err
					}
					continue
				}
				msg["result"] = result
				line, _ = json.Marshal(msg)
			}
		}
		if err := write(line); err != nil {
			return err
		}
	}
	return output.Err()
}

func filterToolList(raw json.RawMessage, allowed []string) (json.RawMessage, error) {
	var result map[string]json.RawMessage
	var tools []json.RawMessage
	if json.Unmarshal(raw, &result) != nil || json.Unmarshal(result["tools"], &tools) != nil || tools == nil {
		return nil, errors.New("invalid MCP tool list")
	}
	kept := tools[:0]
	for _, tool := range tools {
		var t struct{ Name string }
		if json.Unmarshal(tool, &t) != nil {
			return nil, errors.New("invalid MCP tool")
		}
		if slices.Contains(allowed, t.Name) {
			kept = append(kept, tool)
		}
	}
	result["tools"], _ = json.Marshal(kept)
	return json.Marshal(result)
}

func toolReplyID(raw json.RawMessage) string {
	if len(raw) > 0 && raw[0] == '"' {
		var id string
		if json.Unmarshal(raw, &id) == nil {
			return "string:" + id
		}
	}
	return string(raw)
}
