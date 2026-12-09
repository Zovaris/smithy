package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net"
	"net/http"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// TicketTTL is how long a live-channel ticket works; it works once.
const TicketTTL = 30 * time.Second

// maxTickets bounds the open tickets, so a client that mints and never connects cannot grow them.
const maxTickets = 1024

// whoisTTL is how long a whois answer for one tailnet peer is reused.
const whoisTTL = time.Minute

// authState is what the daemon keeps to authenticate clients beyond its own token: live tickets,
// whois answers, the open live sockets of paired devices and the ?token= deprecation note.
type authState struct {
	mu      sync.Mutex
	tickets map[string]ticket
	whois   map[string]whoisHit
	sockets map[string]map[*int]context.CancelFunc // open live sockets per device id
	warned  bool
}

type ticket struct {
	who, scope, device, host string
	exp                      time.Time
}

type whoisHit struct {
	login string
	at    time.Time
}

// caller is who sent a request and what they may do.
type caller struct {
	who    string
	scope  string
	device string // the paired device's id, if any
}

// authenticate finds the caller of an API request. listener is "loopback" for the loopback
// handler (the daemon token, paired devices and verified Tailscale logins, by Host) or "remote"
// for daemon.listen (paired devices only, any Host). A /v1/live ticket stands for whoever asked
// for it, on the Host it was asked on.
func (sv *Server) authenticate(r *http.Request, remote bool) (caller, bool) {
	if c, ok, used := sv.redeemTicket(r); used {
		return c, ok
	}
	if sv.liveToken(r) {
		sv.noteDeprecatedToken()
	}
	loopback, tailnet := hostKind(r)
	if !remote {
		if who, ok := Authorize(r, sv.token); ok {
			return caller{who: who, scope: ScopeRW}, true
		}
		if !loopback && !tailnet {
			return caller{}, false
		}
	}
	if d, ok := sv.device(r); ok {
		sv.Pair.Seen(d.ID, sv.clientAddr(r))
		return caller{who: "device:" + d.Name, scope: d.Scope, device: d.ID}, true
	}
	if remote || !tailnet {
		return caller{}, false
	}
	if login, ok := sv.verifiedLogin(r); ok {
		return caller{who: login, scope: ScopeRW}, true
	}
	return caller{}, false
}

// device is the paired device whose token the request carries.
func (sv *Server) device(r *http.Request) (Device, bool) {
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return Device{}, false
	}
	return sv.Pair.Lookup(strings.TrimSpace(got))
}

// readOnlyRefused answers 403 when a read-only caller asks for anything but a read. Minting a
// live ticket is a read: the socket it opens only subscribes; marking notices read touches only
// the device's own marks.
func readOnlyRefused(w http.ResponseWriter, r *http.Request, c caller) bool {
	if c.scope != ScopeRO {
		return false
	}
	switch {
	case r.Method == http.MethodGet, r.Method == http.MethodHead,
		r.Method == http.MethodPost && r.URL.Path == "/v1/live/ticket",
		r.URL.Path == "/v1/push/subscriptions", r.Method == http.MethodPost && r.URL.Path == "/v1/notices/read":
		return false
	}
	writeJSON(w, 403, map[string]string{"error": "this device is read-only; pair it again with smithy pair (no --ro) for full access"})
	return true
}

// liveTicket is POST /v1/live/ticket: a random ticket that opens /v1/live once, within TicketTTL,
// on this Host, as the caller. A browser cannot set headers on a WebSocket; with a ticket its
// token stays out of URLs (and proxy logs).
func (sv *Server) liveTicket(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	t := hex.EncodeToString(b)
	now := time.Now()
	sv.auth.mu.Lock()
	for k, v := range sv.auth.tickets {
		if !now.Before(v.exp) {
			delete(sv.auth.tickets, k)
		}
	}
	if len(sv.auth.tickets) >= maxTickets {
		sv.auth.mu.Unlock()
		w.Header().Set("Retry-After", strconv.Itoa(int(TicketTTL.Seconds())))
		writeJSON(w, 429, map[string]string{"error": "too many open live tickets"})
		return
	}
	if sv.auth.tickets == nil {
		sv.auth.tickets = map[string]ticket{}
	}
	sv.auth.tickets[t] = ticket{who: r.Header.Get("X-Smithy-Who"), scope: r.Header.Get("X-Smithy-Scope"), device: r.Header.Get("X-Smithy-Device"), host: strings.ToLower(r.Host), exp: now.Add(TicketTTL)}
	sv.auth.mu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"ticket": t, "expires_in": int(TicketTTL.Seconds())})
}

func isLivePath(p string) bool {
	return p == "/v1/live" || strings.HasPrefix(p, "/v1/servers/") && strings.HasSuffix(p, "/v1/live")
}

// redeemTicket uses a ?ticket= on a live path: used reports there was one, ok that it was good.
// The ticket leaves the URL and the open tickets either way. A device's ticket fails once the
// device is revoked, also when a new device has taken its name: it is bound to the device id.
func (sv *Server) redeemTicket(r *http.Request) (c caller, ok, used bool) {
	if !isLivePath(r.URL.Path) {
		return caller{}, false, false
	}
	q := r.URL.Query()
	t := q.Get("ticket")
	if t == "" {
		return caller{}, false, false
	}
	q.Del("ticket")
	r.URL.RawQuery = q.Encode()
	sv.auth.mu.Lock()
	tk, found := sv.auth.tickets[t]
	delete(sv.auth.tickets, t)
	sv.auth.mu.Unlock()
	if !found || !time.Now().Before(tk.exp) || tk.host != strings.ToLower(r.Host) {
		return caller{}, false, true
	}
	if strings.HasPrefix(tk.who, "device:") {
		ds, err := sv.Pair.cached()
		i := slices.IndexFunc(ds, func(d Device) bool { return d.ID == tk.device })
		if err != nil || i < 0 || tk.device == "" {
			return caller{}, false, true
		}
		return caller{who: "device:" + ds[i].Name, scope: ds[i].Scope, device: ds[i].ID}, true, true
	}
	return caller{who: tk.who, scope: tk.scope}, true, true
}

// liveToken moves a /v1/live ?token= into the Authorization header and out of the URL, also for
// a saved server's live channel through the proxy (/v1/servers/<name>/v1/live). It reports
// whether there was one. Deprecated by tickets; v0.31 removes it.
func (sv *Server) liveToken(r *http.Request) bool {
	if !isLivePath(r.URL.Path) || r.Header.Get("Authorization") != "" {
		return false
	}
	q := r.URL.Query()
	t := q.Get("token")
	if t == "" {
		return false
	}
	r.Header.Set("Authorization", "Bearer "+t)
	q.Del("token")
	r.URL.RawQuery = q.Encode()
	return true
}

func (sv *Server) noteDeprecatedToken() {
	sv.auth.mu.Lock()
	first := !sv.auth.warned
	sv.auth.warned = true
	sv.auth.mu.Unlock()
	if first {
		log.Print("smithy daemon: a client opened /v1/live with ?token=, which is deprecated and goes away in v0.31; update it to get a ticket from POST /v1/live/ticket")
	}
}

// trackSocket registers a paired device's open live socket so revoking the device closes it; the
// returned request carries the context that closes it, and done unregisters it.
func (sv *Server) trackSocket(r *http.Request) (*http.Request, func()) {
	who := r.Header.Get("X-Smithy-Device")
	if who == "" {
		return r, func() {}
	}
	ctx, cancel := context.WithCancel(r.Context())
	key := new(int)
	sv.auth.mu.Lock()
	if sv.auth.sockets == nil {
		sv.auth.sockets = map[string]map[*int]context.CancelFunc{}
	}
	if sv.auth.sockets[who] == nil {
		sv.auth.sockets[who] = map[*int]context.CancelFunc{}
	}
	sv.auth.sockets[who][key] = cancel
	sv.auth.mu.Unlock()
	return r.WithContext(ctx), func() {
		cancel()
		sv.auth.mu.Lock()
		delete(sv.auth.sockets[who], key)
		if len(sv.auth.sockets[who]) == 0 {
			delete(sv.auth.sockets, who)
		}
		sv.auth.mu.Unlock()
	}
}

// kickRevoked closes the live sockets of devices no longer in the devices file, whoever revoked
// them (the API, or smithy pair revoke editing the file).
func (sv *Server) kickRevoked() {
	if sv.Pair == nil {
		return
	}
	ds, err := sv.Pair.cached()
	if err != nil {
		return
	}
	sv.auth.mu.Lock()
	defer sv.auth.mu.Unlock()
	for id, socks := range sv.auth.sockets {
		if slices.ContainsFunc(ds, func(d Device) bool { return d.ID == id }) {
			continue
		}
		for _, cancel := range socks {
			cancel()
		}
	}
}

// WatchDevices writes devices' last-seen times (at most once per SeenFlush) and closes revoked
// devices' live sockets, every tick until ctx ends, then writes once more.
func (sv *Server) WatchDevices(ctx context.Context, every time.Duration) {
	if sv.Pair == nil {
		return
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			_ = sv.Pair.Flush(true)
			return
		case <-t.C:
			_ = sv.Pair.Flush(false)
			sv.kickRevoked()
		}
	}
}

// listDevices is GET /v1/devices: the paired devices, for the local owner only.
func (sv *Server) listDevices(w http.ResponseWriter, r *http.Request) {
	if !localOnly(w, r) {
		return
	}
	if sv.Pair == nil {
		writeJSON(w, 200, []Device{})
		return
	}
	ds, err := sv.Pair.Devices()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if ds == nil {
		ds = []Device{}
	}
	writeJSON(w, 200, ds)
}

// revokeDevice is DELETE /v1/devices/{id}: forgets a device and closes its live sockets, for the
// local owner only.
func (sv *Server) revokeDevice(w http.ResponseWriter, r *http.Request) {
	if !localOnly(w, r) {
		return
	}
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	if sv.Pair == nil {
		writeJSON(w, 404, map[string]string{"error": "pairing is off"})
		return
	}
	d, err := sv.Pair.Revoke(r.PathValue("id"))
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": err.Error()})
		return
	}
	sv.kickRevoked()
	_, _ = sv.Append("log", "", map[string]string{"line": "daemon: revoked device " + d.Name})
	writeJSON(w, 200, d)
}

// verifiedLogin is the Tailscale-User-Login of a request tailscale serve proxied, when the login
// is in daemon.allow and a whois of the peer tailscale serve names (X-Forwarded-For, over
// loopback) returns the same login. An unverified header counts for nothing.
func (sv *Server) verifiedLogin(r *http.Request) (string, bool) {
	login, ok := allowedLogin(r, sv.allowed())
	if !ok {
		return "", false
	}
	if node, ok := viaNode(r); ok {
		return login, node != "" && node == login
	}
	peer := servePeer(r)
	if peer == "" {
		return "", false
	}
	now := time.Now()
	sv.auth.mu.Lock()
	hit, cached := sv.auth.whois[peer]
	sv.auth.mu.Unlock()
	if !cached || now.Sub(hit.at) >= whoisTTL {
		run := sv.Whois
		if run == nil {
			run = tailscaleWhois
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		got, err := run(ctx, peer)
		cancel()
		if err != nil {
			return "", false
		}
		hit = whoisHit{login: strings.ToLower(strings.TrimSpace(got)), at: now}
		sv.auth.mu.Lock()
		if sv.auth.whois == nil || len(sv.auth.whois) >= maxTickets {
			sv.auth.whois = map[string]whoisHit{}
		}
		sv.auth.whois[peer] = hit
		sv.auth.mu.Unlock()
	}
	return login, hit.login != "" && hit.login == login
}

// servePeer is the tailnet address tailscale serve proxied a request for: the last
// X-Forwarded-For entry of a request that came over loopback, if it is a Tailscale IP.
func servePeer(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
		return ""
	}
	xff := r.Header.Values("X-Forwarded-For")
	if len(xff) == 0 {
		return ""
	}
	parts := strings.Split(xff[len(xff)-1], ",")
	ip := net.ParseIP(strings.TrimSpace(parts[len(parts)-1]))
	if ip == nil || !slices.ContainsFunc(tailnet, func(n *net.IPNet) bool { return n.Contains(ip) }) {
		return ""
	}
	return ip.String()
}

// tailscaleWhois asks the system Tailscale which login owns the node at ip.
func tailscaleWhois(ctx context.Context, ip string) (string, error) {
	out, err := exec.CommandContext(ctx, "tailscale", "whois", "--json", ip).Output()
	if err != nil {
		return "", fmt.Errorf("tailscale whois %s: %w", ip, err)
	}
	var w struct{ UserProfile struct{ LoginName string } }
	if err := json.Unmarshal(out, &w); err != nil {
		return "", err
	}
	return w.UserProfile.LoginName, nil
}

// TrustedProxyList parses daemon.trusted_proxies: a comma list of IPs or CIDRs of proxies whose
// X-Forwarded-For or CF-Connecting-IP names the real client.
func TrustedProxyList(s string) ([]*net.IPNet, error) {
	var out []*net.IPNet
	for _, f := range strings.Split(s, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if !strings.Contains(f, "/") {
			ip := net.ParseIP(f)
			if ip == nil {
				return nil, fmt.Errorf("daemon.trusted_proxies: %q is not an IP or CIDR", f)
			}
			bits := 128
			if ip.To4() != nil {
				ip, bits = ip.To4(), 32
			}
			out = append(out, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
			continue
		}
		_, n, err := net.ParseCIDR(f)
		if err != nil {
			return nil, fmt.Errorf("daemon.trusted_proxies: %q is not an IP or CIDR", f)
		}
		out = append(out, n)
	}
	return out, nil
}

// clientIP is the address a request came from: RemoteAddr, or, when that is a trusted proxy,
// CF-Connecting-IP or else the rightmost X-Forwarded-For entry that is not a trusted proxy.
func clientIP(r *http.Request, trusted []*net.IPNet) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	in := func(s string) bool {
		ip := net.ParseIP(s)
		return ip != nil && slices.ContainsFunc(trusted, func(n *net.IPNet) bool { return n.Contains(ip) })
	}
	if !in(host) {
		return host
	}
	if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); net.ParseIP(cf) != nil {
		return cf
	}
	var hops []string
	for _, v := range r.Header.Values("X-Forwarded-For") {
		hops = append(hops, strings.Split(v, ",")...)
	}
	for i := len(hops) - 1; i >= 0; i-- {
		h := strings.TrimSpace(hops[i])
		if net.ParseIP(h) == nil {
			break
		}
		if !in(h) {
			return h
		}
	}
	return host
}

// retryAfter is a Retry-After value: whole seconds, at least 1.
func retryAfter(d time.Duration) string {
	return strconv.Itoa(max(1, int(math.Ceil(d.Seconds()))))
}
