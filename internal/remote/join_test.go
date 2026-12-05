package remote

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestJoinStringRoundTrip(t *testing.T) {
	t.Parallel()
	j := Invite{Routes: []string{"https://box.tail1.ts.net", "http://100.64.0.9:7478"}, Code: "ABCD-2345", ID: "0123abcd", Name: "box"}
	s := j.String()
	if !strings.HasPrefix(s, "smithy://pair/") || strings.ContainsAny(s, " \n?&*'\"$;|<>()[]{}~!#") {
		t.Fatalf("one word a shell takes unquoted: %q", s)
	}
	got, err := ParseInvite(s, "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got.Routes, " ") != strings.Join(j.Routes, " ") || got.Code != j.Code || got.ID != j.ID || got.Name != j.Name {
		t.Fatalf("got %+v", got)
	}
}

func TestParseInviteForms(t *testing.T) {
	t.Parallel()
	j, err := ParseInvite("https://box.tail1.ts.net/", "abcd2345")
	if err != nil || j.Routes[0] != "https://box.tail1.ts.net" || j.Code != "ABCD-2345" || j.Name != "box" {
		t.Fatalf("a url and a code: %+v %v", j, err)
	}
	if j, err := ParseInvite("http://100.64.0.9:7478", ""); err != nil || j.Code != "" || j.Name != "100-64-0-9" {
		t.Fatalf("a bare url, no code yet: %+v %v", j, err)
	}
	if j, err := ParseInvite("ssh://me@box.lan:2222/", ""); err != nil || j.Routes[0] != "ssh://me@box.lan:2222" || j.Name != "box" || j.Code != "" {
		t.Fatalf("an ssh url: %+v %v", j, err)
	}
	if _, err := ParseInvite("ssh://me@box", "ABCD-2345"); err == nil || !strings.Contains(err.Error(), "no pairing code") {
		t.Fatalf("an ssh join takes no code: %v", err)
	}
	if _, err := ParseInvite("ssh://-oProxyCommand=x", ""); err == nil {
		t.Fatal("an option as the host is refused")
	}
	for _, bad := range []string{"", "smithy://pair/ABCD-2345", "smithy://other/A/b/c/https://x", "smithy://pair/A/b/c/ftp://x", "smithy://pair/A/b/c/", "nonsense"} {
		if _, err := ParseInvite(bad, ""); err == nil {
			t.Errorf("%q is refused", bad)
		}
	}
}

// fakeDaemon answers hello with id, pairs code to a token and serves /v1/setup to that token
// (or to anyone when open, as daemon.allow does behind tailscale serve).
func fakeDaemon(t *testing.T, id, code string, open bool) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/hello":
			json.NewEncoder(w).Encode(Hello{Smithy: true, Version: "0.30.0", ID: id})
		case "/v1/pair":
			var b struct{ Code string }
			json.NewDecoder(r.Body).Decode(&b)
			if b.Code != code {
				w.WriteHeader(http.StatusForbidden)
				w.Write([]byte(`{"error":"unknown or expired code"}`))
				return
			}
			w.Write([]byte(`{"token":"smd_dev"}`))
		case "/v1/setup":
			if !open && r.Header.Get("Authorization") != "Bearer smd_dev" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			w.Write([]byte(`{"agents":[]}`))
		default:
			w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestJoinPairsSavesAndMakesDefault(t *testing.T) {
	t.Parallel()
	d := fakeDaemon(t, "id1", "ABCD-2345", false)
	f := tmpStore(t)
	inv := Invite{Routes: []string{"http://127.0.0.1:1", d.URL}, Code: "ABCD-2345", ID: "id1", Name: "Box"}
	s, err := Join(context.Background(), f, inv, "laptop", true)
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "box" || s.URL != d.URL || s.Token != "smd_dev" || s.ID != "id1" || len(s.Routes) != 2 {
		t.Fatalf("the first route that answers, all routes kept: %+v", s)
	}
	l, _ := Load(f)
	if l.Default != "box" || len(l.Servers) != 1 {
		t.Fatalf("saved as default: %+v", l)
	}
	again := fakeDaemon(t, "id2", "WXYZ-2345", false)
	s2, err := Join(context.Background(), f, Invite{Routes: []string{again.URL}, Code: "WXYZ-2345", ID: "id2", Name: "box"}, "laptop", true)
	if err != nil || s2.Name != "box-2" {
		t.Fatalf("another daemon named box does not replace the first: %+v %v", s2, err)
	}
	s3, err := Join(context.Background(), f, Invite{Routes: []string{d.URL}, Code: "ABCD-2345", ID: "id1", Name: "box"}, "laptop", true)
	if err != nil || s3.Name != "box" {
		t.Fatalf("the same daemon again keeps its name: %+v %v", s3, err)
	}
}

func TestJoinRetriesATakenDeviceName(t *testing.T) {
	t.Parallel()
	var names []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/hello":
			json.NewEncoder(w).Encode(Hello{Smithy: true, ID: "id1"})
		case "/v1/pair":
			var b struct{ Name string }
			json.NewDecoder(r.Body).Decode(&b)
			names = append(names, b.Name)
			if b.Name == "laptop" {
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`{"error":"a device named \"laptop\" is already paired"}`))
				return
			}
			w.Write([]byte(`{"token":"smd_dev"}`))
		}
	}))
	t.Cleanup(srv.Close)
	s, err := Join(context.Background(), tmpStore(t), Invite{Routes: []string{srv.URL}, Code: "ABCD-2345", ID: "id1", Name: "box"}, "laptop", true)
	if err != nil || s.Token != "smd_dev" || strings.Join(names, " ") != "laptop laptop-2" {
		t.Fatalf("a machine joining again pairs as laptop-2: %v %v", names, err)
	}
}

func TestJoinRefusesAnotherDaemon(t *testing.T) {
	t.Parallel()
	d := fakeDaemon(t, "other", "ABCD-2345", false)
	_, err := Join(context.Background(), tmpStore(t), Invite{Routes: []string{d.URL}, Code: "ABCD-2345", ID: "id1", Name: "box"}, "laptop", true)
	if err == nil || !strings.Contains(err.Error(), "another") {
		t.Fatalf("the code never goes to a daemon with another id: %v", err)
	}
}

func TestJoinWithoutCode(t *testing.T) {
	t.Parallel()
	open := fakeDaemon(t, "id1", "X", true)
	if s, err := Join(context.Background(), tmpStore(t), Invite{Routes: []string{open.URL}, Name: "box"}, "laptop", true); err != nil || s.Token != "" {
		t.Fatalf("a daemon that lets this login in needs no code: %+v %v", s, err)
	}
	closed := fakeDaemon(t, "id1", "X", false)
	_, err := Join(context.Background(), tmpStore(t), Invite{Routes: []string{closed.URL}, Name: "box"}, "laptop", true)
	if !errors.Is(err, ErrNeedsCode) {
		t.Fatalf("401 asks for a code: %v", err)
	}
}

func TestJoinOffline(t *testing.T) {
	t.Parallel()
	_, err := Join(context.Background(), tmpStore(t), Invite{Routes: []string{"http://127.0.0.1:1"}, Code: "ABCD-2345", Name: "box"}, "laptop", true)
	if err == nil || !strings.Contains(err.Error(), "no route") {
		t.Fatalf("got %v", err)
	}
}

func TestProbeExplains401AndMovedDaemon(t *testing.T) {
	t.Parallel()
	d := fakeDaemon(t, "id1", "X", false)
	st := Probe(context.Background(), Server{Name: "box", URL: d.URL}, 0)
	if !st.Online || !strings.Contains(st.Err, "not paired") {
		t.Fatalf("401 says what to do: %+v", st)
	}
	st = Probe(context.Background(), Server{Name: "box", URL: d.URL, ID: "id9", Token: "smd_dev"}, 0)
	if !strings.Contains(st.Err, "another daemon") {
		t.Fatalf("a different id at the saved url is named: %+v", st)
	}
	st = Probe(context.Background(), Server{Name: "box", URL: "http://127.0.0.1:1", Routes: []string{"http://127.0.0.1:1", d.URL}, Token: "smd_dev"}, 0)
	if !st.Online || st.Err != "" || st.Server.URL != d.URL {
		t.Fatalf("a dead url falls back to the next route: %+v", st)
	}
}

func TestJoinCmd(t *testing.T) {
	t.Parallel()
	d := fakeDaemon(t, "id1", "ABCD-2345", false)
	f := tmpStore(t)
	var opened string
	run := func(ask string, args ...string) (int, string) {
		var out, errw strings.Builder
		e := Env{File: f, Out: &out, Err: &errw, Host: func() string { return "laptop" },
			Ask:  func(string) (string, error) { return ask, nil },
			Open: func(name string) int { opened = name; return 0 }}
		code := JoinCmd(args, e)
		return code, out.String() + errw.String()
	}
	if c, o := run("", Invite{Routes: []string{d.URL}, Code: "ABCD-2345", Name: "box"}.String()); c != 0 || !strings.Contains(o, "joined box") || opened != "box" {
		t.Fatalf("%d %s (opened %q)", c, o, opened)
	}
	if _, o := run("", d.URL, "abcd2345"); strings.Contains(o, "smd_dev") {
		t.Fatal("join never prints the token")
	}
	if c, o := run("abcd-2345", d.URL); c != 0 || !strings.Contains(o, "joined") {
		t.Fatalf("a url without a code asks for one: %d %s", c, o)
	}
	if c, o := run("", d.URL); c != 1 || !strings.Contains(o, "pairing code") {
		t.Fatalf("no answer to the code prompt: %d %s", c, o)
	}
	if c, _ := run(""); c != 2 {
		t.Fatal("no argument is a usage error")
	}
}
