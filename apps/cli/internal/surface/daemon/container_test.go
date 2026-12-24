package daemon

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// containerOrigin is a page origin listed in daemon.origins for the container tests.
const containerOrigin = "https://app.smithy.test"

// newContainerTest serves the container handler on a real every-interface listener (ListenAll),
// the one a published container port reaches. Requests go to 127.0.0.1, so the Host is loopback.
// It returns the server (to pair devices on it) and the base URL.
func newContainerTest(t *testing.T) (sv *Server, base string) {
	t.Helper()
	sv, _ = newTest(t, filepath.Join(t.TempDir(), "s.db"))
	sv.Origins = []string{containerOrigin}
	ln, err := ListenAll(0, testToken)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: sv.ContainerHandler()}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return sv, "http://127.0.0.1:" + port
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

// containerDo sends one request with extra headers to base (a 127.0.0.1 listener) and returns the
// response, whose body is already closed.
func containerDo(t *testing.T, base, method, path string, hdr map[string]string) *http.Response {
	t.Helper()
	r, _ := http.NewRequest(method, base+path, nil)
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res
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
	_, base := newContainerTest(t)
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
		{"daemon token from a non-loopback Host", "GET", "/v1/servers", testToken, "203.0.113.7:7477", 403},
		{"daemon token from a loopback Host", "GET", "/v1/servers", testToken, "localhost:7477", 200},
		{"daemon token on loopback 127.0.0.1", "GET", "/v1/servers", testToken, "", 200},
		{"update with the daemon token is refused", "POST", "/v1/update", testToken, "localhost:7477", 403},
		{"update without a token is refused", "POST", "/v1/update", "", "", 403},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := containerReq(t, c.method, base+c.path, c.token, c.host); got != c.want {
				t.Fatalf("%s %s: got %d, want %d", c.method, c.path, got, c.want)
			}
		})
	}
}

// TestContainerOptionsNeedDaemonToken: an OPTIONS is exempt only as a true CORS preflight (it names
// the method it will send, from a listed origin). Any other OPTIONS, and every paired-device token,
// is refused on the container listener, as a method-less route would otherwise serve it.
func TestContainerOptionsNeedDaemonToken(t *testing.T) {
	t.Parallel()
	sv, base := newContainerTest(t)
	devTok, _ := pairDevice(t, sv, "laptop", ScopeRW)
	preflight := map[string]string{"Origin": containerOrigin, "Access-Control-Request-Method": "GET"}
	unlisted := map[string]string{"Origin": "https://evil.test", "Access-Control-Request-Method": "POST"}
	cases := []struct {
		name, method, path string
		hdr                map[string]string
		want               int
	}{
		{"OPTIONS without ACRM and a paired device token on a method-less route", "OPTIONS", "/v1/servers/x/y", bearer(devTok), 401},
		{"OPTIONS without ACRM and a paired device token on the tailnet route", "OPTIONS", "/v1/remote/tailnet", bearer(devTok), 401},
		{"OPTIONS without ACRM and no token", "OPTIONS", "/v1/servers/x/y", nil, 401},
		{"OPTIONS without ACRM and no token on a plain route", "OPTIONS", "/v1/servers", nil, 401},
		{"paired device GET /v1/servers", "GET", "/v1/servers", bearer(devTok), 401},
		{"true preflight from a listed origin needs no token", "OPTIONS", "/v1/servers/x/y", preflight, 204},
		{"preflight from an unlisted origin needs the token", "OPTIONS", "/v1/servers/x/y", unlisted, 401},
		{"GET /v1/hello stays public", "GET", "/v1/hello", nil, 200},
		{"daemon token GET /v1/servers", "GET", "/v1/servers", bearer(testToken), 200},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := containerDo(t, base, c.method, c.path, c.hdr).StatusCode; got != c.want {
				t.Fatalf("%s %s: got %d, want %d", c.method, c.path, got, c.want)
			}
		})
	}
}

// TestContainerOptionsWithDaemonTokenMatchesLoopback: with the daemon token and a loopback Host, an
// OPTIONS on a method-less route is handled as it is on the loopback listener.
func TestContainerOptionsWithDaemonTokenMatchesLoopback(t *testing.T) {
	t.Parallel()
	sv, base := newContainerTest(t)
	loop := httptest.NewServer(sv.Handler())
	t.Cleanup(loop.Close)
	for _, path := range []string{"/v1/servers/x/y", "/v1/remote/tailnet"} {
		got := containerDo(t, base, "OPTIONS", path, bearer(testToken)).StatusCode
		want := containerDo(t, loop.URL, "OPTIONS", path, bearer(testToken)).StatusCode
		if got == http.StatusUnauthorized || got == http.StatusForbidden {
			t.Fatalf("OPTIONS %s with the daemon token: got %d", path, got)
		}
		if got != want {
			t.Fatalf("OPTIONS %s: container %d, loopback %d", path, got, want)
		}
	}
}

// TestContainerPreflightAnswersWithoutToken: a true preflight from a listed origin is answered by
// the CORS handling itself, with the origin echoed and no route reached.
func TestContainerPreflightAnswersWithoutToken(t *testing.T) {
	t.Parallel()
	_, base := newContainerTest(t)
	res := containerDo(t, base, "OPTIONS", "/v1/servers", map[string]string{
		"Origin": containerOrigin, "Access-Control-Request-Method": "POST", "Access-Control-Request-Headers": "authorization, content-type",
	})
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("preflight: got %d, want 204", res.StatusCode)
	}
	if got := res.Header.Get("Access-Control-Allow-Origin"); got != containerOrigin {
		t.Fatalf("Access-Control-Allow-Origin = %q, want %q", got, containerOrigin)
	}
}

// routeTable writes a /proc/net/route whose default gateway is gw (none when empty) and returns its path.
func routeTable(t *testing.T, gw string) string {
	t.Helper()
	b := "Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT\n"
	hex := func(ip string) string {
		return fmt.Sprintf("%08X", binary.NativeEndian.Uint32(net.ParseIP(ip).To4()))
	}
	if gw != "" {
		b += "eth0\t00000000\t" + hex(gw) + "\t0003\t0\t0\t0\t00000000\t0\t0\t0\n"
	}
	b += "eth0\t" + hex("172.17.0.0") + "\t00000000\t0001\t0\t0\t0\t" + hex("255.255.0.0") + "\t0\t0\t0\n"
	f := filepath.Join(t.TempDir(), "route")
	if err := os.WriteFile(f, []byte(b), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

// TestContainerPortServesTheDockerHostOnly: the port is plain HTTP, so a request that crossed a
// network is refused on every route, the daemon token or not, and one from the Docker host is served.
func TestContainerPortServesTheDockerHostOnly(t *testing.T) {
	t.Parallel()
	const gw, lan, sibling = "172.17.0.1", "192.168.1.20", "172.17.0.9"
	cases := []struct {
		name, peer, host, gateway, proxies string
		want                               int
	}{
		{"inside the container", "127.0.0.1", "127.0.0.1:7477", gw, "", 200},
		{"the host's 127.0.0.1, through the bridge", gw, "127.0.0.1:7477", gw, "", 200},
		{"the host's localhost on another port", gw, "localhost:17477", gw, "", 200},
		{"the host's LAN address, where Docker hides the peer", gw, "192.168.1.5:7477", gw, "", 403},
		{"the host by name", gw, "nas.local:7477", gw, "", 403},
		{"a LAN peer with a forged Host", lan, "127.0.0.1:7477", gw, "", 403},
		{"a LAN peer", lan, "192.168.1.5:7477", gw, "", 403},
		{"another container", sibling, "127.0.0.1:7477", gw, "", 403},
		{"no gateway", gw, "127.0.0.1:7477", "", "", 403},
		{"a listed proxy", sibling, "localhost", gw, sibling, 200},
		{"a listed proxy that keeps the public Host", sibling, "smithy.example.com", gw, sibling, 403},
		{"a peer that is not the listed proxy", lan, "localhost", gw, sibling, 403},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sv, _ := newTest(t, filepath.Join(t.TempDir(), "s.db"))
			sv.routeFile = routeTable(t, c.gateway)
			var err error
			if sv.TrustedProxies, err = TrustedProxyList(c.proxies); err != nil {
				t.Fatal(err)
			}
			for _, path := range []string{"/v1/hello", "/v1/servers", "/"} {
				r := httptest.NewRequest("GET", path, nil)
				r.RemoteAddr, r.Host = net.JoinHostPort(c.peer, "40000"), c.host
				r.Header.Set("Authorization", "Bearer "+testToken)
				w := httptest.NewRecorder()
				sv.ContainerHandler().ServeHTTP(w, r)
				if w.Code != c.want {
					t.Errorf("%s: got %d, want %d", path, w.Code, c.want)
				}
				if c.want == 403 && !strings.Contains(w.Body.String(), "smithy remote on --tailnet") {
					t.Errorf("%s: the refusal names no safe way in: %q", path, w.Body.String())
				}
			}
		})
	}
}

func TestDefaultGateways(t *testing.T) {
	t.Parallel()
	if got := defaultGateways(filepath.Join(t.TempDir(), "none")); got != nil {
		t.Fatalf("no route table: %v", got)
	}
	if got := defaultGateways(routeTable(t, "")); got != nil {
		t.Fatalf("no default route: %v", got)
	}
	if got := defaultGateways(routeTable(t, "172.19.0.1")); len(got) != 1 || got[0].String() != "172.19.0.1" {
		t.Fatalf("got %v, want 172.19.0.1", got)
	}
}

// A browser cannot send the token on a WebSocket, so the web app opens the live channel with a ticket.
func TestContainerLiveChannelTakesATicketOfTheToken(t *testing.T) {
	t.Parallel()
	sv, base := newContainerTest(t)
	open := func(ticket string) int {
		return containerDo(t, base, "GET", "/v1/live?ticket="+ticket, map[string]string{"Connection": "Upgrade", "Upgrade": "websocket",
			"Sec-WebSocket-Version": "13", "Sec-WebSocket-Key": "dGhlIHNhbXBsZSBub25jZQ==", "Origin": base}).StatusCode
	}
	r, _ := http.NewRequest("POST", base+"/v1/live/ticket", strings.NewReader("{}"))
	r.Header.Set("Authorization", "Bearer "+testToken)
	r.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var got struct{ Ticket string }
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil || got.Ticket == "" {
		t.Fatalf("no ticket: %d %v", res.StatusCode, err)
	}
	if c := open(got.Ticket); c != 101 {
		t.Errorf("a ticket of the token: %d", c)
	}
	if c := open(got.Ticket); c != 401 {
		t.Errorf("the same ticket again: %d", c)
	}
	sv.auth.mu.Lock()
	sv.auth.tickets["phone"] = ticket{who: "device:phone", scope: ScopeRW, host: strings.TrimPrefix(base, "http://"), exp: time.Now().Add(time.Minute)}
	sv.auth.mu.Unlock()
	for _, bad := range []string{"", "made-up", "phone"} {
		if c := open(bad); c != 401 {
			t.Errorf("ticket %q: %d", bad, c)
		}
	}
	if c := containerDo(t, base, "GET", "/v1/sessions?ticket="+got.Ticket, nil).StatusCode; c != 401 {
		t.Errorf("a ticket on another route: %d", c)
	}
}
