package daemon

import (
	"net"
	"net/http"
	"path/filepath"
	"testing"
)

// newContainerTest serves the container handler on a real every-interface listener (ListenAll),
// the one a published container port reaches. Requests go to 127.0.0.1, so the Host is loopback.
func newContainerTest(t *testing.T) (base string) {
	t.Helper()
	sv, _ := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	ln, err := ListenAll(0, testToken)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: sv.ContainerHandler()}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return "http://127.0.0.1:" + port
}

// containerReq sends one request with an optional bearer token and Host (empty: the client's own).
func containerReq(t *testing.T, method, url, token, host string) int {
	t.Helper()
	r, _ := http.NewRequest(method, url, nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if host != "" {
		r.Host = host
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

func TestListenAllRefusesWithoutToken(t *testing.T) {
	t.Parallel()
	if ln, err := ListenAll(0, ""); err == nil {
		ln.Close()
		t.Fatal("ListenAll bound every interface with no daemon token")
	}
	ln, err := ListenAll(0, testToken)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	host, _, _ := net.SplitHostPort(ln.Addr().String())
	if ip := net.ParseIP(host); ip == nil || !ip.IsUnspecified() {
		t.Fatalf("ListenAll bound %s, want every interface", ln.Addr())
	}
}

func TestListenAllOptIn(t *testing.T) {
	t.Setenv(ListenAllEnv, "")
	if ListenAllOn() {
		t.Fatal("unset env opts in to every interface")
	}
	for _, v := range []string{"0", "true", "yes", " 1"} {
		t.Setenv(ListenAllEnv, v)
		if ListenAllOn() {
			t.Fatalf("%s=%q opts in; only \"1\" does", ListenAllEnv, v)
		}
	}
	t.Setenv(ListenAllEnv, "1")
	if !ListenAllOn() {
		t.Fatalf("%s=1 does not opt in", ListenAllEnv)
	}
}

// TestContainerListenerNeedsToken: every route on the non-loopback listener but hello needs the
// daemon token (401 without it), and the token only counts with a loopback Host.
func TestContainerListenerNeedsToken(t *testing.T) {
	t.Parallel()
	base := newContainerTest(t)
	cases := []struct {
		name, method, path, token, host string
		want                            int
	}{
		{"hello without a token is public, as on loopback", "GET", "/v1/hello", "", "", 200},
		{"API route without a token", "GET", "/v1/servers", "", "", 401},
		{"API route with a wrong token", "GET", "/v1/servers", "not-the-token", "", 401},
		{"pairing code without a token", "POST", "/v1/pair/code", "", "", 401},
		{"pairing redeem without a token", "POST", "/v1/pair", "", "", 401},
		{"webhook without a token", "POST", "/v1/hooks/github", "", "", 401},
		{"devices list without a token", "GET", "/v1/devices", "", "", 401},
		{"daemon token from a non-loopback Host", "GET", "/v1/servers", testToken, "203.0.113.7:7477", 401},
		{"daemon token from a loopback Host", "GET", "/v1/servers", testToken, "localhost:7477", 200},
		{"daemon token on loopback 127.0.0.1", "GET", "/v1/servers", testToken, "", 200},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := containerReq(t, c.method, base+c.path, c.token, c.host); got != c.want {
				t.Fatalf("%s %s: got %d, want %d", c.method, c.path, got, c.want)
			}
		})
	}
}
