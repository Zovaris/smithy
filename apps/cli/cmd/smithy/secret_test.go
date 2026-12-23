package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

// An agent in a chat session asks for a write with a stored key: the question reaches the proxy's log
// though its turn runs with events off, its own shell can't approve it, and the user's terminal can.
func TestASessionsSecretCallWaitsForTheUser(t *testing.T) {
	t.Parallel()
	repo, env := sandbox(t)
	set := exec.Command(bin, "auth", "set", "demo")
	set.Dir, set.Env, set.Stdin = repo, env, strings.NewReader("s3cr3t-value-of-demo")
	if out, err := set.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	for _, a := range [][]string{{"auth", "bind", "demo", "api.invalid"}, {"auth", "ask", "demo", "on"}} {
		if out, errb, rc := run(t, repo, env, a...); rc != 0 {
			t.Fatalf("%v: %s%s", a, out, errb)
		}
	}
	agent := append(append([]string{}, env...), "SMITHY_EVENTS=off", "SMITHY_SESSION=s-1", "SMITHY_SESSION_KEY=k")
	c := exec.Command(bin, "mcp")
	c.Dir, c.Env = repo, agent
	in, _ := c.StdinPipe()
	out, _ := c.StdoutPipe()
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close(); _ = c.Process.Kill(); _ = c.Wait() })
	replies := bufio.NewScanner(out)
	replies.Buffer(nil, 1<<20)
	call := func(path string) {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 7, "method": "tools/call", "params": map[string]any{"name": "secret_call",
			"arguments": map[string]string{"secret": "demo", "method": "POST", "path": path, "body": "a hidden body!"}}})
		if _, err := in.Write(append(b, '\n')); err != nil {
			t.Fatal(err)
		}
	}
	reply := func() string {
		t.Helper()
		if !replies.Scan() {
			t.Fatalf("smithy mcp ended: %v", replies.Err())
		}
		return replies.Text()
	}
	home := ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "SMITHY_HOME="); ok {
			home = v
		}
	}
	logFile := filepath.Join(home, "proxy", "events.jsonl")
	// asked waits for the n-th ask in the proxy's log.
	asked := func(n int) events.Event {
		t.Helper()
		for range 200 {
			b, _ := os.ReadFile(logFile)
			if bytes.Contains(b, []byte("s3cr3t")) || bytes.Contains(b, []byte("hidden body")) {
				t.Fatalf("the log holds the key or the body: %s", b)
			}
			var asks []events.Event
			for l := range strings.Lines(string(b)) {
				var e events.Event
				if json.Unmarshal([]byte(l), &e) == nil && e.Kind == "secret_ask" {
					asks = append(asks, e)
				}
			}
			if len(asks) == n {
				return asks[n-1]
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatal("the ask never reached the proxy's log")
		return events.Event{}
	}

	if _, err := in.Write([]byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}` + "\n")); err != nil {
		t.Fatal(err)
	}
	reply()
	call("/v1/items?t=s3cr3t-value-of-demo")
	e := asked(1)
	if !strings.HasPrefix(e.Detail, "POST api.invalid/v1/items?t=") || !strings.HasSuffix(e.Detail, "with the key demo and a body of 14 bytes, not shown") ||
		!strings.HasPrefix(e.From, "session s-1 in ") || e.Session != "s-1" || e.Until.IsZero() {
		t.Fatalf("%+v", e)
	}
	if out, errb, rc := run(t, repo, agent, "proxy", "approve", e.ID); rc != 1 || !strings.Contains(errb, "SMITHY_SESSION_KEY is set") {
		t.Fatalf("the agent approved its own ask: %d %s%s", rc, out, errb)
	}
	if out, errb, rc := run(t, repo, env, "proxy", "approve", e.ID); rc != 0 {
		t.Fatalf("the user's approve: %d %s%s", rc, out, errb)
	}
	if r := reply(); !strings.Contains(r, "upstream request failed") { // api.invalid never resolves: the call went out
		t.Fatalf("an approved call: %s", r)
	}
	call("/v1/items")
	e = asked(2)
	if out, errb, rc := run(t, repo, env, "proxy", "deny", e.ID); rc != 0 {
		t.Fatalf("the user's deny: %d %s%s", rc, out, errb)
	}
	if r := reply(); !strings.Contains(r, "was not approved") {
		t.Fatalf("a denied call: %s", r)
	}
	if _, errb, rc := run(t, repo, env, "proxy", "approve", e.ID); rc != 1 || !strings.Contains(errb, "already closed: denied") {
		t.Fatalf("a late approve: %d %s", rc, errb)
	}
}
