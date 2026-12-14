package daemon

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
)

func TestOriginList(t *testing.T) {
	t.Parallel()
	got, err := OriginList(" https://pwa.example , https://app.example:8443,http://localhost:5173")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"https://pwa.example", "https://app.example:8443", "http://localhost:5173"}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%v, want %v", got, want)
		}
	}
	if l, err := OriginList(""); err != nil || l != nil {
		t.Fatalf("empty: %v %v", l, err)
	}
	for _, bad := range []string{"*", "https://*.example", "http://pwa.example", "https://pwa.example/app", "pwa.example", "https://pwa.example?x=1", "ftp://pwa.example"} {
		if _, err := OriginList(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestCORSAllowlist(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	sv.Origins = []string{"https://pwa.example"}
	sv.Ask("d1", "pick", []string{"a", "b"})

	pre := do(t, "OPTIONS", hs.URL+"/v1/decisions", "", map[string]string{"Origin": "https://pwa.example", "Access-Control-Request-Method": "POST", "Access-Control-Request-Headers": "authorization, content-type"})
	if pre.StatusCode != 204 {
		t.Fatalf("preflight %d", pre.StatusCode)
	}
	h := pre.Header
	if h.Get("Access-Control-Allow-Origin") != "https://pwa.example" || h.Get("Access-Control-Allow-Credentials") != "" || h.Get("Vary") != "Origin" {
		t.Fatalf("preflight headers %v", h)
	}
	if h.Get("Access-Control-Allow-Headers") != "Authorization, Content-Type, X-Smithy-Version" {
		t.Fatalf("allow headers %q", h.Get("Access-Control-Allow-Headers"))
	}

	res := do(t, "POST", hs.URL+"/v1/decisions", `{"id":"d1","answer":"a"}`, map[string]string{"Authorization": auth["Authorization"], "Origin": "https://pwa.example", "Sec-Fetch-Site": "cross-site"})
	if res.StatusCode != 200 || res.Header.Get("Access-Control-Allow-Origin") != "https://pwa.example" {
		t.Fatalf("allowed origin write: %d %v", res.StatusCode, res.Header)
	}
	if res := do(t, "GET", hs.URL+"/v1/hello", "", map[string]string{"Origin": "https://pwa.example"}); res.Header.Get("Access-Control-Allow-Origin") != "https://pwa.example" {
		t.Fatalf("hello has no CORS: %v", res.Header)
	}

	for name, o := range map[string]string{"other": "https://evil.example", "suffix": "https://pwa.example.evil", "scheme": "http://pwa.example", "null": "null"} {
		pre := do(t, "OPTIONS", hs.URL+"/v1/decisions", "", map[string]string{"Origin": o, "Access-Control-Request-Method": "POST"})
		if pre.Header.Get("Access-Control-Allow-Origin") != "" || pre.StatusCode == 204 {
			t.Errorf("%s preflight allowed: %d %v", name, pre.StatusCode, pre.Header)
		}
		res := do(t, "POST", hs.URL+"/v1/decisions", `{"id":"d1","answer":"b"}`, map[string]string{"Authorization": auth["Authorization"], "Origin": o})
		if res.StatusCode != 403 || res.Header.Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s write: %d %v", name, res.StatusCode, res.Header)
		}
	}
	if res := do(t, "GET", hs.URL+"/v1/state", "", map[string]string{"Origin": "https://pwa.example"}); res.StatusCode != 401 || res.Header.Get("Access-Control-Allow-Origin") != "https://pwa.example" {
		t.Fatalf("an allowed origin still needs the token: %d", res.StatusCode)
	}
}

func TestCORSOffByDefault(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	sv.Ask("d1", "pick", []string{"a"})
	pre := do(t, "OPTIONS", hs.URL+"/v1/decisions", "", map[string]string{"Origin": "https://pwa.example", "Access-Control-Request-Method": "POST"})
	if pre.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("CORS without daemon.origins: %v", pre.Header)
	}
	res := do(t, "POST", hs.URL+"/v1/decisions", `{"id":"d1","answer":"a"}`, map[string]string{"Authorization": auth["Authorization"], "Origin": "https://pwa.example"})
	if res.StatusCode != 403 {
		t.Fatalf("foreign origin: %d", res.StatusCode)
	}
}

func TestLiveAllowedOrigin(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	sv.Origins = []string{"https://pwa.example"}
	c, err := liveDial(t, hs.URL, "?ticket="+ticketFor(t, hs.URL, auth), http.Header{"Origin": {"https://pwa.example"}})
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	if _, err := liveDial(t, hs.URL, "?ticket="+ticketFor(t, hs.URL, auth), http.Header{"Origin": {"https://evil.example"}}); err == nil {
		t.Fatal("foreign origin accepted")
	}
}

func TestStateAPIVersion(t *testing.T) {
	t.Parallel()
	_, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	var st State
	res := do(t, "GET", hs.URL+"/v1/state", "", auth)
	if err := json.NewDecoder(res.Body).Decode(&st); err != nil || st.API != APIVersion || APIVersion < 1 {
		t.Fatalf("api %d %v", st.API, err)
	}
}
