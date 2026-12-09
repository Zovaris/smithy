package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

func ExternalCommand(ctx context.Context, server config.MCPServer) *exec.Cmd {
	cmd := exec.CommandContext(ctx, server.Argv[0], server.Argv[1:]...)
	cmd.Dir = filepath.Dir(config.UserFile())
	cmd.Env = []string{}
	for _, key := range []string{"HOME", "PATH", "USERPROFILE", "SystemRoot", "APPDATA", "LOCALAPPDATA", "LANG", "LC_ALL", "TMPDIR", "TEMP"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	return cmd
}

type exchange func(request) (json.RawMessage, error)

func ExternalTools(ctx context.Context, server config.MCPServer) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	if server.URL != "" {
		return listExternal(httpExchange(ctx, server.URL))
	}
	if len(server.Argv) == 0 {
		return nil, errors.New("missing MCP executable")
	}
	cmd := ExternalCommand(ctx, server)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	defer out.Close()
	if err := cmd.Start(); err != nil {
		return nil, errors.New("could not start external MCP server")
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	enc, sc := json.NewEncoder(in), bufio.NewScanner(out)
	sc.Buffer(make([]byte, 16<<10), MaxRequest)
	return listExternal(func(req request) (json.RawMessage, error) {
		if err := enc.Encode(req); err != nil || len(req.ID) == 0 {
			return nil, err
		}
		return scanReply(sc, req, false)
	})
}

func listExternal(send exchange) ([]string, error) {
	step := 0
	call := func(method string, params json.RawMessage, notify bool) (json.RawMessage, error) {
		r := request{JSONRPC: "2.0", Method: method, Params: params}
		if !notify {
			step++
			r.ID = json.RawMessage(fmt.Sprint(step))
		}
		return send(r)
	}
	init, _ := json.Marshal(map[string]any{"protocolVersion": ProtocolVersion, "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "smithy", "version": "1"}})
	if _, err := call("initialize", init, false); err != nil {
		return nil, fmt.Errorf("MCP initialize: %w", err)
	}
	if _, err := call("notifications/initialized", nil, true); err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	var names []string
	cursor := ""
	for page := 0; page < 32; page++ {
		payload, _ := json.Marshal(map[string]string{"cursor": cursor})
		if cursor == "" {
			payload = nil
		}
		reply, err := call("tools/list", payload, false)
		if err != nil {
			return nil, fmt.Errorf("MCP tools/list: %w", err)
		}
		var list struct {
			Tools      []struct{ Name string }
			NextCursor string `json:"nextCursor"`
		}
		if err := json.Unmarshal(reply, &list); err != nil || list.Tools == nil {
			return nil, errors.New("invalid MCP tool list")
		}
		for _, t := range list.Tools {
			if t.Name == "" || len(t.Name) > 256 || strings.ContainsAny(t.Name, "\x00\r\n\x1b") {
				return nil, errors.New("invalid MCP tool name")
			}
			if !seen[t.Name] {
				names = append(names, t.Name)
				seen[t.Name] = true
			}
		}
		if len(names) > 500 {
			return nil, errors.New("MCP catalog exceeds 500 tools")
		}
		if list.NextCursor == "" {
			slices.Sort(names)
			return names, nil
		}
		cursor = list.NextCursor
	}
	return nil, errors.New("MCP tool catalog has too many pages")
}

func httpExchange(ctx context.Context, endpoint string) exchange {
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	session, protocol := "", ProtocolVersion
	return func(req request) (json.RawMessage, error) {
		payload, _ := json.Marshal(req)
		r, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return nil, errors.New("invalid MCP request URL")
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		if req.Method != "initialize" {
			r.Header.Set("MCP-Protocol-Version", protocol)
		}
		if session != "" {
			r.Header.Set("Mcp-Session-Id", session)
		}
		resp, err := client.Do(r)
		if err != nil {
			return nil, errors.New("could not connect to MCP endpoint")
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			return nil, fmt.Errorf("MCP endpoint returned HTTP %d", resp.StatusCode)
		}
		if req.Method == "initialize" {
			session = resp.Header.Get("Mcp-Session-Id")
		}
		if len(req.ID) == 0 {
			return nil, nil
		}
		sse := strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream")
		body := io.LimitReader(resp.Body, MaxRequest)
		var result json.RawMessage
		if sse {
			sc := bufio.NewScanner(body)
			sc.Buffer(make([]byte, 16<<10), MaxRequest)
			result, err = scanReply(sc, req, true)
		} else {
			var line json.RawMessage
			if err = json.NewDecoder(body).Decode(&line); err == nil {
				result, err = parseReply(line, req)
			}
		}
		if req.Method == "initialize" && err == nil {
			var hello struct {
				ProtocolVersion string `json:"protocolVersion"`
			}
			if json.Unmarshal(result, &hello) == nil && hello.ProtocolVersion != "" {
				protocol = hello.ProtocolVersion
			}
		}
		return result, err
	}
}

func scanReply(sc *bufio.Scanner, req request, sse bool) (json.RawMessage, error) {
	var event strings.Builder
	for sc.Scan() {
		line := sc.Text()
		if sse {
			if data, ok := strings.CutPrefix(line, "data:"); ok {
				event.WriteString(strings.TrimPrefix(data, " "))
				event.WriteByte('\n')
			}
			if line != "" {
				continue
			}
			line = event.String()
			event.Reset()
		}
		result, err := parseReply([]byte(line), req)
		if result != nil || err != nil {
			return result, err
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return nil, io.ErrUnexpectedEOF
}

func parseReply(line []byte, req request) (json.RawMessage, error) {
	var msg struct {
		ID     json.RawMessage
		Result json.RawMessage
		Error  *rpcError
	}
	if json.Unmarshal(line, &msg) != nil || string(msg.ID) != string(req.ID) {
		return nil, nil
	}
	if msg.Error != nil {
		return nil, fmt.Errorf("server rejected request (%d)", msg.Error.Code)
	}
	return msg.Result, nil
}
