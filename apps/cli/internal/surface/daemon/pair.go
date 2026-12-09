package daemon

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
)

// PairTTL is how long a pairing code works.
const PairTTL = 5 * time.Minute

// PairMaxFails is how many wrong codes lock one address out for PairFailWindow.
const PairMaxFails = 5

// PairFailWindow is how long an address's wrong codes count against it.
const PairFailWindow = 15 * time.Minute

// PairGlobalFails is how many wrong codes from all addresses together, within PairFailWindow,
// cancel every open code; the owner then makes a new one with smithy pair.
const PairGlobalFails = 10

// SeenFlush is how often devices' last-seen times reach the devices file.
const SeenFlush = time.Minute

// The two scopes a device token carries: ScopeRW (the default) may do all a device may, browsing
// the disk and adding projects included; ScopeRO only reads.
const (
	ScopeRW = "rw"
	ScopeRO = "ro"
)

// codeAlphabet has no 0/O or 1/I/L, so a code read aloud survives.
const codeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// DevicesFile is <smithy home>/daemon.devices.json: the paired devices, token hashes only.
func DevicesFile() string { return filepath.Join(layout.Home(), "daemon.devices.json") }

// Device is one paired client.
type Device struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Hash     string    `json:"hash,omitempty"`
	Scope    string    `json:"scope"`
	Created  time.Time `json:"created"`
	LastSeen time.Time `json:"last_seen,omitzero"`
	LastAddr string    `json:"last_addr,omitempty"`
}

// ReadOnly reports whether the device may only read.
func (d Device) ReadOnly() bool { return d.Scope == ScopeRO }

// Pairing hands out one-time codes and checks the device tokens they were traded for.
type Pairing struct {
	File string
	Now  func() time.Time

	mu      sync.Mutex
	codes   map[string]openCode
	fails   map[string]failCount // wrong codes per remote address
	global  failCount            // wrong codes from all addresses
	cache   []Device             // the devices file as last read at stamp
	stamp   fileStamp
	seen    map[string]seenAt // last use per device id, not yet written
	flushed time.Time
}

type openCode struct {
	exp   time.Time
	scope string
}

type failCount struct {
	n     int
	since time.Time
}

type seenAt struct {
	at   time.Time
	addr string
}

type fileStamp struct {
	mod  time.Time
	size int64
}

func (p *Pairing) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func randomCode() string {
	limit := byte(256 - 256%len(codeAlphabet))
	out := make([]byte, 0, 9)
	b := make([]byte, 1)
	for len(out) < 9 {
		if len(out) == 4 {
			out = append(out, '-')
			continue
		}
		rand.Read(b)
		if b[0] < limit {
			out = append(out, codeAlphabet[int(b[0])%len(codeAlphabet)])
		}
	}
	return string(out)
}

// NewCode makes a read-write code that works once until it expires.
func (p *Pairing) NewCode() (string, time.Time) { return p.NewScopedCode(ScopeRW) }

// NewScopedCode makes a code whose device gets scope (ScopeRO, else ScopeRW). The owner asked for
// it, so it also lifts the global cap.
func (p *Pairing) NewScopedCode(scope string) (string, time.Time) {
	if scope != ScopeRO {
		scope = ScopeRW
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.codes == nil {
		p.codes = map[string]openCode{}
	}
	now := p.now()
	for c, pc := range p.codes {
		if !now.Before(pc.exp) {
			delete(p.codes, c)
		}
	}
	p.global = failCount{}
	c, exp := randomCode(), now.Add(PairTTL)
	p.codes[c] = openCode{exp: exp, scope: scope}
	return c, exp
}

var errBadCode = errors.New("unknown or expired code; make a new one with smithy pair on the server")

// LockedError refuses a redeem before its code is checked, after too many wrong codes; the
// caller may try again after RetryAfter.
type LockedError struct{ RetryAfter time.Duration }

func (e *LockedError) Error() string {
	return "too many wrong pairing codes; try again later, or make a new code with smithy pair on the server"
}

// Redeem trades code for a new device token saved under name.
func (p *Pairing) Redeem(code, name string) (string, error) { return p.RedeemFrom("", code, name) }

// RedeemFrom is Redeem for a caller at addr: PairMaxFails wrong codes within PairFailWindow lock
// that address out until the window ends; other addresses and open codes are untouched. At
// PairGlobalFails wrong codes from all addresses, every open code is cancelled and redeeming stays
// locked until the window ends or the owner makes a new code.
func (p *Pairing) RedeemFrom(addr, code, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 64 || strings.ContainsFunc(name, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return "", errors.New("bad device name")
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	p.mu.Lock()
	now := p.now()
	for a, f := range p.fails {
		if now.Sub(f.since) >= PairFailWindow {
			delete(p.fails, a)
		}
	}
	if now.Sub(p.global.since) >= PairFailWindow {
		p.global = failCount{}
	}
	if f := p.fails[addr]; f.n >= PairMaxFails {
		p.mu.Unlock()
		return "", &LockedError{RetryAfter: f.since.Add(PairFailWindow).Sub(now)}
	}
	if p.global.n >= PairGlobalFails {
		p.mu.Unlock()
		return "", &LockedError{RetryAfter: p.global.since.Add(PairFailWindow).Sub(now)}
	}
	var hit, scope string
	for c, pc := range p.codes {
		if subtle.ConstantTimeCompare([]byte(c), []byte(code)) == 1 && now.Before(pc.exp) {
			hit, scope = c, pc.scope
		}
	}
	if hit == "" {
		if p.fails == nil {
			p.fails = map[string]failCount{}
		}
		f, seen := p.fails[addr]
		if !seen {
			f.since = now
		}
		f.n++
		p.fails[addr] = f
		if p.global.n == 0 {
			p.global.since = now
		}
		if p.global.n++; p.global.n >= PairGlobalFails {
			clear(p.codes)
		}
		p.mu.Unlock()
		return "", errBadCode
	}
	held := p.codes[hit]
	delete(p.codes, hit)
	p.mu.Unlock()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := "smd_" + hex.EncodeToString(b)
	err := p.edit(func(ds []Device) ([]Device, error) {
		if slices.ContainsFunc(ds, func(d Device) bool { return d.Name == name }) {
			return nil, fmt.Errorf("a device named %q is already paired; smithy pair revoke it first or pick another name", name)
		}
		return append(ds, Device{ID: newDeviceID(ds), Name: name, Hash: hashToken(tok), Scope: scope, Created: now.UTC()}), nil
	})
	if err != nil {
		p.mu.Lock()
		p.codes[hit] = held
		p.mu.Unlock()
		return "", err
	}
	return tok, nil
}

func newDeviceID(ds []Device) string {
	b := make([]byte, 4)
	for {
		rand.Read(b)
		id := hex.EncodeToString(b)
		if !slices.ContainsFunc(ds, func(d Device) bool { return d.ID == id || d.Name == id }) {
			return id
		}
	}
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// load reads the devices file; a device from before ids and scopes gets the first 8 hex of its
// hash as id and ScopeRW, which is what it could do then.
func (p *Pairing) load() ([]Device, error) {
	b, err := os.ReadFile(p.File)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ds []Device
	if err := json.Unmarshal(b, &ds); err != nil {
		return nil, err
	}
	for i := range ds {
		if ds[i].ID == "" && len(ds[i].Hash) >= 8 {
			ds[i].ID = ds[i].Hash[:8]
		}
		if ds[i].Scope != ScopeRO {
			ds[i].Scope = ScopeRW
		}
	}
	return ds, nil
}

// cached is the devices file, read again only when its modification time or size moved.
func (p *Pairing) cached() ([]Device, error) {
	var st fileStamp
	if fi, err := os.Stat(p.File); err == nil {
		st = fileStamp{fi.ModTime(), fi.Size()}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	p.mu.Lock()
	if p.cache != nil && st == p.stamp {
		ds := p.cache
		p.mu.Unlock()
		return ds, nil
	}
	p.mu.Unlock()
	ds, err := p.load()
	if err != nil {
		return nil, err
	}
	if ds == nil {
		ds = []Device{}
	}
	p.mu.Lock()
	p.cache, p.stamp = ds, st
	p.mu.Unlock()
	return ds, nil
}

func (p *Pairing) edit(f func([]Device) ([]Device, error)) error {
	return config.WithLock(p.File, func() error {
		ds, err := p.load()
		if err != nil {
			return err
		}
		if ds, err = f(ds); err != nil {
			return err
		}
		if ds == nil {
			ds = []Device{}
		}
		if err := os.MkdirAll(filepath.Dir(p.File), 0o700); err != nil {
			return err
		}
		b, _ := json.MarshalIndent(ds, "", "  ")
		tmp := p.File + ".tmp"
		if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
			return err
		}
		_ = os.Chmod(tmp, 0o600)
		if err := os.Rename(tmp, p.File); err != nil {
			return err
		}
		p.mu.Lock()
		p.cache = nil
		p.mu.Unlock()
		return nil
	})
}

// Valid reports whether tok belongs to a paired device.
func (p *Pairing) Valid(tok string) bool { _, ok := p.Lookup(tok); return ok }

// Who is the name of the paired device holding tok.
func (p *Pairing) Who(tok string) (string, bool) {
	d, ok := p.Lookup(tok)
	return d.Name, ok
}

// Lookup is the paired device holding tok, without its hash.
func (p *Pairing) Lookup(tok string) (Device, bool) {
	if p == nil || len(tok) != 68 || !strings.HasPrefix(tok, "smd_") {
		return Device{}, false
	}
	ds, err := p.cached()
	if err != nil {
		return Device{}, false
	}
	h := hashToken(tok)
	for _, d := range ds {
		if subtle.ConstantTimeCompare([]byte(d.Hash), []byte(h)) == 1 {
			d.Hash = ""
			return d, true
		}
	}
	return Device{}, false
}

// Seen notes that device id made a request from addr, in memory; Flush writes it.
func (p *Pairing) Seen(id, addr string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.seen == nil {
		p.seen = map[string]seenAt{}
	}
	p.seen[id] = seenAt{p.now().UTC(), addr}
}

// Flush writes the last-seen times noted since the last write, at most once per SeenFlush unless
// force (shutdown).
func (p *Pairing) Flush(force bool) error {
	p.mu.Lock()
	now := p.now()
	if len(p.seen) == 0 || !force && now.Sub(p.flushed) < SeenFlush {
		p.mu.Unlock()
		return nil
	}
	seen := p.seen
	p.seen, p.flushed = nil, now
	p.mu.Unlock()
	return p.edit(func(ds []Device) ([]Device, error) {
		for i, d := range ds {
			if s, ok := seen[d.ID]; ok && s.at.After(d.LastSeen) {
				ds[i].LastSeen, ds[i].LastAddr = s.at, s.addr
			}
		}
		return ds, nil
	})
}

// Devices lists the paired devices, without hashes, with last-seen times not yet written.
func (p *Pairing) Devices() ([]Device, error) {
	ds, err := p.load()
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range ds {
		ds[i].Hash = ""
		if s, ok := p.seen[ds[i].ID]; ok && s.at.After(ds[i].LastSeen) {
			ds[i].LastSeen, ds[i].LastAddr = s.at, s.addr
		}
	}
	return ds, err
}

// Revoke forgets the device whose name, else id, is key and returns it.
func (p *Pairing) Revoke(key string) (Device, error) {
	var gone Device
	err := p.edit(func(ds []Device) ([]Device, error) {
		i := slices.IndexFunc(ds, func(d Device) bool { return d.Name == key })
		if i < 0 {
			i = slices.IndexFunc(ds, func(d Device) bool { return d.ID == key })
		}
		if i < 0 {
			return nil, fmt.Errorf("no paired device %q", key)
		}
		gone = ds[i]
		gone.Hash = ""
		return slices.Delete(ds, i, i+1), nil
	})
	return gone, err
}

// tailnet holds the address ranges Tailscale hands out: CGNAT IPv4 and its ULA IPv6 prefix.
var tailnet = []*net.IPNet{mustCIDR("100.64.0.0/10"), mustCIDR("fd7a:115c:a1e0::/48")}

func mustCIDR(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return n
}

// CheckRemoteListen accepts daemon.listen: a Tailscale ip:port. That listener is plain HTTP, so
// only the tailnet's own encryption keeps pairing codes and device tokens off the wire; it takes
// only paired devices' bearer tokens, never the daemon token or the Tailscale login header.
func CheckRemoteListen(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return fmt.Errorf("daemon.listen takes host:port, not %q", addr)
	}
	if CheckLoopback(addr) == nil {
		return fmt.Errorf("daemon.listen %q is loopback; the daemon already listens there", addr)
	}
	ip := net.ParseIP(host)
	if ip != nil && slices.ContainsFunc(tailnet, func(n *net.IPNet) bool { return n.Contains(ip) }) {
		return nil
	}
	return fmt.Errorf("daemon.listen %q is not a Tailscale IP; the listener is plain HTTP, so use this machine's Tailscale IP (100.64.0.0/10 or fd7a:115c:a1e0::/48), or leave daemon.listen empty and put a TLS proxy such as tailscale serve in front of the loopback port", addr)
}
