package daemon

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/net/qr"
	"github.com/Zovaris/smithy/apps/cli/internal/net/remote"
	"github.com/Zovaris/smithy/apps/cli/internal/net/tunnel"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// RemoteUsage is the text for `smithy remote --help`.
const RemoteUsage = `usage: smithy remote [on | status | off] [--yes] [--no-qr] [--tailnet ... | --cloudflare]
Lets your other machines use this daemon, over your tailnet (system Tailscale):
  on       checks Tailscale is running and logged in, asks before it runs tailscale serve in the
           background (HTTPS on this machine's *.ts.net name), offers your own Tailscale login for
           daemon.allow, starts the daemon if needed and prints a join string (and a QR code):
           on the other machine, smithy join <string> pairs, saves it and opens smithy there.
           The string holds a one-time code: one use, 5 minutes.
  status   Tailscale's state, whether serve points at the daemon, daemon.allow
  off      asks, then stops tailscale serve on port 443 (paired devices stay; smithy pair revoke)
--yes answers yes to every question; --no-qr skips the QR code.
--tailnet  no system Tailscale: the daemon joins your tailnet itself as a new device (embedded
           node, state and keys in ~/.smithy/tsnet) and serves HTTPS there; it prints a login URL
           unless --auth-key-file <file> (or TS_AUTHKEY) holds an auth key; --name <device>,
           --tag tag:x (repeat), --ephemeral, --control-url <url> (Headscale, best effort).
           off --tailnet stops the node; status shows it.
--cloudflare  no account needed: a Cloudflare quick tunnel instead of Tailscale, after asking. It
           gives a temporary public https://*.trycloudflare.com URL (Cloudflare: for testing);
           devices still need the pairing code. It runs cloudflared from PATH or
           SMITHY_CLOUDFLARED; with none, it asks before it downloads cloudflared ` + tunnel.Version + `
           (sha256 pinned in smithy) to ~/.smithy/bin. The URL changes every time the tunnel
           starts; it stops with the daemon or smithy remote off --cloudflare.
Other transports (--ssh) are not available yet.`

// RemoteEnv is what RemoteCmd reads and does; zero fields take the real ones.
type RemoteEnv struct {
	Out, Err  io.Writer
	Tailscale func(ctx context.Context, args ...string) ([]byte, error)
	Ask       func(q string) bool   // a yes/no question; nil: stdin when it is a terminal
	Running   func() *Info          // the running daemon, nil when none runs
	Start     func() (*Info, error) // starts one in the background
	Code      func(context.Context, *Info) (api.PairCode, error)
	ID        func() string                 // this daemon's id
	Get       func(key string) string       // config
	Set       func(key, value string) error // user config
	Host      string
	NoQR      bool
	// Node asks the daemon about its embedded tailnet node (GET, POST to start, DELETE).
	Node func(ctx context.Context, i *Info, method string, o *api.TailnetStart) (api.TailnetStatus, error)
	Poll time.Duration // how often remote on --tailnet checks the node; 0: 1s
	Wait time.Duration // how long it waits for login and HTTPS; 0: 10 minutes
	// Cloudflare picks the quick tunnel (--cloudflare) instead of Tailscale.
	Cloudflare bool
	FindCF     func() (string, error)                                                            // the cloudflared to run; tunnel.ErrNotFound: none
	FetchCF    func(ctx context.Context) (string, error)                                         // downloads the pinned cloudflared
	CF         func(ctx context.Context, i *Info, method string, bin string) (api.Tunnel, error) // /v1/remote/cloudflare
	Reach      func(ctx context.Context, url string) (remote.Hello, error)                       // hello through the public URL
}

// IDFile is <smithy home>/daemon.id.
func IDFile() string { return filepath.Join(layout.Home(), "daemon.id") }

// LoadID reads this daemon's id, making a random one the first time.
func LoadID(path string) (string, error) {
	if b, err := os.ReadFile(path); err == nil {
		if id := strings.TrimSpace(string(b)); id != "" {
			return id, nil
		}
	}
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	id := hex.EncodeToString(b)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	return id, os.WriteFile(path, []byte(id+"\n"), 0o600)
}

func (e *RemoteEnv) defaults() {
	if e.Out == nil {
		e.Out = os.Stdout
	}
	if e.Err == nil {
		e.Err = os.Stderr
	}
	if e.Tailscale == nil {
		e.Tailscale = remote.Tailscale
	}
	if e.Ask == nil {
		in := bufio.NewReader(os.Stdin)
		tty := isTerminal(os.Stdin)
		e.Ask = func(q string) bool {
			if !tty {
				fmt.Fprintln(e.Out, q+" (no terminal to ask; run again with --yes)")
				return false
			}
			fmt.Fprint(e.Out, q+" [Y/n] ")
			l, _ := in.ReadString('\n')
			l = strings.ToLower(strings.TrimSpace(l))
			return l == "" || l == "y" || l == "yes"
		}
	}
	if e.Running == nil {
		e.Running = Running
	}
	if e.Start == nil {
		e.Start = func() (*Info, error) {
			port, err := ConfigPort()
			if err != nil {
				return nil, err
			}
			return StartBackground(port, Lifecycle{Mode: Persistent}, nil)
		}
	}
	if e.Code == nil {
		e.Code = func(ctx context.Context, i *Info) (api.PairCode, error) {
			tok, err := LoadToken(TokenFile(), false)
			if err != nil {
				return api.PairCode{}, err
			}
			return (&Client{Base: i.URL(), Token: tok}).PairCode(ctx, ScopeRW)
		}
	}
	if e.Node == nil {
		e.Node = func(ctx context.Context, i *Info, method string, o *api.TailnetStart) (api.TailnetStatus, error) {
			tok, err := LoadToken(TokenFile(), false)
			if err != nil {
				return api.TailnetStatus{}, err
			}
			return (&Client{Base: i.URL(), Token: tok}).Tailnet(ctx, method, o)
		}
	}
	if e.Poll == 0 {
		e.Poll = time.Second
	}
	if e.Wait == 0 {
		e.Wait = 10 * time.Minute
	}
	if e.ID == nil {
		e.ID = func() string { id, _ := LoadID(IDFile()); return id }
	}
	if e.Get == nil {
		e.Get = func(k string) string { return config.Get(k, "") }
	}
	if e.Set == nil {
		e.Set = func(k, v string) error { return config.Set(config.UserFile(), k, v) }
	}
	if e.Host == "" {
		e.Host, _ = os.Hostname()
	}
	if e.FindCF == nil {
		e.FindCF = func() (string, error) { return tunnel.Find(BinDir()) }
	}
	if e.FetchCF == nil {
		e.FetchCF = func(ctx context.Context) (string, error) {
			return tunnel.Download(ctx, &http.Client{Timeout: 5 * time.Minute}, tunnel.ReleaseBase, BinDir())
		}
	}
	if e.CF == nil {
		e.CF = func(ctx context.Context, i *Info, method, bin string) (api.Tunnel, error) {
			tok, err := LoadToken(TokenFile(), false)
			if err != nil {
				return api.Tunnel{}, err
			}
			return (&Client{Base: i.URL(), Token: tok}).Cloudflare(ctx, method, bin)
		}
	}
	if e.Reach == nil {
		e.Reach = func(ctx context.Context, url string) (remote.Hello, error) {
			return remote.HelloAt(ctx, url, 10*time.Second)
		}
	}
}

// allowReader reads daemon.allow at most once per ttl.
func allowReader(ttl time.Duration) func() []string {
	var mu sync.Mutex
	var at time.Time
	var cur []string
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		if time.Since(at) > ttl {
			cur, at = AllowList(config.Get("daemon.allow", "")), time.Now()
		}
		return cur
	}
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// RemoteCmd runs `smithy remote`.
func RemoteCmd(args []string, e *RemoteEnv) int {
	sub, yes := "status", false
	var rest []string
	var tn *tailnetFlags
	for k := 0; k < len(args); k++ {
		a := args[k]
		value := func() (string, bool) {
			if k+1 >= len(args) || args[k+1] == "" {
				return "", false
			}
			k++
			return args[k], true
		}
		switch a {
		case "--tailnet":
			tn = &tailnetFlags{}
			continue
		case "--name", "--tag", "--auth-key-file", "--control-url":
			v, ok := value()
			if !ok || tn == nil {
				return badRemoteArgs(e)
			}
			switch a {
			case "--name":
				tn.Name = v
			case "--tag":
				tn.Tags = append(tn.Tags, v)
			case "--auth-key-file":
				tn.keyFile = v
			case "--control-url":
				tn.ControlURL = v
			}
			continue
		case "--ephemeral":
			if tn == nil {
				return badRemoteArgs(e)
			}
			tn.Ephemeral = true
			continue
		}
		switch a {
		case "-h", "--help", "help":
			fmt.Fprintln(os.Stdout, RemoteUsage)
			return 0
		case "--yes", "-y":
			yes = true
		case "--no-qr":
			e.NoQR = true
		case "--tailscale":
		case "--cloudflare":
			e.Cloudflare = true
		case "--ssh", "--public":
			if e.Out == nil {
				e.Out = os.Stdout
			}
			fmt.Fprintf(e.Out, "smithy remote: %s is not available yet; smithy remote on uses this machine's Tailscale\n", a)
			return 2
		default:
			rest = append(rest, a)
		}
	}
	if len(rest) > 0 {
		sub, rest = rest[0], rest[1:]
	}
	e.defaults()
	if yes {
		e.Ask = func(q string) bool { fmt.Fprintln(e.Out, q+" yes (--yes)"); return true }
	}
	if len(rest) > 0 {
		fmt.Fprintln(e.Err, RemoteUsage)
		return 2
	}
	ctx := context.Background()
	if tn != nil {
		switch sub {
		case "on":
			return tailnetOn(ctx, e, tn)
		case "status":
			return tailnetStatus(ctx, e)
		case "off":
			return tailnetOff(ctx, e)
		}
	}
	switch {
	case e.Cloudflare && sub == "on":
		return cloudflareOn(ctx, e)
	case e.Cloudflare && sub == "status":
		return cloudflareStatus(ctx, e)
	case e.Cloudflare && sub == "off":
		return cloudflareOff(ctx, e)
	}
	switch sub {
	case "on":
		return remoteOn(ctx, e)
	case "status":
		return remoteStatus(ctx, e)
	case "off":
		return remoteOff(ctx, e)
	}
	fmt.Fprintln(e.Err, RemoteUsage)
	return 2
}

func (e *RemoteEnv) tailnet(ctx context.Context) (remote.TSStatus, error) {
	b, err := e.Tailscale(ctx, "status", "--json")
	if err != nil {
		return remote.TSStatus{}, err
	}
	st, err := remote.ParseStatus(b)
	if err != nil {
		return st, err
	}
	if p := st.Problem(); p != "" {
		return st, errors.New(p)
	}
	if st.SelfDNS == "" {
		return st, errors.New("this machine has no MagicDNS name; turn on MagicDNS and HTTPS in the Tailscale admin console (https://login.tailscale.com/admin/dns)")
	}
	return st, nil
}

func (e *RemoteEnv) served(ctx context.Context, port int) bool {
	b, err := e.Tailscale(ctx, "serve", "status", "--json")
	return err == nil && remote.ServesPort(b, port)
}

func port(i *Info) int {
	_, p, _ := net.SplitHostPort(i.Addr)
	n, _ := strconv.Atoi(p)
	return n
}

func remoteOn(ctx context.Context, e *RemoteEnv) int {
	fail := func(err error) int { fmt.Fprintln(e.Err, "smithy remote:", err); return 1 }
	st, err := e.tailnet(ctx)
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
	p := port(i)
	base := "https://" + st.SelfDNS
	if e.served(ctx, p) {
		fmt.Fprintf(e.Out, "tailscale serve already sends %s to this daemon (127.0.0.1:%d)\n", base, p)
	} else {
		cmd := fmt.Sprintf("tailscale serve --bg %d", p)
		if !e.Ask(fmt.Sprintf("serve this daemon on your tailnet at %s? smithy runs: %s", base, cmd)) {
			return fail(fmt.Errorf("not served; run %s yourself, then smithy remote on", cmd))
		}
		if _, err := e.Tailscale(ctx, "serve", "--bg", strconv.Itoa(p)); err != nil {
			return fail(fmt.Errorf("%w\n(HTTPS certificates must be on for the tailnet: https://login.tailscale.com/admin/dns)", err))
		}
		fmt.Fprintf(e.Out, "serving %s -> 127.0.0.1:%d\n", base, p)
	}
	return e.invite(ctx, i, base, st.SelfLogin, shortHost(st.SelfHost, e.Host))
}

// invite offers login for daemon.allow, then prints a join string for base.
func (e *RemoteEnv) invite(ctx context.Context, i *Info, base, login, name string) int {
	fail := func(err error) int { fmt.Fprintln(e.Err, "smithy remote:", err); return 1 }
	allow := AllowList(e.Get("daemon.allow"))
	if login != "" && !contains(allow, login) {
		if e.Ask(fmt.Sprintf("let your own Tailscale login %s in from your other machines without pairing (daemon.allow)?", login)) {
			if err := e.Set("daemon.allow", strings.Join(append(allow, login), ",")); err != nil {
				return fail(err)
			}
			fmt.Fprintf(e.Out, "daemon.allow: %s\n", strings.Join(append(allow, login), ","))
		}
	}
	c, err := e.Code(ctx, i)
	if err != nil {
		return fail(fmt.Errorf("pairing code: %w", err))
	}
	inv := remote.Invite{Routes: []string{base}, Code: c.Code, ID: e.ID(), Name: name}
	if l := e.Get("daemon.listen"); l != "" {
		inv.Routes = append(inv.Routes, "http://"+l)
	}
	js := inv.String()
	fmt.Fprintf(e.Out, "\non the other machine (one use, until %s):\n\n  smithy join %s\n\n", c.Expires.Local().Format("15:04:05"), js)
	if !e.NoQR {
		if q, err := qr.Encode(js); err == nil {
			fmt.Fprint(e.Out, q.Terminal())
		}
	}
	fmt.Fprintln(e.Out, "a new string: smithy remote on again (or smithy pair); devices: smithy pair list")
	return 0
}

// reach is how another machine reaches the daemon on port: its tailscale serve URL when this
// machine serves it, then daemon.listen; the id and a short host name come with it.
func reach(ctx context.Context, port int) remote.Invite {
	e := &RemoteEnv{}
	e.defaults()
	inv := remote.Invite{ID: e.ID(), Name: shortHost(e.Host)}
	if st, err := e.tailnet(ctx); err == nil {
		inv.Name = shortHost(st.SelfHost, e.Host)
		if e.served(ctx, port) {
			inv.Routes = append(inv.Routes, "https://"+st.SelfDNS)
		}
	}
	if l := e.Get("daemon.listen"); l != "" {
		inv.Routes = append(inv.Routes, "http://"+l)
	}
	return inv
}

func shortHost(names ...string) string {
	for _, n := range names {
		if n, _, _ = strings.Cut(strings.TrimSpace(n), "."); n != "" {
			return strings.ToLower(n)
		}
	}
	return "server"
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func remoteStatus(ctx context.Context, e *RemoteEnv) int {
	st, err := e.tailnet(ctx)
	if err != nil {
		fmt.Fprintln(e.Out, "tailscale:", err)
		return 1
	}
	fmt.Fprintf(e.Out, "tailscale: running as %s (%s)\n", orDash(st.SelfLogin), st.SelfDNS)
	i := e.Running()
	switch {
	case i == nil:
		fmt.Fprintln(e.Out, "daemon: not running")
	case e.served(ctx, port(i)):
		fmt.Fprintf(e.Out, "serve: https://%s -> 127.0.0.1:%d\n", st.SelfDNS, port(i))
	default:
		fmt.Fprintf(e.Out, "serve: not served (smithy remote on serves it)\n")
	}
	fmt.Fprintf(e.Out, "daemon.allow: %s\n", orDash(e.Get("daemon.allow")))
	return 0
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func remoteOff(ctx context.Context, e *RemoteEnv) int {
	if _, err := e.tailnet(ctx); err != nil {
		fmt.Fprintln(e.Err, "smithy remote:", err)
		return 1
	}
	cmd := "tailscale serve --https=443 off"
	if !e.Ask("stop serving this daemon on your tailnet? smithy runs: " + cmd) {
		return 1
	}
	if _, err := e.Tailscale(ctx, "serve", "--https=443", "off"); err != nil {
		fmt.Fprintln(e.Err, "smithy remote:", err)
		return 1
	}
	fmt.Fprintln(e.Out, "stopped serving; paired devices keep their tokens until smithy pair revoke")
	return 0
}
