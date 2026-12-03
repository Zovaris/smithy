package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestFilteredExternalToolsRejectDirectCalls(t *testing.T) {
	toServer, fromClient := io.Pipe()
	fromServer, toClient := io.Pipe()
	received := make(chan []string, 1)
	go func() {
		defer toClient.Close()
		var methods []string
		sc := bufio.NewScanner(toServer)
		for sc.Scan() {
			var r request
			_ = json.Unmarshal(sc.Bytes(), &r)
			methods = append(methods, r.Method+":"+string(r.Params))
			switch r.Method {
			case "tools/list":
				_, _ = fmt.Fprintf(toClient, "{\"id\":%s,\"result\":{\"tools\":[{\"name\":\"keep\",\"annotations\":{\"readOnlyHint\":true}},{\"name\":\"block\"}],\"nextCursor\":\"next\"}}\n", r.ID)
			case "tools/call":
				_, _ = fmt.Fprintf(toClient, "{\"id\":%s,\"result\":{\"content\":[]}}\n", r.ID)
			}
		}
		received <- methods
	}()
	input := strings.NewReader(`{"id":1,"method":"tools/list"}
{"id":2,"method":"tools/call","Method":"ping","params":{"name":"block","Name":"keep"}}
{"id":3,"method":"tools/call","params":{"name":"keep"}}
`)
	var out bytes.Buffer
	if err := FilterExternalTools(input, &out, fromClient, fromServer, []string{"keep"}); err != nil {
		t.Fatal(err)
	}
	rpcs := <-received
	if len(rpcs) != 2 || !strings.Contains(rpcs[1], "keep") || strings.Contains(rpcs[1], "block") {
		t.Fatalf("requests sent upstream: %v", rpcs)
	}
	for _, want := range []string{`"name":"keep"`, `"nextCursor":"next"`, `"readOnlyHint":true`, `"id":2`, "tool is disabled"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in %s", want, out.String())
		}
	}
	if strings.Contains(out.String(), `"name":"block"`) {
		t.Fatalf("disabled tool listed: %s", out.String())
	}
}

func TestExternalCatalogSupportsHTTPAndSSEPagination(t *testing.T) {
	t.Parallel()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input request
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if input.Method != "initialize" && r.Header.Get("Mcp-Session-Id") != "session" {
			t.Error("missing session header")
		}
		switch input.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "session")
			_, _ = fmt.Fprint(w, `{"id":1,"result":{"protocolVersion":"2025-06-18"}}`)
		case "notifications/initialized":
			w.WriteHeader(202)
		case "tools/list":
			w.Header().Set("Content-Type", "text/event-stream")
			if len(input.Params) == 0 {
				_, _ = fmt.Fprint(w, "event: message\ndata: {\"id\":2,\"result\":{\"tools\":[{\"name\":\"b\"}],\"nextCursor\":\"page\"}}\n\n")
			} else {
				_, _ = fmt.Fprint(w, "event: message\ndata: {\"id\":3,\"result\":{\"tools\":[{\"name\":\"a\"}]}}\n\n")
			}
		}
	}))
	defer s.Close()
	got, err := listExternal(httpExchange(context.Background(), s.URL))
	if err != nil || !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestFilteredExternalHTTPListsAndDeniesTools(t *testing.T) {
	t.Parallel()
	var deniedCalls, allowedCalls int
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input request
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if input.Method != "initialize" && r.Header.Get("Mcp-Session-Id") != "relay-session" {
			t.Errorf("missing session header for %s", input.Method)
		}
		if input.Method != "initialize" && r.Header.Get("MCP-Protocol-Version") != ProtocolVersion {
			t.Errorf("missing protocol header for %s", input.Method)
		}
		switch input.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "relay-session")
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": input.ID, "result": map[string]any{"protocolVersion": ProtocolVersion}})
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": input.ID, "result": map[string]any{"tools": []any{map[string]string{"name": "keep"}, map[string]string{"name": "block"}}}})
		case "tools/call":
			var args struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(input.Params, &args)
			if args.Name == "block" {
				deniedCalls++
			}
			if args.Name == "keep" {
				allowedCalls++
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": input.ID, "result": map[string]any{"content": []any{}}})
		default:
			t.Errorf("unexpected upstream method %s", input.Method)
		}
	}))
	defer s.Close()

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"block"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"keep"}}`,
	}, "\n")
	var output bytes.Buffer
	if err := FilterExternalHTTP(strings.NewReader(input), &output, s.URL, []string{"keep"}); err != nil {
		t.Fatal(err)
	}
	if deniedCalls != 0 || allowedCalls != 1 {
		t.Fatalf("upstream calls: denied=%d allowed=%d", deniedCalls, allowedCalls)
	}
	if strings.Contains(output.String(), `"name":"block"`) || !strings.Contains(output.String(), `"name":"keep"`) || !strings.Contains(output.String(), `"id":3`) || !strings.Contains(output.String(), "tool is disabled") {
		t.Fatalf("filtered stdio output: %s", output.String())
	}
}
