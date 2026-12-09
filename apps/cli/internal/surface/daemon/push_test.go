package daemon

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/webpush"
)

// browser is a fake user agent: its keys, and the plaintexts its push service received.
type browser struct {
	priv *ecdh.PrivateKey
	auth []byte
	srv  *httptest.Server
	code int
	mu   sync.Mutex
	got  []string
}

func newBrowser(t *testing.T) *browser {
	b := &browser{code: 201, auth: bytes.Repeat([]byte{7}, 16)}
	b.priv, _ = ecdh.P256().GenerateKey(nil)
	b.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.code/100 == 2 {
			b.got = append(b.got, b.decrypt(t, body))
		}
		w.WriteHeader(b.code)
	}))
	t.Cleanup(b.srv.Close)
	return b
}

func (b *browser) sub() string {
	e := base64.RawURLEncoding.EncodeToString
	j, _ := json.Marshal(map[string]string{"endpoint": b.srv.URL + "/p/" + e(b.auth[:3]) + e(b.priv.PublicKey().Bytes()[:6]), "p256dh": e(b.priv.PublicKey().Bytes()), "auth": e(b.auth), "name": "Chrome on Mac"})
	return string(j)
}

// decrypt is the receiving side of RFC 8291.
func (b *browser) decrypt(t *testing.T, body []byte) string {
	salt, idlen := body[:16], int(body[20])
	asPub := body[21 : 21+idlen]
	as, err := ecdh.P256().NewPublicKey(asPub)
	if err != nil {
		t.Error(err)
		return ""
	}
	secret, _ := b.priv.ECDH(as)
	prkKey, _ := hkdf.Extract(sha256.New, secret, b.auth)
	ikm, _ := hkdf.Expand(sha256.New, prkKey, "WebPush: info\x00"+string(b.priv.PublicKey().Bytes())+string(asPub), 32)
	prk, _ := hkdf.Extract(sha256.New, ikm, salt)
	cek, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	blk, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(blk)
	pt, err := gcm.Open(nil, nonce, body[21+idlen:], nil)
	if err != nil || pt[len(pt)-1] != 2 {
		t.Errorf("decrypt: %v", err)
		return ""
	}
	return string(pt[:len(pt)-1])
}

func pushServer(t *testing.T) (*Server, string) {
	sv, u, _ := sessionTest(t, okRun)
	dir := t.TempDir()
	sv.Pair = &Pairing{File: filepath.Join(dir, "devices.json")}
	sv.Push = &Pusher{File: filepath.Join(dir, "push.json"), KeyFile: filepath.Join(dir, "vapid.key"), Server: "box", Devices: sv.Pair.cached, LocalOK: true}
	return sv, u
}

func TestPushSubscribeAndDeliver(t *testing.T) {
	sv, u := pushServer(t)
	b := newBrowser(t)
	sv.Push.Client = b.srv.Client()
	ro, id := pairDevice(t, sv, "phone", ScopeRO)

	code, body := status(t, do(t, "GET", u+"/v1/push/key", "", bearer(ro)))
	var k struct{ Key string }
	if json.Unmarshal([]byte(body), &k); code != 200 || len(k.Key) != 87 {
		t.Fatalf("key: %d %s", code, body)
	}
	if code, body := status(t, do(t, "POST", u+"/v1/push/subscriptions", b.sub(), bearer(ro))); code != 200 {
		t.Fatalf("a read-only device subscribes: %d %s", code, body)
	}
	fi, err := os.Stat(sv.Push.KeyFile)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("vapid key file: %v %v", fi, err)
	}
	ss, _ := sv.Push.Subs()
	if len(ss) != 1 || ss[0].Device != id || ss[0].Who != "device:phone" || ss[0].Name != "Chrome on Mac" {
		t.Fatalf("%+v", ss)
	}

	h := &connect.Hub{Conns: []connect.Connector{sv.Push}, File: filepath.Join(t.TempDir(), "hub.json")}
	n := connect.Note{Key: "asked|decide:b/i/1", Kind: "decision", Session: "b/i", Title: "Decision needed", Text: "secret agent text", Decision: "decide:b/i/1"}
	h.Notify(context.Background(), n)
	h.Notify(context.Background(), n)
	if len(b.got) != 1 {
		t.Fatalf("one push per note, got %d", len(b.got))
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(b.got[0]), &m); err != nil || m["server"] != "box" || m["kind"] != "decision" || m["decision"] != "decide:b/i/1" || m["session"] != "b/i" {
		t.Fatalf("payload %s %v", b.got[0], err)
	}
	if strings.Contains(b.got[0], "secret") {
		t.Fatal("a push must not carry agent text")
	}
	if ss, _ := sv.Push.Subs(); ss[0].LastOK.IsZero() {
		t.Fatal("delivery not recorded")
	}

	if _, err := sv.Pair.Revoke("phone"); err != nil {
		t.Fatal(err)
	}
	if ss, _ := sv.Push.Subs(); len(ss) != 0 {
		t.Fatalf("a revoked device keeps its push: %+v", ss)
	}
}

func TestPushGoneSubscriptionIsDropped(t *testing.T) {
	sv, u := pushServer(t)
	b := newBrowser(t)
	sv.Push.Client = b.srv.Client()
	if code, body := status(t, do(t, "POST", u+"/v1/push/subscriptions", b.sub(), auth)); code != 200 {
		t.Fatal(code, body)
	}
	b.code = 410
	if _, err := sv.Push.Send(context.Background(), "", connect.Note{Key: "k", Kind: "blocked", Title: "Blocked"}, nil); err != nil {
		t.Fatal(err)
	}
	if ss, _ := sv.Push.Subs(); len(ss) != 0 {
		t.Fatalf("a gone subscription stays: %+v", ss)
	}
}

func TestPushSendFailureIsRetried(t *testing.T) {
	sv, u := pushServer(t)
	b := newBrowser(t)
	sv.Push.Client = b.srv.Client()
	status(t, do(t, "POST", u+"/v1/push/subscriptions", b.sub(), auth))
	b.code = 503
	if _, err := sv.Push.Send(context.Background(), "", connect.Note{Key: "k", Kind: "blocked", Title: "Blocked"}, nil); err == nil {
		t.Fatal("a failed delivery reports no error, so the hub never retries")
	}
	if ss, _ := sv.Push.Subs(); len(ss) != 1 || !strings.Contains(ss[0].LastFail, "503") {
		t.Fatalf("%+v", ss)
	}
}

func TestPushSubscribeRefusesBadInput(t *testing.T) {
	sv, u := pushServer(t)
	for _, body := range []string{
		`{"endpoint":"http://push.example/x","p256dh":"a","auth":"b"}`,
		`{"endpoint":"https://push.example/x","p256dh":"","auth":"b"}`,
		`not json`,
	} {
		if code, b := status(t, do(t, "POST", u+"/v1/push/subscriptions", body, auth)); code != 400 {
			t.Errorf("%s: %d %s", body, code, b)
		}
	}
	if ss, _ := sv.Push.Subs(); len(ss) != 0 {
		t.Fatal(ss)
	}
}

func TestPushRefusesLocalEndpoints(t *testing.T) {
	p := &Pusher{File: filepath.Join(t.TempDir(), "p.json")}
	for _, e := range []string{"https://127.0.0.1/x", "https://localhost:8443/x", "https://10.0.0.5/x", "https://192.168.1.2/x", "https://[::1]/x", "https://169.254.169.254/x", "https://[::ffff:127.0.0.1]/x"} {
		if _, err := p.Add(PushSub{Subscription: pushSubOf(e)}); err == nil {
			t.Errorf("%s accepted", e)
		}
	}
	if _, err := p.Add(PushSub{Subscription: pushSubOf("https://fcm.googleapis.com/fcm/send/x")}); err != nil {
		t.Fatal(err)
	}
}

func TestPushClientRefusesLocalAddressesAfterDNS(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(201) }))
	defer srv.Close()
	_, port, _ := strings.Cut(srv.URL, "127.0.0.1:")
	res, err := publicClient().Post("http://localhost:"+port+"/x", "text/plain", nil)
	if err == nil {
		res.Body.Close()
		t.Fatal("the push client reached a loopback address")
	}
	if !strings.Contains(err.Error(), "non-public") {
		t.Fatal(err)
	}
	for _, h := range []string{"100.100.1.1", "224.0.0.1", "fe80::1"} {
		if !localHost(h) {
			t.Errorf("%s counts as public", h)
		}
	}
}

func TestPushSubsCappedPerCaller(t *testing.T) {
	p := &Pusher{File: filepath.Join(t.TempDir(), "p.json")}
	for i := range MaxPushSubsEach {
		if _, err := p.Add(PushSub{Who: "device:a", Subscription: pushSubOf("https://push.example/" + strings.Repeat("x", i+1))}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := p.Add(PushSub{Who: "device:a", Subscription: pushSubOf("https://push.example/more")}); err == nil {
		t.Fatal("no per-caller cap")
	}
	if _, err := p.Add(PushSub{Who: "device:b", Subscription: pushSubOf("https://push.example/more")}); err != nil {
		t.Fatal(err)
	}
}

func TestPushDevicesErrorDropsDeviceSubs(t *testing.T) {
	p := &Pusher{File: filepath.Join(t.TempDir(), "p.json")}
	p.Add(PushSub{Device: "d1", Subscription: pushSubOf("https://push.example/1")})
	p.Add(PushSub{Subscription: pushSubOf("https://push.example/2")})
	p.Devices = func() ([]Device, error) { return nil, os.ErrPermission }
	if ss, _ := p.Subs(); len(ss) != 1 || ss[0].Device != "" {
		t.Fatalf("an unreadable devices file keeps device pushes: %+v", ss)
	}
}

func TestPushSendKeepsARevokeMadeMeanwhile(t *testing.T) {
	sv, u := pushServer(t)
	b := newBrowser(t)
	status(t, do(t, "POST", u+"/v1/push/subscriptions", b.sub(), auth))
	ss, _ := sv.Push.Subs()
	sv.Push.Client = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if _, err := sv.Push.Remove(ss[0].ID); err != nil {
			t.Error(err)
		}
		return b.srv.Client().Transport.RoundTrip(r)
	})}
	if _, err := sv.Push.Send(context.Background(), "", connect.Note{Key: "k", Kind: "blocked", Title: "Blocked"}, nil); err != nil {
		t.Fatal(err)
	}
	if ss, _ := sv.Push.Subs(); len(ss) != 0 {
		t.Fatalf("a send undid a revoke: %+v", ss)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPushUnsubscribeByEndpointOnly(t *testing.T) {
	sv, u := pushServer(t)
	b := newBrowser(t)
	status(t, do(t, "POST", u+"/v1/push/subscriptions", b.sub(), auth))
	if code, _ := status(t, do(t, "DELETE", u+"/v1/push/subscriptions", `{"endpoint":"Chrome on Mac"}`, auth)); code != 404 {
		t.Fatalf("a name unsubscribes over HTTP: %d", code)
	}
	ss, _ := sv.Push.Subs()
	if code, body := status(t, do(t, "DELETE", u+"/v1/push/subscriptions", `{"endpoint":"`+ss[0].Endpoint+`"}`, auth)); code != 200 {
		t.Fatal(code, body)
	}
	if ss, _ := sv.Push.Subs(); len(ss) != 0 {
		t.Fatal(ss)
	}
}

func TestPushCmd(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	p := &Pusher{File: PushFile(), KeyFile: VAPIDFile()}
	var out, errw bytes.Buffer
	if PushCmd([]string{"list"}, &out, &errw) != 0 || !strings.Contains(out.String(), "no push subscriptions") {
		t.Fatal(out.String(), errw.String())
	}
	s, err := p.Add(PushSub{Name: "laptop", Who: "local", Subscription: pushSubOf("https://push.example/1")})
	if err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if PushCmd(nil, &out, &errw) != 0 || !strings.Contains(out.String(), s.ID) || !strings.Contains(out.String(), "never delivered") {
		t.Fatal(out.String())
	}
	out.Reset()
	if PushCmd([]string{"revoke", "laptop"}, &out, &errw) != 0 || !strings.Contains(out.String(), "revoked laptop") {
		t.Fatal(out.String(), errw.String())
	}
	if PushCmd([]string{"revoke", "laptop"}, &out, &errw) != 1 {
		t.Fatal("revoking twice succeeds")
	}
	if PushCmd([]string{"bogus"}, &out, &errw) != 2 {
		t.Fatal("bad args")
	}
}

func TestPushSubsCapped(t *testing.T) {
	p := &Pusher{File: filepath.Join(t.TempDir(), "p.json")}
	for i := range MaxPushSubs {
		if _, err := p.Add(PushSub{Subscription: pushSubOf("https://push.example/" + string(rune('a'+i%26)) + strings.Repeat("x", i))}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := p.Add(PushSub{Subscription: pushSubOf("https://push.example/new")}); err == nil {
		t.Fatal("no cap")
	}
	if _, err := p.Add(PushSub{Subscription: pushSubOf("https://push.example/a")}); err != nil {
		t.Fatalf("re-subscribing an endpoint is refused: %v", err)
	}
}

func pushSubOf(endpoint string) webpush.Subscription {
	return webpush.Subscription{Endpoint: endpoint, P256dh: "k", Auth: "a"}
}
