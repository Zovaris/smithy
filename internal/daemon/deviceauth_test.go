package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// servePeerIP is the tailnet address tailscale serve names in X-Forwarded-For in tests; fakeWhois
// says it belongs to me@example.com.
const servePeerIP = "100.64.0.9"

func fakeWhois(_ context.Context, ip string) (string, error) {
	if ip == servePeerIP {
		return "Me@Example.com", nil
	}
	return "", errors.New("no such peer")
}

// pairDevice pairs a device with scope on sv and returns its token and id.
func pairDevice(t *testing.T, sv *Server, name, scope string) (string, string) {
	t.Helper()
	if sv.Pair == nil {
		sv.Pair = &Pairing{File: filepath.Join(t.TempDir(), "devices.json")}
	}
	c, _ := sv.Pair.NewScopedCode(scope)
	tok, err := sv.Pair.Redeem(c, name)
	if err != nil {
		t.Fatal(err)
	}
	d, ok := sv.Pair.Lookup(tok)
	if !ok || d.Scope != scope || len(d.ID) != 8 {
		t.Fatalf("%+v %v", d, ok)
	}
	return tok, d.ID
}

func bearer(tok string) map[string]string { return map[string]string{"Authorization": "Bearer " + tok} }

func status(t *testing.T, res *http.Response) (int, string) {
	t.Helper()
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestDeviceScopes(t *testing.T) {
	sv, u, _ := sessionTest(t, okRun)
	rw, _ := pairDevice(t, sv, "laptop", ScopeRW)
	ro, _ := pairDevice(t, sv, "screen", ScopeRO)
	dir := t.TempDir()
	for _, tok := range []string{rw, ro} {
		if code, b := status(t, do(t, "GET", u+"/v1/state", "", bearer(tok))); code != 200 {
			t.Fatalf("a device reads: %d %s", code, b)
		}
		if code, b := status(t, do(t, "GET", u+"/v1/fs?dir="+dir, "", bearer(tok))); code != 200 {
			t.Fatalf("a device browses the disk: %d %s", code, b)
		}
	}
	if code, b := status(t, do(t, "POST", u+"/v1/projects", `{"dir":"`+dir+`"}`, bearer(rw))); code != 200 {
		t.Fatalf("an rw device adds a project: %d %s", code, b)
	}
	for _, c := range [][3]string{{"POST", "/v1/projects", `{"dir":"` + dir + `"}`}, {"PUT", "/v1/auto", `{}`}, {"DELETE", "/v1/memory/x", ""}, {"POST", "/v1/sessions", `{}`}} {
		code, b := status(t, do(t, c[0], u+c[1], c[2], bearer(ro)))
		if code != 403 || !strings.Contains(b, "read-only") {
			t.Fatalf("an ro device is refused %s %s: %d %s", c[0], c[1], code, b)
		}
	}
	if code, b := status(t, do(t, "POST", u+"/v1/live/ticket", `{}`, bearer(ro))); code != 200 {
		t.Fatalf("an ro device gets a live ticket: %d %s", code, b)
	}
	for _, tok := range []string{rw, ro} {
		if code, _ := status(t, do(t, "GET", u+"/v1/devices", "", bearer(tok))); code != 403 {
			t.Fatalf("the device list is the owner's: %d", code)
		}
		if code, _ := status(t, do(t, "POST", u+"/v1/pair/code", `{}`, bearer(tok))); code != 403 {
			t.Fatalf("a device cannot mint codes: %d", code)
		}
	}
}

func TestDeviceTokenOnEveryFront(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	tok, _ := pairDevice(t, sv, "laptop", ScopeRW)
	get := func(host, cred string) int {
		r, _ := http.NewRequest("GET", hs.URL+"/v1/state", nil)
		r.Host = host
		r.Header.Set("Authorization", "Bearer "+cred)
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if c := get("box.tail1234.ts.net", tok); c != 200 {
		t.Fatalf("a device token through tailscale serve: %d", c)
	}
	if c := get("box.tail1234.ts.net", testToken); c != 401 {
		t.Fatalf("the daemon token stays on loopback: %d", c)
	}
	if c := get("evil.example", tok); c != 401 {
		t.Fatalf("an unknown Host is refused: %d", c)
	}
	remote := httptest.NewServer(sv.RemoteHandler())
	defer remote.Close()
	if code, _ := status(t, do(t, "GET", remote.URL+"/v1/state", "", bearer(tok))); code != 200 {
		t.Fatalf("a device token on daemon.listen: %d", code)
	}
	if code, _ := status(t, do(t, "GET", remote.URL+"/v1/state", "", auth)); code != 401 {
		t.Fatalf("the daemon token on daemon.listen: %d", code)
	}
}

func TestTailscaleLoginNeedsWhois(t *testing.T) {
	t.Parallel()
	_, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	cases := []struct {
		xff  string
		want int
	}{
		{servePeerIP, 200},
		{"100.64.0.10", 401},             // whois names someone else
		{"8.8.8.8", 401},                 // not a tailnet peer
		{"junk", 401},                    // not an address
		{"1.2.3.4, " + servePeerIP, 200}, // tailscale serve's own entry is the last
		{servePeerIP + ", 100.64.0.10", 401},
	}
	for _, c := range cases {
		code, b := status(t, do(t, "GET", hs.URL+"/v1/state", "", map[string]string{LoginHeader: "me@example.com", "X-Forwarded-For": c.xff}))
		if code != c.want {
			t.Errorf("xff %q: %d %s", c.xff, code, b)
		}
	}
	if code, _ := status(t, do(t, "GET", hs.URL+"/v1/state", "", map[string]string{LoginHeader: "other@example.com"})); code != 401 {
		t.Errorf("a login outside daemon.allow: %d", code)
	}
	r, _ := http.NewRequest("GET", hs.URL+"/v1/state", nil)
	r.Header.Set(LoginHeader, "me@example.com")
	r.Header.Set("X-Forwarded-For", servePeerIP)
	if code, _ := status(t, mustDo(t, r)); code != 401 {
		t.Errorf("the login header on a loopback Host: %d", code)
	}
}

func mustDo(t *testing.T, r *http.Request) *http.Response {
	t.Helper()
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func ticketFor(t *testing.T, base string, hdr map[string]string) string {
	t.Helper()
	res := do(t, "POST", base+"/v1/live/ticket", `{}`, hdr)
	defer res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("ticket: %d %q", res.StatusCode, res.Header.Get("Cache-Control"))
	}
	var b struct {
		Ticket    string `json:"ticket"`
		ExpiresIn int    `json:"expires_in"`
	}
	if err := json.NewDecoder(res.Body).Decode(&b); err != nil || len(b.Ticket) != 32 || b.ExpiresIn != 30 {
		t.Fatalf("%+v %v", b, err)
	}
	return b.Ticket
}

func TestLiveTicketIsSingleUseShortAndBound(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	tk := ticketFor(t, hs.URL, auth)
	c, err := liveDial(t, hs.URL, "?ticket="+tk, nil)
	if err != nil {
		t.Fatalf("a fresh ticket opens the live channel: %v", err)
	}
	c.Close()
	if _, err := liveDial(t, hs.URL, "?ticket="+tk, nil); err == nil {
		t.Fatal("a ticket works once")
	}
	if _, err := liveDial(t, hs.URL, "?ticket=nope", nil); err == nil {
		t.Fatal("an unknown ticket is refused")
	}
	old := ticketFor(t, hs.URL, auth)
	sv.auth.mu.Lock()
	tkt := sv.auth.tickets[old]
	tkt.exp = time.Now().Add(-time.Second)
	sv.auth.tickets[old] = tkt
	sv.auth.mu.Unlock()
	if _, err := liveDial(t, hs.URL, "?ticket="+old, nil); err == nil {
		t.Fatal("an expired ticket is refused")
	}
	other := ticketFor(t, hs.URL, auth)
	r := httptest.NewRequest("GET", "/v1/live?ticket="+other, nil)
	r.Host = "localhost:1"
	if _, ok, used := sv.redeemTicket(r); !used || ok {
		t.Fatal("a ticket works only on the Host it was asked on")
	}
	if strings.Contains(r.URL.RawQuery, "ticket") {
		t.Fatal("the ticket leaves the URL")
	}
	if code, _ := status(t, do(t, "POST", hs.URL+"/v1/live/ticket", `{}`, nil)); code != 401 {
		t.Fatal("a ticket needs a credential")
	}
	if code, _ := status(t, do(t, "POST", hs.URL+"/v1/live/ticket", `{}`, map[string]string{"Authorization": "Bearer " + testToken, "Origin": "http://evil.example"})); code != 403 {
		t.Fatal("a foreign page cannot mint a ticket")
	}
}

func TestLiveQueryTokenIsDeprecated(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	for range 2 {
		c, err := liveDial(t, hs.URL, "?token="+testToken, nil)
		if err != nil {
			t.Fatalf("?token= still works in v0.30: %v", err)
		}
		c.Close()
	}
	sv.auth.mu.Lock()
	warned := sv.auth.warned
	sv.auth.mu.Unlock()
	if !warned {
		t.Fatal("?token= logs a deprecation line")
	}
	c, err := liveDial(t, hs.URL, "?ticket="+ticketFor(t, hs.URL, auth)+"&token=wrong", nil)
	if err != nil {
		t.Fatalf("a ticket wins over a stray token: %v", err)
	}
	c.Close()
}

func TestRevokeClosesTheDevicesLiveSocket(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	tok, id := pairDevice(t, sv, "phone", ScopeRO)
	keep, _ := pairDevice(t, sv, "laptop", ScopeRW)
	c, err := liveDial(t, hs.URL, "?ticket="+ticketFor(t, hs.URL, bearer(tok)), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	k, err := liveDial(t, hs.URL, "?ticket="+ticketFor(t, hs.URL, bearer(keep)), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	if code, b := status(t, do(t, "DELETE", hs.URL+"/v1/devices/"+id, "", auth)); code != 200 {
		t.Fatalf("revoke: %d %s", code, b)
	}
	if _, err := c.Read(time.Now().Add(3 * time.Second)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("the revoked device's socket closes: %v", err)
	}
	_ = k.WriteText([]byte(`{"id":1,"method":"ping"}`))
	if _, err := k.Read(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatalf("other devices stay connected: %v", err)
	}
	if code, _ := status(t, do(t, "GET", hs.URL+"/v1/state", "", bearer(tok))); code != 401 {
		t.Fatalf("the revoked token: %d", code)
	}
}

func TestRevokeFromTheCLIClosesSocketsOnTheNextTick(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	tok, _ := pairDevice(t, sv, "phone", ScopeRW)
	c, err := liveDial(t, hs.URL, "?ticket="+ticketFor(t, hs.URL, bearer(tok)), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	other := &Pairing{File: sv.Pair.File}
	if _, err := other.Revoke("phone"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go sv.WatchDevices(ctx, 20*time.Millisecond)
	if _, err := c.Read(time.Now().Add(3 * time.Second)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("the socket closes: %v", err)
	}
}

func TestRevokedDeviceStaysOutWhenItsNameIsReused(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	tok, _ := pairDevice(t, sv, "phone", ScopeRW)
	c, err := liveDial(t, hs.URL, "?ticket="+ticketFor(t, hs.URL, bearer(tok)), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	unused := ticketFor(t, hs.URL, bearer(tok))
	other := &Pairing{File: sv.Pair.File}
	if _, err := other.Revoke("phone"); err != nil {
		t.Fatal(err)
	}
	pairDevice(t, sv, "phone", ScopeRO)
	sv.kickRevoked()
	if _, err := c.Read(time.Now().Add(3 * time.Second)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("the revoked device's socket closes though a new device took its name: %v", err)
	}
	if _, err := liveDial(t, hs.URL, "?ticket="+unused, nil); err == nil {
		t.Fatal("the revoked device's ticket fails though a new device took its name")
	}
}

func TestPairLockoutAnswers429(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	sv.Pair = &Pairing{File: filepath.Join(t.TempDir(), "devices.json")}
	for i := range PairMaxFails {
		if code, _ := status(t, do(t, "POST", hs.URL+"/v1/pair", `{"code":"ZZZZ-ZZZZ","name":"x"}`, nil)); code != 403 {
			t.Fatalf("wrong code %d: %d", i, code)
		}
	}
	res := do(t, "POST", hs.URL+"/v1/pair", `{"code":"ZZZZ-ZZZZ","name":"x"}`, nil)
	if code, b := status(t, res); code != 429 || res.Header.Get("Retry-After") == "" || res.Header.Get("Retry-After") == "0" {
		t.Fatalf("locked out: %d %q %s", code, res.Header.Get("Retry-After"), b)
	}
}

func TestPairGlobalCapCancelsOpenCodes(t *testing.T) {
	t.Parallel()
	p, now := newPairing(t)
	code, _ := p.NewCode()
	for i := range PairGlobalFails {
		p.RedeemFrom(fmt.Sprint("10.0.0.", i), "ZZZZ-ZZZZ", "x")
	}
	_, err := p.RedeemFrom("5.6.7.8", code, "late")
	var locked *LockedError
	if !errors.As(err, &locked) || locked.RetryAfter <= 0 || locked.RetryAfter > PairFailWindow {
		t.Fatalf("the global cap locks redeeming: %v", err)
	}
	c2, _ := p.NewCode()
	if _, err := p.RedeemFrom("5.6.7.8", c2, "fresh"); err != nil {
		t.Fatalf("a new code from the owner lifts the cap: %v", err)
	}
	if _, err := p.RedeemFrom("5.6.7.8", code, "old"); err == nil {
		t.Fatal("the cap cancelled the old code")
	}
	*now = now.Add(PairFailWindow + time.Second)
	c3, _ := p.NewCode()
	if _, err := p.RedeemFrom("10.0.0.1", c3, "later"); err != nil {
		t.Fatal(err)
	}
}

func TestClientIPTrustsOnlyListedProxies(t *testing.T) {
	t.Parallel()
	trusted, err := TrustedProxyList("127.0.0.1, 10.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := TrustedProxyList("nope"); err == nil {
		t.Fatal("a bad entry is refused")
	}
	cases := []struct {
		remote, xff, cf string
		trusted         bool
		want            string
	}{
		{"127.0.0.1:5", "1.2.3.4", "", false, "127.0.0.1"},
		{"127.0.0.1:5", "1.2.3.4", "", true, "1.2.3.4"},
		{"127.0.0.1:5", "9.9.9.9, 1.2.3.4, 10.1.1.1", "", true, "1.2.3.4"},
		{"127.0.0.1:5", "", "5.6.7.8", true, "5.6.7.8"},
		{"8.8.8.8:5", "1.2.3.4", "5.6.7.8", true, "8.8.8.8"},
		{"127.0.0.1:5", "garbage", "", true, "127.0.0.1"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("POST", "/v1/pair", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if c.cf != "" {
			r.Header.Set("CF-Connecting-IP", c.cf)
		}
		var tl = trusted
		if !c.trusted {
			tl = nil
		}
		if got := clientIP(r, tl); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
}

func TestDeviceLastSeenIsFlushedAtMostOncePerMinute(t *testing.T) {
	t.Parallel()
	p, now := newPairing(t)
	c, _ := p.NewCode()
	tok, _ := p.Redeem(c, "laptop")
	d, _ := p.Lookup(tok)
	p.Seen(d.ID, "100.64.0.2")
	if err := p.Flush(false); err != nil {
		t.Fatal(err)
	}
	read := func() Device {
		ds, _ := (&Pairing{File: p.File}).Devices()
		return ds[0]
	}
	if got := read(); !got.LastSeen.Equal(*now) || got.LastAddr != "100.64.0.2" {
		t.Fatalf("%+v", got)
	}
	*now = now.Add(10 * time.Second)
	p.Seen(d.ID, "100.64.0.3")
	_ = p.Flush(false)
	if got := read(); got.LastAddr != "100.64.0.2" {
		t.Fatalf("written again within a minute: %+v", got)
	}
	if ds, _ := p.Devices(); ds[0].LastAddr != "100.64.0.3" || ds[0].Hash != "" {
		t.Fatalf("the daemon's own list is current and hash-free: %+v", ds[0])
	}
	*now = now.Add(SeenFlush)
	_ = p.Flush(false)
	if got := read(); got.LastAddr != "100.64.0.3" {
		t.Fatalf("%+v", got)
	}
}

func TestOldDevicesFileReadsAsRW(t *testing.T) {
	t.Parallel()
	p, _ := newPairing(t)
	tok := "smd_" + strings.Repeat("ab", 32)
	h := hashToken(tok)
	os.WriteFile(p.File, []byte(`[{"name":"old","hash":"`+h+`","created":"2026-01-01T00:00:00Z"}]`), 0o600)
	d, ok := p.Lookup(tok)
	if !ok || d.Scope != ScopeRW || d.ID != h[:8] || d.Hash != "" {
		t.Fatalf("%+v %v", d, ok)
	}
	if _, err := p.Revoke(h[:8]); err != nil {
		t.Fatalf("revoke by id: %v", err)
	}
}

func TestPairCodeScope(t *testing.T) {
	t.Parallel()
	sv, hs := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	sv.Pair = &Pairing{File: filepath.Join(t.TempDir(), "devices.json")}
	if code, _ := status(t, do(t, "POST", hs.URL+"/v1/pair/code", `{"scope":"admin"}`, auth)); code != 400 {
		t.Fatalf("an unknown scope: %d", code)
	}
	res := do(t, "POST", hs.URL+"/v1/pair/code", `{"scope":"ro"}`, auth)
	var b struct{ Code, Scope string }
	json.NewDecoder(res.Body).Decode(&b)
	res.Body.Close()
	if b.Scope != ScopeRO {
		t.Fatalf("%+v", b)
	}
	res = do(t, "POST", hs.URL+"/v1/pair", `{"code":"`+b.Code+`","name":"tv"}`, nil)
	var p struct{ Token string }
	json.NewDecoder(res.Body).Decode(&p)
	res.Body.Close()
	if d, ok := sv.Pair.Lookup(p.Token); !ok || !d.ReadOnly() {
		t.Fatalf("the device gets the code's scope: %+v", d)
	}
	if code, b := status(t, do(t, "GET", hs.URL+"/v1/devices", "", auth)); code != 200 || !strings.Contains(b, `"scope":"ro"`) || strings.Contains(b, "hash") {
		t.Fatalf("devices: %d %s", code, b)
	}
}
