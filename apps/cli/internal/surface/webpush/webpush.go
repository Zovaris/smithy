// Package webpush sends Web Push messages: RFC 8291 message encryption (aes128gcm, RFC 8188)
// and RFC 8292 VAPID identification, with the standard library only.
package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// MaxPayload is the largest plaintext one message carries: a 4096-byte body less the 86-byte
// header, the padding delimiter and the 16-byte tag.
const MaxPayload = 4096 - 86 - 1 - 16

// MaxEndpoint caps a subscription endpoint's length.
const MaxEndpoint = 2048

// ErrGone means the push service forgot the subscription (404 or 410): delete it.
var ErrGone = errors.New("push subscription is gone")

// Subscription is a browser's PushSubscription: its endpoint and keys, base64url.
type Subscription struct {
	Endpoint string `json:"endpoint"`
	P256dh   string `json:"p256dh"`
	Auth     string `json:"auth"`
}

// subject says who sends when Options names nobody. Apple refuses a localhost one (403 BadJwtToken),
// and with it every push to Safari and to an iPhone.
const subject = "https://github.com/Zovaris/smithy"

// Options are a message's delivery headers. Subject is the VAPID sub claim (a mailto: or https:
// URL); TTL is how long the push service keeps an undelivered message.
type Options struct {
	TTL     time.Duration
	Urgency string
	Topic   string
	Subject string
}

// Key is the application server's VAPID key pair (ECDSA P-256).
type Key struct{ priv *ecdsa.PrivateKey }

// NewKey makes a fresh VAPID key pair.
func NewKey() (*Key, error) {
	p, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return &Key{priv: p}, nil
}

// Public is the uncompressed public key, base64url: the browser's applicationServerKey.
func (k *Key) Public() string {
	b, _ := k.priv.PublicKey.Bytes()
	return base64.RawURLEncoding.EncodeToString(b)
}

// MarshalText is the private scalar, base64url.
func (k *Key) MarshalText() ([]byte, error) {
	b, err := k.priv.Bytes()
	if err != nil {
		return nil, err
	}
	return []byte(base64.RawURLEncoding.EncodeToString(b)), nil
}

// UnmarshalText reads what MarshalText wrote.
func (k *Key) UnmarshalText(t []byte) error {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(string(t)))
	if err != nil {
		return fmt.Errorf("vapid key: %w", err)
	}
	p, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), b)
	if err != nil {
		return fmt.Errorf("vapid key: %w", err)
	}
	k.priv = p
	return nil
}

// CheckEndpoint refuses an endpoint that is not a plain https URL.
func CheckEndpoint(endpoint string) error {
	if len(endpoint) > MaxEndpoint {
		return errors.New("endpoint too long")
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return errors.New("endpoint must be an https URL")
	}
	return nil
}

// authorization is the RFC 8292 Authorization header for endpoint, valid 12 hours from now.
func (k *Key) authorization(endpoint, subject string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	hdr := enc.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	cl, err := json.Marshal(map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": now.Add(12 * time.Hour).Unix(), "sub": subject})
	if err != nil {
		return "", err
	}
	in := hdr + "." + enc.EncodeToString(cl)
	d := sha256.Sum256([]byte(in))
	r, s, err := ecdsa.Sign(rand.Reader, k.priv, d[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return "vapid t=" + in + "." + enc.EncodeToString(sig) + ", k=" + k.Public(), nil
}

// encrypt is RFC 8291: plaintext for the user agent key ua (uncompressed P-256) and auth secret,
// from the ephemeral key as with salt, as one aes128gcm record with its header.
func encrypt(plaintext, ua, auth []byte, as *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	if len(plaintext) > MaxPayload {
		return nil, errors.New("push payload too large")
	}
	if len(auth) != 16 || len(salt) != 16 {
		return nil, errors.New("auth secret and salt must be 16 bytes")
	}
	uaKey, err := ecdh.P256().NewPublicKey(ua)
	if err != nil {
		return nil, fmt.Errorf("p256dh: %w", err)
	}
	secret, err := as.ECDH(uaKey)
	if err != nil {
		return nil, err
	}
	asPub := as.PublicKey().Bytes()
	prkKey, err := hkdf.Extract(sha256.New, secret, auth)
	if err != nil {
		return nil, err
	}
	ikm, err := hkdf.Expand(sha256.New, prkKey, "WebPush: info\x00"+string(ua)+string(asPub), 32)
	if err != nil {
		return nil, err
	}
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, 86+len(plaintext)+17)
	out = append(out, salt...)
	out = binary.BigEndian.AppendUint32(out, 4096)
	out = append(out, 65)
	out = append(out, asPub...)
	return gcm.Seal(out, nonce, append(bytes.Clone(plaintext), 2), nil), nil
}

// Send encrypts payload for s and posts it to s's push service with c (nil: a client with a
// 30-second timeout that follows no redirects). A 404 or 410 answer is ErrGone.
func (k *Key) Send(ctx context.Context, c *http.Client, s Subscription, payload []byte, o Options) error {
	if err := CheckEndpoint(s.Endpoint); err != nil {
		return err
	}
	ua, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s.P256dh, "="))
	if err != nil {
		return fmt.Errorf("p256dh: %w", err)
	}
	auth, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s.Auth, "="))
	if err != nil {
		return fmt.Errorf("auth: %w", err)
	}
	as, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	body, err := encrypt(payload, ua, auth, as, salt)
	if err != nil {
		return err
	}
	if o.Subject == "" {
		o.Subject = subject
	}
	authz, err := k.authorization(s.Endpoint, o.Subject, time.Now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", strconv.Itoa(int(o.TTL/time.Second)))
	req.Header.Set("Authorization", authz)
	if o.Urgency != "" {
		req.Header.Set("Urgency", o.Urgency)
	}
	if o.Topic != "" {
		req.Header.Set("Topic", o.Topic)
	}
	if c == nil {
		c = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	msg, _ := io.ReadAll(io.LimitReader(res.Body, 200))
	switch {
	case res.StatusCode == 404 || res.StatusCode == 410:
		return ErrGone
	case res.StatusCode/100 != 2:
		return fmt.Errorf("push service: %s %s", res.Status, strings.Join(strings.Fields(string(msg)), " "))
	}
	return nil
}
