package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// TSStatus is what smithy reads from `tailscale status --json`.
type TSStatus struct {
	State     string // BackendState: Running, NeedsLogin, Stopped, NeedsMachineAuth, Starting, NoState
	SelfHost  string
	SelfDNS   string // MagicDNS name without the trailing dot
	SelfIP    string // first IPv4
	SelfLogin string
	Peers     []Peer // online peers, sorted by host
}

// ParseStatus reads `tailscale status --json`.
func ParseStatus(b []byte) (TSStatus, error) {
	type node struct {
		HostName     string
		DNSName      string
		TailscaleIPs []string
		Online       bool
		OS           string
		UserID       json.Number
	}
	var raw struct {
		BackendState string
		Self         *node
		User         map[string]struct{ LoginName string }
		Peer         map[string]node
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return TSStatus{}, fmt.Errorf("tailscale status: %w", err)
	}
	ipv4 := func(ips []string) string {
		for _, a := range ips {
			if !strings.Contains(a, ":") {
				return a
			}
		}
		return ""
	}
	st := TSStatus{State: raw.BackendState}
	if s := raw.Self; s != nil {
		st.SelfHost, st.SelfDNS, st.SelfIP = s.HostName, strings.TrimSuffix(s.DNSName, "."), ipv4(s.TailscaleIPs)
		st.SelfLogin = strings.ToLower(raw.User[s.UserID.String()].LoginName)
	}
	for _, p := range raw.Peer {
		if p.Online {
			st.Peers = append(st.Peers, Peer{Host: p.HostName, DNS: strings.TrimSuffix(p.DNSName, "."), IP: ipv4(p.TailscaleIPs), OS: p.OS})
		}
	}
	sortPeers(st.Peers)
	return st, nil
}

// Problem is why this machine cannot use the tailnet, with the fix; "" when it is running.
func (s TSStatus) Problem() string {
	switch s.State {
	case "", "Running":
		return ""
	case "NeedsLogin":
		return "Tailscale is not logged in: run tailscale up (or log in from the Tailscale app)"
	case "Stopped":
		return "Tailscale is stopped: run tailscale up (or turn it on in the Tailscale app)"
	case "NeedsMachineAuth":
		return "this machine waits for approval in the Tailscale admin console (https://login.tailscale.com/admin/machines)"
	case "Starting", "NoState":
		return "Tailscale is starting; try again in a moment"
	default:
		return "Tailscale is " + s.State
	}
}

var errNotFound = errors.New("not found")

// TailscaleBin finds the tailscale CLI: SMITHY_TAILSCALE, then PATH, then where the macOS and
// Windows apps install it (their CLI is not on PATH).
func TailscaleBin(env, goos string, look func(string) (string, error), exists func(string) bool) (string, error) {
	if env != "" {
		return env, nil
	}
	if p, err := look("tailscale"); err == nil {
		return p, nil
	}
	var known []string
	switch goos {
	case "darwin":
		known = []string{"/Applications/Tailscale.app/Contents/MacOS/Tailscale"}
	case "windows":
		known = []string{`C:\Program Files\Tailscale\tailscale.exe`}
	}
	for _, p := range known {
		if exists(p) {
			return p, nil
		}
	}
	return "", errors.New("tailscale not found: install it from https://tailscale.com/download, or set SMITHY_TAILSCALE to its path")
}

// Tailscale runs the tailscale CLI found by TailscaleBin and returns its stdout; a failure carries
// its stderr.
func Tailscale(ctx context.Context, args ...string) ([]byte, error) {
	bin, err := TailscaleBin(os.Getenv("SMITHY_TAILSCALE"), runtime.GOOS, exec.LookPath, func(p string) bool {
		_, err := os.Stat(p)
		return err == nil
	})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return out, fmt.Errorf("tailscale %s: %s", strings.Join(args, " "), msg)
		}
		return out, fmt.Errorf("tailscale %s: %w", strings.Join(args, " "), err)
	}
	return out, nil
}

// ServesPort reports whether `tailscale serve status --json` proxies to this machine's port.
func ServesPort(b []byte, port int) bool {
	var st struct {
		Web map[string]struct {
			Handlers map[string]struct{ Proxy string }
		}
	}
	if json.Unmarshal(b, &st) != nil {
		return false
	}
	want := strconv.Itoa(port)
	for _, w := range st.Web {
		for _, h := range w.Handlers {
			p := h.Proxy
			if !strings.Contains(p, "://") {
				p = "http://" + p
			}
			u, err := url.Parse(p)
			if err != nil {
				continue
			}
			host := u.Hostname()
			if u.Port() == want && (host == "127.0.0.1" || host == "localhost" || host == "::1") {
				return true
			}
		}
	}
	return false
}
