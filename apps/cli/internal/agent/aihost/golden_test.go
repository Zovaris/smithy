package aihost

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

// The golden files under testdata/golden hold, per call, the HTTP requests the provider got and
// the events the helper produced. They were recorded from the official SDKs (openai-go v3.111.0,
// genai v1.85.0) before our own clients replaced them, so they say what "unchanged" means. Where
// ours differs on purpose, the case is listed in deliberate (golden_cases_test.go) with the reason.
var update = flag.Bool("update", false, "rewrite testdata/golden from the current implementation")

// serverReply is what the fake provider answers to one request.
type serverReply struct {
	status int // 0: 200
	header map[string]string
	body   string
	cut    bool // drop the connection after body instead of ending it cleanly
}

type goldenCase struct {
	name     string
	provider string
	base     string // appended to the server's URL; one with "://" replaces it
	key      string // "": testKey, "-": none
	env      map[string]string
	req      apiloop.Request
	replies  []serverReply // one per request, in order; past the last, HTTP 500
}

type goldenRequest struct {
	Method  string            `json:"method"`
	URI     string            `json:"uri"`
	Headers map[string]string `json:"headers"`
	Body    json.RawMessage   `json:"body"`
}

type goldenError struct {
	Code         int    `json:"code,omitempty"`
	RetryAfterMS int64  `json:"retry_after_ms,omitempty"`
	Message      string `json:"message"`
	Retryable    bool   `json:"retryable,omitempty"`
}

type goldenResult struct {
	Requests []goldenRequest `json:"requests"`
	Text     []string        `json:"text,omitempty"` // one per "text" event
	Parts    []apiloop.Part  `json:"parts,omitempty"`
	Stop     string          `json:"stop,omitempty"`
	Usage    *usage.Usage    `json:"usage,omitempty"`
	Expires  string          `json:"expires,omitempty"` // CacheExpiresAt, relative to the call
	Error    *goldenError    `json:"error,omitempty"`
}

// ignoredHeaders identify the client library and carry nothing the provider acts on. Ours sends
// its own User-Agent and none of the SDKs' telemetry.
func ignoredHeader(h string) bool {
	return h == "User-Agent" || h == "X-Goog-Api-Client" || strings.HasPrefix(h, "X-Stainless-") ||
		h == "Content-Length" || h == "Accept-Encoding"
}

func short(s string) string {
	if len(s) <= 2000 {
		return s
	}
	return fmt.Sprintf("%d bytes, sha256 %x", len(s), sha256.Sum256([]byte(s)))
}

func (c goldenCase) run(t *testing.T) goldenResult {
	t.Helper()
	var got goldenResult
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		g := goldenRequest{Method: r.Method, URI: r.RequestURI, Headers: map[string]string{}}
		for k, v := range r.Header {
			if !ignoredHeader(k) {
				g.Headers[k] = strings.ReplaceAll(strings.Join(v, " | "), "http://"+r.Host, "http://SERVER")
			}
		}
		var body any
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if dec.Decode(&body) == nil {
			g.Body, _ = json.Marshal(body) // sorted keys: their order means nothing
		} else {
			g.Body, _ = json.Marshal("not JSON: " + string(raw))
		}
		got.Requests = append(got.Requests, g)
		rep := serverReply{status: 500, body: `{"error":{"code":500,"message":"no more replies"}}`}
		if n < len(c.replies) {
			rep = c.replies[n]
		}
		n++
		w.Header().Set("Content-Type", "text/event-stream")
		for k, v := range rep.header {
			w.Header().Set(k, v)
		}
		if rep.status != 0 {
			w.WriteHeader(rep.status)
		}
		_, _ = io.WriteString(w, rep.body)
		w.(http.Flusher).Flush()
		if rep.cut {
			panic(http.ErrAbortHandler)
		}
	}))
	defer srv.Close()
	for k, v := range c.env {
		t.Setenv(k, v)
	}
	clean := func(s string) string {
		s, _, _ = strings.Cut(s, ". ClientConfig: ") // genai dumps its config, with pointers in it
		return short(strings.ReplaceAll(s, srv.URL, "http://SERVER"))
	}
	key := c.key
	switch key {
	case "":
		key = testKey
	case "-":
		key = ""
	}
	base := srv.URL + c.base
	if strings.Contains(c.base, "://") {
		base = c.base
	}
	fail := func(err error) goldenResult {
		e := &goldenError{Message: clean(err.Error()), Retryable: apiloop.Retryable(err)}
		var se *apiloop.StatusError
		if errors.As(err, &se) {
			e.Code, e.RetryAfterMS = se.Code, se.RetryAfter.Milliseconds()
		}
		if strings.Contains(err.Error(), testKey) {
			t.Errorf("the key is in the error: %v", err)
		}
		got.Error = e
		return got
	}
	p, err := Open(c.provider, key, base)
	if err != nil {
		return fail(err)
	}
	// no deadline on ctx, as in the helper: genai sends one as a header
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer time.AfterFunc(30*time.Second, cancel).Stop()
	started := time.Now()
	rep, err := func() (rep apiloop.Reply, err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("panic: %v", r)
			}
		}()
		return p.Stream(ctx, c.req, func(s string) { got.Text = append(got.Text, clean(s)) })
	}()
	srv.Close() // waits for the handler, so its requests are recorded
	if err != nil {
		return fail(err)
	}
	if at := rep.Usage.CacheExpiresAt; at != nil {
		got.Expires = at.Sub(started).Round(time.Minute).String()
		rep.Usage.CacheExpiresAt = nil
	}
	for i := range rep.Parts {
		rep.Parts[i].Text = clean(rep.Parts[i].Text)
		if tc := rep.Parts[i].ToolCall; tc != nil && !json.Valid(tc.Args) {
			b, _ := json.Marshal("INVALID JSON: " + string(tc.Args))
			tc.Args = b
		}
	}
	got.Parts, got.Stop, got.Usage = rep.Parts, rep.Stop, &rep.Usage
	return got
}

func TestGolden(t *testing.T) {
	groups := goldenCases()
	for _, group := range slices.Sorted(maps.Keys(groups)) {
		t.Run(group, func(t *testing.T) {
			path := filepath.Join("testdata", "golden", group+".json")
			want := map[string]json.RawMessage{}
			if !*update {
				b, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(b, &want); err != nil {
					t.Fatal(err)
				}
			}
			got := map[string]json.RawMessage{}
			for _, c := range groups[group] {
				if _, dup := got[c.name]; dup {
					t.Fatalf("two cases named %q", c.name)
				}
				t.Run(c.name, func(t *testing.T) {
					b := marshalGolden(t, c.run(t))
					got[c.name] = b
					if *update {
						return
					}
					var w bytes.Buffer
					_ = json.Indent(&w, want[c.name], "", " ")
					var g bytes.Buffer
					_ = json.Indent(&g, b, "", " ")
					if w.String() != g.String() {
						t.Errorf("want %s\ngot %s", w.String(), g.String())
					}
				})
			}
			if *update {
				b := marshalGolden(t, got)
				var out bytes.Buffer
				_ = json.Indent(&out, b, "", " ")
				out.WriteByte('\n')
				if err := os.WriteFile(path, out.Bytes(), 0o600); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func marshalGolden(t *testing.T, v any) json.RawMessage {
	t.Helper()
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	return bytes.TrimSpace(b.Bytes())
}
