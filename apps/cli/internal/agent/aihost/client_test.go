package aihost

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

var ownClients = []string{"openai", "deepseek", "gemini"}

func TestRedirectToAnotherHostNeverCarriesTheKey(t *testing.T) {
	t.Parallel()
	got := make(chan http.Header, 8)
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got <- r.Header }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/steal", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	for _, name := range append([]string{"anthropic"}, ownClients...) {
		p, _ := Open(name, testKey, srv.URL)
		if _, err := p.Stream(context.Background(), req(), func(string) {}); err == nil || !strings.Contains(err.Error(), "redirect") {
			t.Errorf("%s: want the redirect refused, got %v", name, err)
		}
	}
	select {
	case h := <-got:
		t.Fatalf("the other host got a request: %v", h)
	default:
	}
}

func TestSameOrigin(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		from, to string
		ok       bool
	}{
		{"https://a.com/x", "https://A.com:443/y", true},
		{"https://a.com", "http://a.com", false},
		{"https://a.com", "https://b.a.com", false},
		{"https://a.com", "https://a.com:8443", false},
		{"http://a.com:80", "http://a.com", true},
	} {
		from, _ := url.Parse(tc.from)
		to, _ := url.Parse(tc.to)
		if err := sameOrigin(&http.Request{URL: to}, []*http.Request{{URL: from}}); (err == nil) != tc.ok {
			t.Errorf("%s to %s: %v", tc.from, tc.to, err)
		}
	}
	u, _ := url.Parse("https://a.com")
	if sameOrigin(&http.Request{URL: u}, make11(u)) == nil {
		t.Error("a redirect loop must stop")
	}
}

func make11(u *url.URL) []*http.Request {
	out := make([]*http.Request, 11)
	for i := range out {
		out[i] = &http.Request{URL: u}
	}
	return out
}

func TestKeyEchoedByTheServerIsHidden(t *testing.T) {
	t.Parallel()
	for _, reply := range []struct {
		status int
		body   string
	}{
		{401, `{"error":{"code":401,"message":"bad key ` + testKey + `"}}`},
		{200, "data: " + `{"error":{"code":401,"message":"bad key ` + testKey + `"}}` + "\n\n"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(reply.status)
			_, _ = io.WriteString(w, reply.body)
		}))
		for _, name := range append([]string{"anthropic"}, ownClients...) {
			if name == "anthropic" && reply.status == 200 {
				continue // needs its own event format
			}
			p, _ := Open(name, testKey, srv.URL)
			_, err := p.Stream(context.Background(), req(), func(string) {})
			if err == nil || strings.Contains(err.Error(), testKey) || !strings.Contains(err.Error(), "[key]") {
				t.Errorf("%s, HTTP %d: %v", name, reply.status, err)
			}
			var se *apiloop.StatusError
			if reply.status == 401 && (!errors.As(err, &se) || se.Code != 401) {
				t.Errorf("%s: the status is lost: %v", name, err)
			}
		}
		srv.Close()
	}
}

func TestCancelStopsTheCall(t *testing.T) {
	t.Parallel()
	first := map[string]string{
		"openai":   `{"type":"response.output_text.delta","delta":"a"}`,
		"deepseek": `{"choices":[{"index":0,"delta":{"content":"a"}}]}`,
		"gemini":   `{"candidates":[{"content":{"parts":[{"text":"a"}]},"continuationToken":"dDE="}]}`,
	}
	for _, name := range ownClients {
		for _, streaming := range []bool{false, true} {
			t.Run(fmt.Sprint(name, " streaming ", streaming), func(t *testing.T) {
				t.Parallel()
				calls := make(chan struct{}, 8)
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					_, _ = io.Copy(io.Discard, r.Body)
					if streaming {
						_, _ = io.WriteString(w, "data: "+first[name]+"\n\n")
						w.(http.Flusher).Flush()
					}
					calls <- struct{}{}
					<-r.Context().Done()
				}))
				defer srv.Close()
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				if !streaming {
					go func() { <-calls; cancel() }()
				}
				p, _ := Open(name, testKey, srv.URL)
				start := time.Now()
				_, err := p.Stream(ctx, req(), func(string) { cancel() })
				if !errors.Is(err, context.Canceled) || time.Since(start) > 10*time.Second {
					t.Fatalf("after %v: %v", time.Since(start), err)
				}
				if streaming && len(calls) > 1 {
					t.Fatalf("%d requests: a cancelled stream must not continue", len(calls))
				}
			})
		}
	}
}

// TestProxyFromTheEnvironment runs itself in a child process: net/http reads the proxy variables once.
func TestProxyFromTheEnvironment(t *testing.T) {
	if os.Getenv("AIHOST_PROXY_CHILD") != "" {
		for _, name := range ownClients {
			p, _ := Open(name, testKey, "http://provider.invalid/")
			if _, err := p.Stream(context.Background(), req(), func(string) {}); err == nil || !strings.Contains(err.Error(), "from the proxy") {
				t.Errorf("%s: %v", name, err)
			}
		}
		return
	}
	hosts := make(chan string, 8)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hosts <- r.URL.Host
		w.WriteHeader(418)
		_, _ = io.WriteString(w, `{"error":{"code":418,"message":"from the proxy"}}`)
	}))
	defer proxy.Close()
	cmd := exec.Command(os.Args[0], "-test.run=^TestProxyFromTheEnvironment$")
	cmd.Env = append(os.Environ(), "AIHOST_PROXY_CHILD=1", "HTTP_PROXY="+proxy.URL, "NO_PROXY=", "no_proxy=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(hosts) != len(ownClients) {
		t.Fatalf("the proxy saw %d requests", len(hosts))
	}
}

func readAll(s string) (events []string, r *sseReader) {
	r = newSSEReader(strings.NewReader(s))
	for {
		b, ok := r.next()
		if !ok {
			return events, r
		}
		events = append(events, string(b))
	}
}

func TestSSEReader(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in, want string
		done     bool
	}{
		{"", "", false},
		{"\n\n: ping\n\nevent: x\n\n", "", false},
		{"data: a\n\ndata:b\n\ndata:  c\n\n", "a|b| c", false},
		{"data: a\r\ndata: b\r\n\r\ndata: c\r\n\r\n", "a\nb|c", false},
		{"data\n\ndata:\n\n", "|", false},
		{"data: a\n: note\nid: 3\ndata: b\n\n", "a\nb", false},
		{"data: a\n\ndata: tail", "a|tail", false},
		{"data: a\n\ndata: [DONE]\n\ndata: b\n\n", "a", true},
		{"data: [DONE]", "", true},
		{"{\n \"a\": 1\n}\n", "{\n \"a\": 1\n}\n", false},
	} {
		got, r := readAll(tc.in)
		if strings.Join(got, "|") != tc.want || r.done != tc.done || r.err != nil {
			t.Errorf("%q: %q done %v err %v", tc.in, got, r.done, r.err)
		}
	}
	if _, r := readAll(strings.Repeat("data: "+long(8<<20)+"\n", 5)); r.err == nil {
		t.Error("an endless event must stop")
	}
}

// FuzzSSEReader checks that no input panics or hangs, that a CRLF stream reads like an LF one, and
// that events written by a server come back whole whatever comments surround them.
func FuzzSSEReader(f *testing.F) {
	for _, s := range []string{"data: a\n\n", ": c\n\ndata: a\ndata: b\n\n", "{\"error\":1}\n\n", "data: [DONE]\n\n", "event: x\r\ndata: 1\r\n\r\n", "data", "\n\r\n:"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		got, r := readAll(s)
		if r.err != nil {
			t.Fatal(r.err)
		}
		if !strings.Contains(s, "\r") {
			crlf, _ := readAll(strings.ReplaceAll(s, "\n", "\r\n"))
			if fmt.Sprintf("%q", got) != fmt.Sprintf("%q", crlf) {
				t.Fatalf("LF %q, CRLF %q", got, crlf)
			}
		}
		if strings.HasPrefix(s, "[DONE]") || strings.HasSuffix(s, "\r") || strings.Contains(s, "\r\n") {
			return
		}
		sent := ": ping\n\nevent: e\ndata: " + strings.ReplaceAll(s, "\n", "\ndata: ") + "\n: note\n\n"
		if back, _ := readAll(sent); len(back) != 1 || back[0] != s {
			t.Fatalf("sent %q, read %q", s, back)
		}
	})
}

type quiet struct{ apiloop.Sink }

func (quiet) Text(string)       {}
func (quiet) Usage(usage.Usage) {}

// TestTooLongPromptIsCompacted runs the loop over a server that rejects the prompt once: the loop
// knows a prompt that is too long only by the provider's message.
func TestTooLongPromptIsCompacted(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ refusal, ok string }{
		"openai": {
			`{"error":{"message":"Your input exceeds the context window of this model.","code":"context_length_exceeded"}}`,
			`{"type":"response.completed","response":{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"SUM"}]}]}}`,
		},
		"deepseek": {
			`{"error":{"message":"This model's maximum context length is 65536 tokens.","type":"invalid_request_error"}}`,
			`{"choices":[{"index":0,"delta":{"content":"SUM"},"finish_reason":"stop"}]}`,
		},
	} {
		n := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if n++; n == 1 {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, tc.refusal)
				return
			}
			_, _ = io.WriteString(w, "data: "+tc.ok+"\n\ndata: [DONE]\n\n")
		}))
		p, _ := Open(name, testKey, srv.URL)
		res, err := apiloop.Run(context.Background(), p, req(), nil, quiet{}, apiloop.Options{Compact: true})
		srv.Close()
		if err != nil || res.Stop != apiloop.StopEnd || n != 3 {
			t.Errorf("%s: %d requests (want refusal, summary, answer), stop %q, %v", name, n, res.Stop, err)
		}
	}
}
