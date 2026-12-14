package provider

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

// helper builds smithy-ai into a temp dir and points SMITHY_AI at it, once per test.
func helper(t *testing.T) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "smithy-ai")
	if out, err := exec.Command("go", "build", "-o", bin, "../../../../cmd/smithy-ai").CombinedOutput(); err != nil {
		t.Skipf("build smithy-ai: %v %s", err, out)
	}
	t.Setenv("SMITHY_AI", bin)
}

// responsesServer streams a Responses reply with two text deltas, the way OpenAI does.
func responsesServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, ev := range []string{
			`data: {"type":"response.output_text.delta","delta":"hel","item_id":"i","output_index":0,"content_index":0,"sequence_number":1}`,
			`data: {"type":"response.output_text.delta","delta":"lo","item_id":"i","output_index":0,"content_index":0,"sequence_number":2}`,
			`data: {"type":"response.completed","sequence_number":3,"response":{"id":"r","object":"response","status":"completed","model":"m-1","output":[{"type":"message","id":"i","role":"assistant","status":"completed","content":[{"type":"output_text","text":"hello","annotations":[]}]}],"usage":{"input_tokens":10,"input_tokens_details":{"cached_tokens":0},"output_tokens":5,"output_tokens_details":{"reasoning_tokens":0},"total_tokens":15}}}`,
		} {
			_, _ = w.Write([]byte(ev + "\n\n"))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestRemoteStreamsTextAndTheReply(t *testing.T) {
	helper(t)
	srv := responsesServer(t)
	p, err := New("openai", "test-key", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	var streamed strings.Builder
	reply, err := p.Stream(context.Background(), apiloop.Request{Model: "m-1", Messages: []apiloop.Message{apiloop.UserText("hi")}}, func(s string) { streamed.WriteString(s) })
	if err != nil {
		t.Fatal(err)
	}
	if streamed.String() != "hello" {
		t.Fatalf("streamed %q, want the text as it arrived", streamed.String())
	}
	if len(reply.Parts) == 0 || reply.Parts[0].Text != "hello" || reply.Stop != apiloop.StopEnd {
		t.Fatalf("reply %+v", reply)
	}
	if reply.Usage.Input != 10 || reply.Usage.Output != 5 {
		t.Fatalf("usage %+v", reply.Usage)
	}
}

func TestRemoteKeepsHTTPStatusAndRetryAfter(t *testing.T) {
	helper(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "2")
		http.Error(w, `{"error":{"message":"slow down"}}`, http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)
	p, _ := New("openai", "test-key", srv.URL)
	_, err := p.Stream(context.Background(), apiloop.Request{Model: "m-1", Messages: []apiloop.Message{apiloop.UserText("hi")}}, nil)
	var se *apiloop.StatusError
	if !errors.As(err, &se) {
		t.Fatalf("want a StatusError, got %v", err)
	}
	if se.Code != 429 || se.RetryAfter != 2*time.Second {
		t.Fatalf("code %d retry-after %v", se.Code, se.RetryAfter)
	}
	if !apiloop.Retryable(err) {
		t.Fatal("a 429 must stay retryable across the helper")
	}
}

func TestHelperDyingWithoutAReplyIsAnError(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "smithy-ai")
	if err := testkit.Exe(bin, "#!/bin/sh\ncat >/dev/null\necho 'boom from helper' >&2\nexit 3\n"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SMITHY_AI", bin)
	p, _ := New("openai", "test-key", "http://127.0.0.1:1")
	_, err := p.Stream(context.Background(), apiloop.Request{Model: "m-1"}, nil)
	if err == nil || !strings.Contains(err.Error(), "boom from helper") {
		t.Fatalf("want the helper's stderr in the error, got %v", err)
	}
}

func TestMissingHelperFailsAtNew(t *testing.T) {
	t.Setenv("SMITHY_AI", filepath.Join(t.TempDir(), "absent"))
	t.Setenv("PATH", t.TempDir())
	if _, err := New("openai", "k", ""); err == nil || !strings.Contains(err.Error(), "smithy-ai not found") {
		t.Fatalf("want a clear error, got %v", err)
	}
	if _, err := New("nope", "k", ""); err == nil {
		t.Fatal("an unknown provider must fail")
	}
}
