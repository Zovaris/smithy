package daemon

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/net/tunnel"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// cfState is the daemon's quick tunnel: cloudflared and the loopback listener it forwards to.
type cfState struct {
	mu  sync.Mutex
	t   *tunnel.Tunnel
	srv *http.Server
}

// BinDir is <smithy home>/bin, where smithy keeps the cloudflared it downloaded.
func BinDir() string { return filepath.Join(layout.Home(), "bin") }

func (sv *Server) cloudflareStatus(w http.ResponseWriter, r *http.Request) {
	if !localOnly(w, r) {
		return
	}
	writeJSON(w, 200, sv.cfStatus())
}

func (sv *Server) cfStatus() api.Tunnel {
	sv.cf.mu.Lock()
	defer sv.cf.mu.Unlock()
	if sv.cf.t == nil {
		return api.Tunnel{}
	}
	return api.Tunnel{On: true, URL: sv.cf.t.URL, Started: sv.cf.t.Started}
}

// cloudflareOn is POST /v1/remote/cloudflare: it starts a quick tunnel, or answers the running
// one. cloudflared forwards to a listener of its own that serves RemoteHandler, as daemon.listen
// does: paired devices only, never the daemon token, the Tailscale login header ignored.
func (sv *Server) cloudflareOn(w http.ResponseWriter, r *http.Request) {
	if !localOnly(w, r) {
		return
	}
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		Bin string `json:"bin"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req)
	if err := sv.startTunnel(req.Bin); err != nil {
		writeJSON(w, 502, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	writeJSON(w, 200, sv.cfStatus())
}

// startTunnel runs bin (the CLI found it: its PATH may differ from the daemon's), or the
// cloudflared tunnel.Find picks.
func (sv *Server) startTunnel(bin string) error {
	sv.cf.mu.Lock()
	defer sv.cf.mu.Unlock()
	if sv.cf.t != nil {
		return nil
	}
	ctx := sv.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	rh := sv.RemoteHandler()
	via := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rh.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), tunnelKey{}, true)))
	})
	srv := &http.Server{Handler: via, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	run := sv.Cloudflared
	if run == nil {
		run = func(ctx context.Context, target string) (*tunnel.Tunnel, error) {
			if bin == "" {
				var err error
				if bin, err = tunnel.Find(BinDir()); err != nil {
					return nil, err
				}
			}
			return tunnel.Start(ctx, bin, target, 45*time.Second)
		}
	}
	t, err := run(ctx, "http://"+ln.Addr().String())
	if err != nil {
		srv.Close()
		return err
	}
	sv.cf.t, sv.cf.srv = t, srv
	_, _ = sv.Append("log", "", map[string]string{"line": "daemon: cloudflare quick tunnel " + t.URL + " -> " + ln.Addr().String() + " (paired devices only)"})
	go func() {
		<-t.Done()
		sv.cf.mu.Lock()
		if sv.cf.t == t {
			sv.cf.t, sv.cf.srv = nil, nil
			srv.Close()
			_, _ = sv.Append("log", "", map[string]string{"line": "daemon: cloudflare quick tunnel stopped; smithy remote on --cloudflare starts one with a new URL"})
		}
		sv.cf.mu.Unlock()
	}()
	return nil
}

func (sv *Server) cloudflareOff(w http.ResponseWriter, r *http.Request) {
	if !localOnly(w, r) {
		return
	}
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	writeJSON(w, 200, map[string]bool{"stopped": sv.StopTunnel()})
}

type tunnelKey struct{}

// viaTunnel reports a request that came in through the quick tunnel: from cloudflared on
// loopback, but from anyone on the internet.
func viaTunnel(r *http.Request) bool {
	ok, _ := r.Context().Value(tunnelKey{}).(bool)
	return ok
}

// cloudflaredNet is cloudflared's address on the tunnel listener: there CF-Connecting-IP, which
// Cloudflare's edge sets, names the client.
var cloudflaredNet = []*net.IPNet{{IP: net.IPv4(127, 0, 0, 1).To4(), Mask: net.CIDRMask(32, 32)}}

// clientAddr is the request's client for the pairing limits and last-seen addresses.
func (sv *Server) clientAddr(r *http.Request) string {
	if viaTunnel(r) {
		return clientIP(r, cloudflaredNet)
	}
	return clientIP(r, sv.TrustedProxies)
}

// StopTunnel ends the quick tunnel, if one runs, and reports whether one did.
func (sv *Server) StopTunnel() bool {
	sv.cf.mu.Lock()
	t, srv := sv.cf.t, sv.cf.srv
	sv.cf.t, sv.cf.srv = nil, nil
	sv.cf.mu.Unlock()
	if t == nil {
		return false
	}
	t.Stop()
	srv.Close()
	return true
}
