package daemon

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/internal/connect"
	"github.com/Zovaris/smithy/internal/layout"
	"github.com/Zovaris/smithy/internal/text"
	"github.com/Zovaris/smithy/internal/webpush"
)

// PushFile is <smithy home>/daemon.push.json: this daemon's Web Push subscriptions.
func PushFile() string { return filepath.Join(layout.Home(), "daemon.push.json") }

// VAPIDFile is <smithy home>/daemon.vapid.key: the daemon's VAPID private key (mode 0600).
func VAPIDFile() string { return filepath.Join(layout.Home(), "daemon.vapid.key") }

// MaxPushSubs caps how many subscriptions one daemon keeps.
const MaxPushSubs = 50

// PushSub is one browser that asked this daemon for Web Push. Device is the paired device it
// came through ("" for this machine's token or a Tailscale login); revoking that device drops it.
type PushSub struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Who      string    `json:"who"`
	Device   string    `json:"device,omitempty"`
	Created  time.Time `json:"created"`
	LastOK   time.Time `json:"last_ok,omitzero"`
	LastFail string    `json:"last_fail,omitempty"`
	webpush.Subscription
}

// Pusher keeps the subscriptions and sends notes to them: the "push" connector.
type Pusher struct {
	File, KeyFile string
	// Server names this daemon in each message, so a browser subscribed at several tells them apart.
	Server string
	// Devices lists the paired devices (nil: no device check).
	Devices func() ([]Device, error)
	Client  *http.Client
	Now     func() time.Time
	// LocalOK lets endpoints on loopback or private addresses in (tests only): a push service is
	// public, so a subscription never makes the daemon post into its own network.
	LocalOK bool

	mu  sync.Mutex
	key *webpush.Key
}

func (p *Pusher) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

// Key is the VAPID key, made and saved on first use.
func (p *Pusher) Key() (*webpush.Key, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.keyLocked()
}

func (p *Pusher) keyLocked() (*webpush.Key, error) {
	if p.key != nil {
		return p.key, nil
	}
	k := &webpush.Key{}
	b, err := os.ReadFile(p.KeyFile)
	switch {
	case err == nil:
		if err := k.UnmarshalText(b); err != nil {
			return nil, err
		}
	case errors.Is(err, os.ErrNotExist):
		if k, err = webpush.NewKey(); err != nil {
			return nil, err
		}
		t, _ := k.MarshalText()
		if err := writePrivate(p.KeyFile, append(t, '\n')); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	p.key = k
	return k, nil
}

func writePrivate(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (p *Pusher) load() ([]PushSub, error) {
	b, err := os.ReadFile(p.File)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ss []PushSub
	if err := json.Unmarshal(b, &ss); err != nil {
		return nil, fmt.Errorf("%s: %w", p.File, err)
	}
	return ss, nil
}

func (p *Pusher) save(ss []PushSub) error {
	b, err := json.MarshalIndent(ss, "", "  ")
	if err != nil {
		return err
	}
	return writePrivate(p.File, append(b, '\n'))
}

// Subs lists the subscriptions, without those whose device was revoked.
func (p *Pusher) Subs() ([]PushSub, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	ss, err := p.load()
	if err != nil {
		return nil, err
	}
	return p.live(ss), nil
}

func (p *Pusher) live(ss []PushSub) []PushSub {
	if p.Devices == nil {
		return ss
	}
	ds, err := p.Devices()
	if err != nil {
		return ss
	}
	return slices.DeleteFunc(ss, func(s PushSub) bool {
		return s.Device != "" && !slices.ContainsFunc(ds, func(d Device) bool { return d.ID == s.Device })
	})
}

// localHost reports whether h is localhost or a loopback, private, link-local or unspecified IP.
func localHost(h string) bool {
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	ip, err := netip.ParseAddr(h)
	return err == nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.Is4In6() && localHost(ip.Unmap().String()))
}

func subID(endpoint string) string {
	h := sha256.Sum256([]byte(endpoint))
	return hex.EncodeToString(h[:4])
}

// Add saves s (replacing a subscription with the same endpoint).
func (p *Pusher) Add(s PushSub) (PushSub, error) {
	if err := webpush.CheckEndpoint(s.Endpoint); err != nil {
		return PushSub{}, err
	}
	if u, _ := url.Parse(s.Endpoint); !p.LocalOK && localHost(u.Hostname()) {
		return PushSub{}, errors.New("endpoint must be a public push service")
	}
	if len(s.P256dh) > 128 || len(s.Auth) > 64 || s.P256dh == "" || s.Auth == "" {
		return PushSub{}, errors.New("bad subscription keys")
	}
	s.Name = text.Cut(text.Clean(s.Name), 64)
	if s.Name == "" {
		s.Name = "browser"
	}
	s.ID, s.Created, s.LastOK, s.LastFail = subID(s.Endpoint), p.now().UTC(), time.Time{}, ""
	p.mu.Lock()
	defer p.mu.Unlock()
	ss, err := p.load()
	if err != nil {
		return PushSub{}, err
	}
	ss = p.live(slices.DeleteFunc(ss, func(o PushSub) bool { return o.Endpoint == s.Endpoint }))
	if len(ss) >= MaxPushSubs {
		return PushSub{}, fmt.Errorf("this daemon already has %d push subscriptions; smithy push revoke one", MaxPushSubs)
	}
	return s, p.save(append(ss, s))
}

// Remove forgets the subscriptions matching key: an id or a name.
func (p *Pusher) Remove(key string) ([]PushSub, error) {
	return p.remove(key, func(s PushSub) bool { return s.ID == key || strings.EqualFold(s.Name, key) })
}

// RemoveEndpoint forgets the subscription with this exact endpoint.
func (p *Pusher) RemoveEndpoint(endpoint string) error {
	_, err := p.remove(endpoint, func(s PushSub) bool { return s.Endpoint == endpoint })
	return err
}

func (p *Pusher) remove(key string, match func(PushSub) bool) ([]PushSub, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	ss, err := p.load()
	if err != nil {
		return nil, err
	}
	var gone []PushSub
	ss = slices.DeleteFunc(ss, func(s PushSub) bool {
		if match(s) {
			gone = append(gone, s)
			return true
		}
		return false
	})
	if len(gone) == 0 {
		return nil, fmt.Errorf("no push subscription %q", key)
	}
	return gone, p.save(ss)
}

// pushMsg is all a push carries: no agent text, so the push service sees as little as can be.
type pushMsg struct {
	Server   string `json:"server,omitempty"`
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Session  string `json:"session,omitempty"`
	Decision string `json:"decision,omitempty"`
	Tag      string `json:"tag"`
}

// Name is the connector name: kinds come from connect.push.kinds.
func (p *Pusher) Name() string { return "push" }

// Thread keeps the session as its own thread; a push has no threads.
func (p *Pusher) Thread(_ context.Context, session, _ string) (string, error) { return session, nil }

// Update does nothing: a sent push cannot be edited.
func (p *Pusher) Update(context.Context, string, connect.Note) error { return nil }

// Receive waits for ctx: a push never answers.
func (p *Pusher) Receive(ctx context.Context) ([]connect.Inbound, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// Send pushes n to every subscription; a gone one is forgotten. The error is the last failure
// when none was delivered, so the hub tries again later.
func (p *Pusher) Send(ctx context.Context, _ string, n connect.Note, _ []connect.Button) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	ss, err := p.load()
	if err != nil || len(ss) == 0 {
		return "", err
	}
	ss = p.live(ss)
	k, err := p.keyLocked()
	if err != nil {
		return "", err
	}
	tag := subID(n.Key)
	body, _ := json.Marshal(pushMsg{Server: p.Server, Kind: n.Kind, Title: text.Cut(n.Title, 120), Session: n.Session, Decision: n.Decision, Tag: tag})
	o := webpush.Options{TTL: 24 * time.Hour, Topic: tag, Urgency: "normal"}
	if n.Kind == "decision" || n.Kind == "pr_ready" || n.Kind == "blocked" {
		o.Urgency = "high"
	}
	var last error
	sent := 0
	keep := ss[:0]
	for _, s := range ss {
		err := k.Send(ctx, p.Client, s.Subscription, body, o)
		switch {
		case errors.Is(err, webpush.ErrGone):
			continue
		case err != nil:
			last, s.LastFail = err, text.Cut(text.Clean(err.Error()), 200)
		default:
			sent++
			s.LastOK, s.LastFail = p.now().UTC(), ""
		}
		keep = append(keep, s)
	}
	if err := p.save(keep); err != nil {
		return "", err
	}
	if sent == 0 && last != nil {
		return "", last
	}
	return "", nil
}

// pushKey is GET /v1/push/key: the VAPID public key a browser subscribes with.
func (sv *Server) pushKey(w http.ResponseWriter, r *http.Request) {
	if sv.Push == nil {
		writeJSON(w, 404, map[string]string{"error": "push is off"})
		return
	}
	k, err := sv.Push.Key()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]string{"key": k.Public()})
}

// pushSubscribe is POST /v1/push/subscriptions {endpoint, p256dh, auth, name}.
func (sv *Server) pushSubscribe(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	if sv.Push == nil {
		writeJSON(w, 404, map[string]string{"error": "push is off"})
		return
	}
	var b struct {
		webpush.Subscription
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&b); err != nil {
		writeJSON(w, 400, map[string]string{"error": "bad request"})
		return
	}
	s, err := sv.Push.Add(PushSub{Name: b.Name, Who: r.Header.Get("X-Smithy-Who"), Device: r.Header.Get("X-Smithy-Device"), Subscription: b.Subscription})
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	_, _ = sv.Append("log", "", map[string]string{"line": "daemon: push subscription " + s.ID + " (" + s.Name + ") for " + s.Who})
	writeJSON(w, 200, map[string]string{"id": s.ID})
}

// pushUnsubscribe is DELETE /v1/push/subscriptions {endpoint}: the browser's own endpoint.
func (sv *Server) pushUnsubscribe(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	if sv.Push == nil {
		writeJSON(w, 404, map[string]string{"error": "push is off"})
		return
	}
	var b struct{ Endpoint string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&b); err != nil || b.Endpoint == "" {
		writeJSON(w, 400, map[string]string{"error": "bad request"})
		return
	}
	if err := sv.Push.RemoveEndpoint(b.Endpoint); err != nil {
		writeJSON(w, 404, map[string]string{"error": "no such subscription"})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// PushUsage is the text for `smithy push --help`.
const PushUsage = `usage: smithy push [list | revoke <id|name>]
Web Push: a browser or installed web app that turned on "Notify this device" in Settings gets
this daemon's notifications (kinds: connect.push.kinds) even with its tab closed. A push carries
only the server, kind, title and session, never agent text.
  list     the subscriptions: id, name, who added it, last delivery
  revoke   forget a subscription by id or name; that browser gets no more pushes`

// PushCmd runs `smithy push`.
func PushCmd(args []string, out, errw io.Writer) int {
	p := &Pusher{File: PushFile(), KeyFile: VAPIDFile(), Devices: (&Pairing{File: DevicesFile()}).Devices}
	fail := func(err error) int { fmt.Fprintln(errw, "smithy push:", err); return 1 }
	switch {
	case len(args) == 0 || args[0] == "list" && len(args) == 1:
		ss, err := p.Subs()
		if err != nil {
			return fail(err)
		}
		if len(ss) == 0 {
			fmt.Fprintln(out, "no push subscriptions")
		}
		for _, s := range ss {
			last := "never delivered"
			if !s.LastOK.IsZero() {
				last = "delivered " + s.LastOK.Local().Format("2006-01-02 15:04")
			}
			if s.LastFail != "" {
				last += "  last error: " + s.LastFail
			}
			fmt.Fprintf(out, "%-8s %-20s %-24s added %s  %s\n", s.ID, s.Name, s.Who, s.Created.Local().Format("2006-01-02 15:04"), last)
		}
		return 0
	case args[0] == "-h" || args[0] == "--help":
		fmt.Fprintln(out, PushUsage)
		return 0
	case args[0] == "revoke" && len(args) == 2:
		gone, err := p.Remove(args[1])
		if err != nil {
			return fail(err)
		}
		for _, s := range gone {
			fmt.Fprintln(out, "revoked", s.Name, "("+s.ID+")")
		}
		return 0
	}
	fmt.Fprintln(errw, PushUsage)
	return 2
}
