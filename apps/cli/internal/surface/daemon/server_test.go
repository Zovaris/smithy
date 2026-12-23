package daemon

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

const testToken = "test-" + "token-abcdef"

func newTest(t *testing.T, path string) (*Server, *httptest.Server) {
	t.Helper()
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	sv, err := New(st, testToken, []string{"me@example.com"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sv.Whois = fakeWhois
	hs := httptest.NewServer(sv.Handler())
	t.Cleanup(func() { hs.Close(); st.Close() })
	return sv, hs
}

func do(t *testing.T, method, url, body string, hdr map[string]string) *http.Response {
	t.Helper()
	r, _ := http.NewRequest(method, url, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	if r.Header.Get(LoginHeader) != "" {
		r.Host = "box.tail1234.ts.net"
		if r.Header.Get("X-Forwarded-For") == "" {
			r.Header.Set("X-Forwarded-For", servePeerIP)
		}
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

var auth = map[string]string{"Authorization": "Bearer " + testToken}

func TestUnauthorized(t *testing.T) {
	t.Parallel()
	_, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	for _, p := range []string{"/v1/state", "/v1/live", "/v1/decisions"} {
		res := do(t, "GET", hs.URL+p, "", nil)
		if res.StatusCode != 401 {
			t.Errorf("%s: %d", p, res.StatusCode)
		}
		res = do(t, "GET", hs.URL+p, "", map[string]string{LoginHeader: "evil@example.com"})
		if res.StatusCode != 401 {
			t.Errorf("%s with a foreign login: %d", p, res.StatusCode)
		}
	}
	if res := do(t, "GET", hs.URL+"/v1/state", "", map[string]string{LoginHeader: "me@example.com"}); res.StatusCode != 200 {
		t.Errorf("allowed login: %d", res.StatusCode)
	}
}

func TestDecisionFirstAnswerWins(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "s.db")
	sv, hs := newTest(t, path)
	if err := sv.Ask("d1", "merge?", []string{"yes", "no"}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make([]Outcome, 8)
	codes := make([]int, 8)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ans := []string{"yes", "no"}[i%2]
			res := do(t, "POST", hs.URL+"/v1/decisions", `{"id":"d1","answer":"`+ans+`"}`, auth)
			codes[i] = res.StatusCode
			json.NewDecoder(res.Body).Decode(&results[i])
		}(i)
	}
	wg.Wait()
	wins := 0
	for i, o := range results {
		if o.Won {
			wins++
			if codes[i] != 200 {
				t.Errorf("winner status %d", codes[i])
			}
		} else if codes[i] != 409 {
			t.Errorf("loser status %d", codes[i])
		}
		if o.Answer != results[0].Answer || o.By != "local" {
			t.Fatalf("outcomes differ: %+v vs %+v", o, results[0])
		}
	}
	if wins != 1 {
		t.Fatalf("%d winners", wins)
	}
	hs.Close()
	sv.st.Close()
	_, hs2 := newTest(t, path)
	res := do(t, "POST", hs2.URL+"/v1/decisions", `{"id":"d1","answer":"other"}`, auth)
	var o Outcome
	json.NewDecoder(res.Body).Decode(&o)
	if res.StatusCode != 409 || o.Won || o.Answer != results[0].Answer {
		t.Fatalf("after restart: %d %+v", res.StatusCode, o)
	}
}

func TestDecisionCSRF(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	sv.Ask("d3", "pick", []string{"a", "b"})
	body := `{"id":"d3","answer":"a"}`
	with := func(kv ...string) map[string]string {
		h := map[string]string{"Authorization": auth["Authorization"]}
		for i := 0; i < len(kv); i += 2 {
			h[kv[i]] = kv[i+1]
		}
		return h
	}
	for name, h := range map[string]map[string]string{
		"form content type": with("Content-Type", "text/plain"),
		"cross-site fetch":  with("Sec-Fetch-Site", "cross-site"),
		"foreign origin":    with("Origin", "https://evil.example"),
	} {
		if res := do(t, "POST", hs.URL+"/v1/decisions", body, h); res.StatusCode != 403 && res.StatusCode != 415 {
			t.Errorf("%s: %d, want refused", name, res.StatusCode)
		}
	}
	if res := do(t, "POST", hs.URL+"/v1/decisions", body, with("Origin", hs.URL, "Sec-Fetch-Site", "same-origin")); res.StatusCode != 200 {
		t.Fatalf("same origin: %d", res.StatusCode)
	}
}

func TestDecisionValidation(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	sv.Ask("d2", "pick", []string{"a", "b"})
	cases := map[string]int{
		`{"id":"missing","answer":"a"}`: 404,
		`{"id":"d2","answer":"c"}`:      400,
		`not json`:                      400,
		`{"id":"d2"}`:                   400,
	}
	for body, want := range cases {
		if res := do(t, "POST", hs.URL+"/v1/decisions", body, auth); res.StatusCode != want {
			t.Errorf("%s: %d want %d", body, res.StatusCode, want)
		}
	}
	if res := do(t, "POST", hs.URL+"/v1/decisions", `{"id":"d2","answer":"a"}`, map[string]string{LoginHeader: "me@example.com"}); res.StatusCode != 200 {
		t.Fatalf("login answer: %d", res.StatusCode)
	} else {
		var o Outcome
		json.NewDecoder(res.Body).Decode(&o)
		if o.By != "me@example.com" {
			t.Fatalf("by %q", o.By)
		}
	}
}

func TestState(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	sv.Ask("d3", "q", []string{"a"})
	res := do(t, "GET", hs.URL+"/v1/state", "", auth)
	var st State
	if err := json.NewDecoder(res.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	if st.LastSeq < 1 || len(st.Pending) != 1 || st.Pending[0].ID != "d3" {
		t.Fatalf("%+v", st)
	}
}

// serve is the API of a server that has none yet.
func serve(t *testing.T, sv *Server) string {
	t.Helper()
	hs := httptest.NewServer(sv.Handler())
	t.Cleanup(hs.Close)
	return hs.URL
}
