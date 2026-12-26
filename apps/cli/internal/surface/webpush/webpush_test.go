package webpush

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func b64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(strings.Join(strings.Fields(s), ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// RFC 8291 section 5 and appendix A.
func TestEncryptRFC8291Vector(t *testing.T) {
	as, err := ecdh.P256().NewPrivateKey(b64(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	ua := b64(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4")
	auth := b64(t, "BTBZMqHH6r4Tts7J_aSIgg")
	salt := b64(t, "DGv6ra1nlYgDCS1FRnbzlw")
	got, err := encrypt([]byte("When I grow up, I want to be a watermelon"), ua, auth, as, salt)
	if err != nil {
		t.Fatal(err)
	}
	want := b64(t, `DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27ml
		mlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPT
		pK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN`)
	if string(got) != string(want) {
		t.Fatalf("body\n got %s\nwant %s", base64.RawURLEncoding.EncodeToString(got), base64.RawURLEncoding.EncodeToString(want))
	}
}

func TestEncryptRefusesBadInput(t *testing.T) {
	as, _ := ecdh.P256().GenerateKey(nil)
	ua, _ := ecdh.P256().GenerateKey(nil)
	cases := map[string]func() error{
		"bad ua key": func() error {
			_, err := encrypt([]byte("x"), []byte{4, 1, 2}, make([]byte, 16), as, make([]byte, 16))
			return err
		},
		"short auth": func() error {
			_, err := encrypt([]byte("x"), ua.PublicKey().Bytes(), make([]byte, 8), as, make([]byte, 16))
			return err
		},
		"big payload": func() error {
			_, err := encrypt(make([]byte, MaxPayload+1), ua.PublicKey().Bytes(), make([]byte, 16), as, make([]byte, 16))
			return err
		},
	}
	for name, f := range cases {
		if f() == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestVAPIDTokenVerifies(t *testing.T) {
	k, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_700_000_000, 0)
	h, err := k.authorization("https://fcm.googleapis.com/fcm/send/abc", "mailto:a@b.c", now)
	if err != nil {
		t.Fatal(err)
	}
	rest, ok := strings.CutPrefix(h, "vapid t=")
	if !ok {
		t.Fatal(h)
	}
	tok, kpart, ok := strings.Cut(rest, ", k=")
	if !ok || kpart != k.Public() {
		t.Fatalf("k= %q, want %q", kpart, k.Public())
	}
	p := strings.Split(tok, ".")
	if len(p) != 3 {
		t.Fatal(tok)
	}
	var hdr map[string]string
	_ = json.Unmarshal(b64(t, p[0]), &hdr)
	if hdr["alg"] != "ES256" || hdr["typ"] != "JWT" {
		t.Fatal(hdr)
	}
	var cl struct {
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
		Sub string `json:"sub"`
	}
	_ = json.Unmarshal(b64(t, p[1]), &cl)
	if cl.Aud != "https://fcm.googleapis.com" || cl.Sub != "mailto:a@b.c" || cl.Exp != now.Add(12*time.Hour).Unix() {
		t.Fatalf("%+v", cl)
	}
	sig := b64(t, p[2])
	if len(sig) != 64 {
		t.Fatal(len(sig))
	}
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), b64(t, kpart))
	if err != nil {
		t.Fatal(err)
	}
	d := sha256.Sum256([]byte(p[0] + "." + p[1]))
	if !ecdsa.Verify(pub, d[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("signature does not verify")
	}
}

func TestKeyRoundTrip(t *testing.T) {
	k, _ := NewKey()
	b, err := k.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	var k2 Key
	if err := k2.UnmarshalText(b); err != nil {
		t.Fatal(err)
	}
	if k2.Public() != k.Public() {
		t.Fatal("public key changed")
	}
	if (&Key{}).UnmarshalText([]byte("nope")) == nil {
		t.Fatal("garbage key accepted")
	}
}

// Apple's push service refuses a localhost subject with 403 BadJwtToken.
func TestDefaultSubjectIsPublic(t *testing.T) {
	u, err := url.Parse(subject)
	if err != nil || u.Scheme != "https" || !strings.Contains(u.Hostname(), ".") {
		t.Fatalf("subject %q must be a public https address", subject)
	}
}

func sub(t *testing.T, endpoint string) Subscription {
	ua, _ := ecdh.P256().GenerateKey(nil)
	return Subscription{Endpoint: endpoint, P256dh: base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes()), Auth: base64.RawURLEncoding.EncodeToString(make([]byte, 16))}
}

func TestSendPostsEncryptedBody(t *testing.T) {
	var got *http.Request
	var body []byte
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(201)
	}))
	defer srv.Close()
	k, _ := NewKey()
	err := k.Send(context.Background(), srv.Client(), sub(t, srv.URL+"/push/1"), []byte(`{"t":"x"}`), Options{TTL: time.Hour, Urgency: "high", Topic: "abc", Subject: "mailto:a@b.c"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Header.Get("Content-Encoding") != "aes128gcm" || got.Header.Get("TTL") != "3600" || got.Header.Get("Urgency") != "high" || got.Header.Get("Topic") != "abc" {
		t.Fatal(got.Header)
	}
	if !strings.HasPrefix(got.Header.Get("Authorization"), "vapid t=") {
		t.Fatal(got.Header.Get("Authorization"))
	}
	if len(body) != 86+len(`{"t":"x"}`)+1+16 {
		t.Fatal(len(body))
	}
}

func TestSendGoneAndRefused(t *testing.T) {
	for code, want := range map[int]error{410: ErrGone, 404: ErrGone, 500: nil} {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }))
		k, _ := NewKey()
		err := k.Send(context.Background(), srv.Client(), sub(t, srv.URL), []byte("x"), Options{})
		srv.Close()
		if want != nil && !errors.Is(err, want) {
			t.Fatalf("%d: %v", code, err)
		}
		if want == nil && (err == nil || errors.Is(err, ErrGone)) {
			t.Fatalf("%d: %v", code, err)
		}
	}
}

func TestCheckEndpoint(t *testing.T) {
	for _, e := range []string{"http://fcm.googleapis.com/x", "https://", "ftp://x/y", "https://user@x/y", "not a url", "https://x/" + strings.Repeat("a", 2048)} {
		if CheckEndpoint(e) == nil {
			t.Errorf("%q accepted", e)
		}
	}
	if err := CheckEndpoint("https://web.push.apple.com/QAbc"); err != nil {
		t.Error(err)
	}
}
