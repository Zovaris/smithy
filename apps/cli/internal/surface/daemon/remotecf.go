package daemon

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/net/qr"
	"github.com/Zovaris/smithy/apps/cli/internal/net/remote"
	"github.com/Zovaris/smithy/apps/cli/internal/net/tunnel"
)

// cfReachWait is how long remote on --cloudflare waits for the new URL to answer (Cloudflare's
// DNS takes a few seconds).
var cfReachWait = 90 * time.Second

const cfDocs = "https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/downloads/"

// cloudflareOn is `smithy remote on --cloudflare`: consent, cloudflared (asking before a
// download), the daemon's tunnel, a check through the public URL, then the join string.
func cloudflareOn(ctx context.Context, e *RemoteEnv) int {
	fail := func(err error) int { fmt.Fprintln(e.Err, "smithy remote:", err); return 1 }
	fmt.Fprintln(e.Out, "Cloudflare quick tunnel: a temporary public https URL, meant for testing (Cloudflare's words).\nAnyone with the URL reaches this daemon's front door; only paired devices get in, and pairing needs the one-time code.")
	if !e.Ask("start a quick tunnel to this daemon? smithy runs: cloudflared tunnel --no-autoupdate --url <daemon>") {
		return fail(errors.New("not started"))
	}
	bin, err := e.FindCF()
	if errors.Is(err, tunnel.ErrNotFound) {
		a := tunnel.Assets[runtime.GOOS+"/"+runtime.GOARCH]
		if a.Name == "" {
			return fail(fmt.Errorf("cloudflared not found and smithy pins none for %s/%s; install it (%s), then run this again", runtime.GOOS, runtime.GOARCH, cfDocs))
		}
		if !e.Ask(fmt.Sprintf("cloudflared not found. download cloudflared %s (%s, sha256 pinned in smithy) from github.com/cloudflare/cloudflared to %s?", tunnel.Version, a.Name, BinDir())) {
			return fail(fmt.Errorf("not downloaded; install cloudflared yourself (%s) or set SMITHY_CLOUDFLARED, then run this again", cfDocs))
		}
		if bin, err = e.FetchCF(ctx); err != nil {
			return fail(err)
		}
		fmt.Fprintf(e.Out, "downloaded %s (sha256 checked)\n", bin)
	}
	if err != nil {
		return fail(err)
	}
	i, fresh, err := Ensure(e.Running, e.Start)
	if err != nil {
		return fail(fmt.Errorf("could not start the daemon: %w", err))
	}
	if fresh {
		fmt.Fprintf(e.Out, "started the smithy daemon in the background (pid %d, %s); it keeps running until smithy stop\n", i.PID, i.Addr)
	}
	t, err := e.CF(ctx, i, "POST", bin)
	if err != nil {
		return fail(fmt.Errorf("cloudflare tunnel: %w", err))
	}
	fmt.Fprintf(e.Out, "tunnel: %s -> this daemon (paired devices only)\n", t.URL)
	id := e.ID()
	if err := reachTunnel(ctx, e, t.URL, id); err != nil {
		fmt.Fprintf(e.Out, "warning: %s does not answer yet (%v); Cloudflare can take a minute, the join string below may still work\n", t.URL, err)
	}
	c, err := e.Code(ctx, i)
	if err != nil {
		return fail(fmt.Errorf("pairing code: %w", err))
	}
	inv := remote.Invite{Routes: []string{t.URL}, Code: c.Code, ID: id, Name: shortHost(e.Host)}
	js := inv.String()
	fmt.Fprintf(e.Out, "\non the other machine (one use, until %s):\n\n  smithy join %s\n\n", c.Expires.Local().Format("15:04:05"), js)
	if !e.NoQR {
		if q, err := qr.Encode(js); err == nil {
			fmt.Fprint(e.Out, q.Terminal())
		}
	}
	fmt.Fprintln(e.Out, "the URL changes every time the tunnel starts; it stops with the daemon or smithy remote off --cloudflare")
	return 0
}

// reachTunnel waits until the public URL answers hello as this daemon.
func reachTunnel(ctx context.Context, e *RemoteEnv, url, id string) error {
	ctx, cancel := context.WithTimeout(ctx, cfReachWait)
	defer cancel()
	for {
		h, err := e.Reach(ctx, url)
		if err == nil && h.ID == id {
			return nil
		}
		if err == nil {
			err = fmt.Errorf("another daemon answered (id %s)", h.ID)
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(2 * time.Second):
		}
	}
}

func cloudflareStatus(ctx context.Context, e *RemoteEnv) int {
	i := e.Running()
	if i == nil {
		fmt.Fprintln(e.Out, "daemon: not running")
		return 0
	}
	t, err := e.CF(ctx, i, "GET", "")
	if err != nil {
		fmt.Fprintln(e.Err, "smithy remote:", err)
		return 1
	}
	if !t.On {
		fmt.Fprintln(e.Out, "cloudflare tunnel: off (smithy remote on --cloudflare starts one)")
		return 0
	}
	fmt.Fprintf(e.Out, "cloudflare tunnel: %s, since %s\n", t.URL, t.Started.Local().Format("15:04:05"))
	return 0
}

func cloudflareOff(ctx context.Context, e *RemoteEnv) int {
	i := e.Running()
	if i == nil {
		fmt.Fprintln(e.Out, "cloudflare tunnel: off (the daemon is not running)")
		return 0
	}
	if _, err := e.CF(ctx, i, "DELETE", ""); err != nil {
		fmt.Fprintln(e.Err, "smithy remote:", err)
		return 1
	}
	fmt.Fprintln(e.Out, "cloudflare tunnel stopped; paired devices keep their tokens until smithy pair revoke")
	return 0
}
