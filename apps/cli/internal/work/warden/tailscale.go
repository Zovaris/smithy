package warden

import (
	"context"
	"fmt"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/net/remote"
)

// tsRun runs the tailscale CLI; tests replace it.
var tsRun = remote.Tailscale

// tailscaleDoctor checks what smithy remote on set up: Tailscale found, running and logged in,
// and tailscale serve pointing at the daemon's port.
func tailscaleDoctor(r *report, run func(context.Context, ...string) ([]byte, error), port int) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	b, err := run(ctx, "status", "--json")
	if err != nil {
		r.warn("tailscale: "+err.Error(), "install or start Tailscale, or smithy config unset daemon.allow if no other machine uses this daemon")
		return
	}
	st, err := remote.ParseStatus(b)
	if err != nil {
		r.warn("tailscale: "+err.Error(), "check tailscale status")
		return
	}
	if p := st.Problem(); p != "" {
		r.warn("tailscale: "+p, "your other machines cannot reach this daemon until it runs")
		return
	}
	sb, err := run(ctx, "serve", "status", "--json")
	if err != nil || !remote.ServesPort(sb, port) {
		r.warn(fmt.Sprintf("tailscale: serve does not serve this daemon (127.0.0.1:%d)", port), "smithy remote on")
		return
	}
	r.ok("tailscale: https://" + st.SelfDNS + " serves this daemon")
}
