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
// the events the helper produced. chat, responses and gemini were recorded from the official SDKs
// (openai-go v3.111.0, genai v1.85.0) before our own clients replaced them, so they say what
// "unchanged" means and are never rewritten. Where ours differs on purpose the case matches one of
// deliberate below and ours.json holds our result.
var update = flag.Bool("update", false, "rewrite ours.json and anthropic.json in testdata/golden")

// difference is a deliberate change from what the SDKs did, for the cases of group ("" = all three)
// whose name starts with one of names.
type difference struct {
	group   string
	names   []string
	why     string
	wording bool // only the error's text may differ
}

var deliberate = []difference{
	{"", []string{"base URL: ://", "base URL: http://[::1", "base URL: ftp"}, "the text names the base URL, not an SDK function", true},
	{"", []string{"redirect without a location"}, "a 3xx that can't be followed is an HTTP error, not an empty reply", false},
	{"", []string{"framing: no blank line at the end", "framing: one newline at the end"}, "a complete last event counts without its blank line; openai-go dropped it, usage included", false},
	{"", []string{"framing: json array", "framing: bad json", "framing: empty data", "framing: cut connection"}, "the text doesn't name SDK types", true},
	{"", []string{"framing: error json without data", "framing: indented error json without data"}, "an error sent as plain JSON with HTTP 200 is reported; openai-go skipped it", false},
	{"", []string{"framing: nothing at all", "framing: html with status 200", "framing: one event then the end", "stream: ends without a finish reason", "stream: ends in the middle of a tool"},
		"a stream that ends early is an error, not a complete reply", false},
	{"chat", []string{"error: string error"}, "an error that is just a string keeps its HTTP status, so 429 and 5xx retry", false},
	{"responses", []string{"error: string error"}, "an error that is just a string keeps its HTTP status, so 429 and 5xx retry", false},
	{"chat", []string{"error: "}, "openai-go hides the provider's message; the loop needs it to compact a prompt that is too long", true},
	{"responses", []string{"error: "}, "openai-go hides the provider's message; the loop needs it to compact a prompt that is too long", true},
	{"chat", []string{"stream: duplicate keys"}, "encoding/json takes the last of two equal keys, openai-go the first; no provider sends any", false},
	{"chat", []string{"stream: error null mid-stream"}, "\"error\": null is no error", false},
	{"responses", []string{"stream: failed"}, "the code and message are in response.error; reading them from the event gave an empty text", true},
	{"responses", []string{"stream: tool with empty arguments", "stream: tool with object arguments", "stream: tool with null arguments"},
		"arguments that aren't a string became empty JSON, which the helper could not send", false},
	{"responses", []string{"stream: unknown items"}, "an output item we can't read no longer drops the others", false},
	{"gemini", []string{"request: model with", "request: no model"}, "the text doesn't name SDK functions", true},
	{"gemini", []string{"error: no code"}, "an error without a code takes the HTTP status, so 429 and 5xx retry", false},
	{"gemini", []string{"error: cut body"}, "the text doesn't name SDK functions", true},
	{"gemini", []string{"framing: comments", "framing: event, id and retry fields", "framing: data over two lines", "framing: done"}, "legal server-sent events genai rejected", false},
	{"gemini", []string{"stream: bad thought signature"}, "fields we don't use aren't checked", false},
	{"gemini", []string{"stream: other parts", "stream: candidates object"}, "genai or our code on top of it crashed", false},
	{"gemini", []string{"stream: usage string", "stream: usage float", "stream: text number"}, "the text doesn't name SDK functions", true},
	{"gemini", []string{"stream: error string mid-stream"}, "an error that is just a string is still an error", false},
	{"gemini", []string{"continuation: empty hops until it gives up", "continuation: cut then progress then empty"}, "a continued stream that never finishes is an error, not a complete reply", false},
}

func findDifference(group, name string) *difference {
	for i, d := range deliberate {
		if group != "anthropic" && (d.group == "" || d.group == group) &&
			slices.ContainsFunc(d.names, func(p string) bool { return strings.HasPrefix(name, p) }) {
			return &deliberate[i]
		}
	}
	return nil
}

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
	ours := readGolden(t, "ours")
	fresh := map[string]json.RawMessage{}
	for group, cases := range goldenCases() {
		want := readGolden(t, group)
		for _, c := range cases {
			id := group + "/" + c.name
			t.Run(id, func(t *testing.T) {
				got := marshalGolden(t, c.run(t))
				if *update && group == "anthropic" {
					want[c.name] = got
					return
				}
				if sameJSON(got, want[c.name]) {
					return
				}
				d := findDifference(group, c.name)
				if d == nil {
					t.Fatalf("differs from the SDK:\nwant %s\ngot  %s", want[c.name], got)
				}
				if d.wording && !sameJSON(withoutMessage(t, got), withoutMessage(t, want[c.name])) {
					t.Fatalf("more than the error's text differs from the SDK:\nwant %s\ngot  %s", want[c.name], got)
				}
				fresh[id] = got
				if !*update && !sameJSON(got, ours[id]) {
					t.Errorf("(%s)\nwant %s\ngot  %s", d.why, ours[id], got)
				}
				delete(ours, id)
			})
		}
		if *update && group == "anthropic" {
			writeGolden(t, group, want)
		}
	}
	if *update {
		writeGolden(t, "ours", fresh)
		return
	}
	for id := range ours {
		t.Errorf("ours.json has %q, which no longer differs from the SDK", id)
	}
}

func withoutMessage(t *testing.T, b json.RawMessage) json.RawMessage {
	t.Helper()
	var r goldenResult
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	if r.Error != nil {
		r.Error.Message = ""
	}
	return marshalGolden(t, r)
}

func sameJSON(a, b json.RawMessage) bool {
	var x, y bytes.Buffer
	return json.Compact(&x, a) == nil && json.Compact(&y, b) == nil && bytes.Equal(x.Bytes(), y.Bytes())
}

func readGolden(t *testing.T, name string) map[string]json.RawMessage {
	t.Helper()
	m := map[string]json.RawMessage{}
	b, err := os.ReadFile(filepath.Join("testdata", "golden", name+".json"))
	if err != nil {
		if *update {
			return m
		}
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func writeGolden(t *testing.T, name string, m map[string]json.RawMessage) {
	t.Helper()
	var out bytes.Buffer
	_ = json.Indent(&out, marshalGolden(t, m), "", " ")
	out.WriteByte('\n')
	if err := os.WriteFile(filepath.Join("testdata", "golden", name+".json"), out.Bytes(), 0o600); err != nil {
		t.Fatal(err)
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
