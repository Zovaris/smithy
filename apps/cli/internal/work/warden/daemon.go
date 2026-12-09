package warden

import (
	"errors"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
)

func daemonDoctor(r *report) {
	i, err := daemon.ReadInfo()
	switch {
	case err != nil:
		r.warn("daemon: "+err.Error(), "remove "+daemon.InfoFile()+" if no daemon runs")
	case i == nil:
	case daemon.CheckLoopback(i.Addr) != nil:
		r.bad("daemon: listening beyond loopback at "+i.Addr, "stop it (kill "+strconv.Itoa(i.PID)+"); smithy daemon only binds 127.0.0.1")
	case !auto.AliveAs(i.PID, i.PIDStart):
		f, pid, start := daemon.InfoFile(), i.PID, i.PIDStart
		r.offer("remove stale "+f, func() error {
			if now, err := daemon.ReadInfo(); err == nil && now != nil && (now.PID != pid || now.PIDStart != start) {
				return errors.New("a daemon wrote it again; left it")
			}
			return os.Remove(f)
		})
		r.warn("daemon: stale "+daemon.InfoFile()+" (pid "+strconv.Itoa(i.PID)+" is gone)", "start it again (smithy daemon --bg) or remove the file")
	default:
		r.ok("daemon: running (pid " + strconv.Itoa(i.PID) + ", http://" + i.Addr + ")")
	}
	if a := strings.TrimSpace(config.Get("daemon.allow", "")); a != "" {
		r.warn("daemon.allow is set ("+a+"): the daemon checks the Tailscale-User-Login header with tailscale whois, but a local user who knows an allowed peer's tailnet address can still pose as it",
			"keep it only on a single-user machine, or smithy config unset daemon.allow and pair each device instead (smithy pair)")
		port, _ := daemon.ConfigPort()
		if i != nil {
			if _, p, err := net.SplitHostPort(i.Addr); err == nil {
				port, _ = strconv.Atoi(p)
			}
		}
		tailscaleDoctor(r, tsRun, port)
	}
	if tp := strings.TrimSpace(config.Get("daemon.trusted_proxies", "")); tp != "" {
		nets, err := daemon.TrustedProxyList(tp)
		if err != nil {
			r.bad(err.Error()+"; the daemon will not start", "smithy config set daemon.trusted_proxies <proxy ip>[,<cidr>]")
		}
		for _, n := range nets {
			if ones, _ := n.Mask.Size(); ones < 8 {
				r.warn("daemon.trusted_proxies has "+n.String()+": any client can name its own address in X-Forwarded-For and dodge the pairing lockout",
					"list only your proxies' own addresses")
				break
			}
		}
	}
	if _, err := os.Stat(daemon.TokenFile()); err == nil {
		if _, err := daemon.LoadToken(daemon.TokenFile(), false); err != nil {
			f := daemon.TokenFile()
			if fi, err := os.Lstat(f); err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o077 != 0 {
				r.offer("chmod 600 "+f, func() error { return os.Chmod(f, 0o600) })
			}
			r.bad("daemon token: "+err.Error(), "chmod 600 "+daemon.TokenFile())
		}
	}
}
