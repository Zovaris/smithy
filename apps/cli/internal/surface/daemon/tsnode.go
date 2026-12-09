package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"tailscale.com/tsnet"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// TailnetDir is <smithy home>/tsnet: the embedded node's state, with its private keys (0700).
func TailnetDir() string { return filepath.Join(layout.Home(), "tsnet") }

// nodeKey marks a request that came in over the embedded tailnet node; its value is the login
// WhoIs gave for the peer ("" for a tagged device or an unknown peer).
type nodeKey struct{}

func viaNode(r *http.Request) (login string, ok bool) {
	login, ok = r.Context().Value(nodeKey{}).(string)
	return login, ok
}

// nodeHandler serves h to tailnet peers of the embedded node. The peer's identity comes from
// WhoIs on the connection's address, never from a header: the login header and forwarding
// headers a peer sends are dropped, a tagged peer gets no login, and only the node's own names
// (names) are served, so no peer counts as this machine and a rebound DNS name gets nothing.
func nodeHandler(h http.Handler, names func() []string, whois func(ctx context.Context, addr string) (login string, tagged bool, err error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.ToLower(r.Host)
		if hh, _, err := net.SplitHostPort(host); err == nil {
			host = hh
		}
		if !slices.Contains(names(), strings.TrimSuffix(host, ".")) {
			http.Error(w, "misdirected request", http.StatusMisdirectedRequest)
			return
		}
		for _, k := range []string{LoginHeader, "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "CF-Connecting-IP", "X-Real-IP", "Forwarded"} {
			r.Header.Del(k)
		}
		login := ""
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		l, tagged, err := whois(ctx, r.RemoteAddr)
		cancel()
		if err == nil && !tagged {
			login = strings.ToLower(strings.TrimSpace(l))
		}
		if login != "" {
			r.Header.Set(LoginHeader, login)
		}
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), nodeKey{}, login)))
	})
}

// tailnetNode is the embedded tailnet node (tailscale.com/tsnet): it never runs unless the user
// asked with smithy remote on --tailnet.
type tailnetNode struct {
	mu      sync.Mutex
	srv     *tsnet.Server
	hs      *http.Server
	state   string
	serving bool
	err     string
}

// TailnetFromConfig is the node's settings saved by smithy remote on --tailnet; ok is false when
// the node is off.
func TailnetFromConfig() (api.TailnetStart, bool) {
	if config.Get("remote.tailnet", "off") != "on" {
		return api.TailnetStart{}, false
	}
	var tags []string
	for _, t := range strings.Split(config.Get("remote.tailnet_tags", ""), ",") {
		if t = strings.TrimSpace(t); t != "" {
			tags = append(tags, t)
		}
	}
	return api.TailnetStart{
		Name:       config.Get("remote.tailnet_name", ""),
		Tags:       tags,
		Ephemeral:  config.Get("remote.tailnet_ephemeral", "false") == "true",
		ControlURL: config.Get("remote.tailnet_control_url", ""),
	}, true
}

var tagRE = regexp.MustCompile(`^tag:[a-z0-9][a-z0-9-]*$`)

// CheckTailnetStart refuses a control URL that is not https (the node sends its keys there) and
// a tag that is not tag:<name>.
func CheckTailnetStart(o api.TailnetStart) error {
	if o.ControlURL != "" {
		u, err := url.Parse(o.ControlURL)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			return fmt.Errorf("--control-url must be an https URL: %q", o.ControlURL)
		}
	}
	for _, t := range o.Tags {
		if !tagRE.MatchString(t) {
			return fmt.Errorf("--tag must look like tag:server: %q", t)
		}
	}
	return nil
}

// StartTailnet starts the embedded node and serves the API on its HTTPS port 443, in the
// background; TailnetState says how far it got. Starting a running node does nothing.
func (sv *Server) StartTailnet(o api.TailnetStart) error {
	n := &sv.node
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.srv != nil {
		return nil
	}
	if err := CheckTailnetStart(o); err != nil {
		return err
	}
	dir := TailnetDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	name := o.Name
	if name == "" {
		h, _ := os.Hostname()
		name = "smithy-" + shortHost(h)
	}
	logf := func(format string, a ...any) {
		if strings.Contains(fmt.Sprintf(format, a...), "://") {
			return // a login URL adds a device for whoever opens it first: only remote on prints it
		}
		_, _ = sv.Append("log", "", map[string]string{"line": "tailnet: " + strings.TrimSpace(fmt.Sprintf(format, a...))})
	}
	s := &tsnet.Server{
		Dir:           dir,
		Hostname:      name,
		Ephemeral:     o.Ephemeral,
		AuthKey:       o.AuthKey,
		ControlURL:    o.ControlURL,
		AdvertiseTags: o.Tags,
		UserLogf:      logf,
		Logf:          func(string, ...any) {},
	}
	if err := s.Start(); err != nil {
		s.Close()
		return err
	}
	n.srv, n.state, n.err, n.serving = s, "starting", "", false
	go sv.serveTailnet(s)
	return nil
}

func (sv *Server) serveTailnet(s *tsnet.Server) {
	n := &sv.node
	fail := func(err error) {
		n.mu.Lock()
		if n.srv == s {
			n.state, n.err = "failed", err.Error()
		}
		n.mu.Unlock()
	}
	lc, err := s.LocalClient()
	if err != nil {
		fail(err)
		return
	}
	ln, err := s.ListenTLS("tcp", ":443")
	if err != nil {
		fail(err)
		return
	}
	whois := func(ctx context.Context, addr string) (string, bool, error) {
		w, err := lc.WhoIs(ctx, addr)
		if err != nil {
			return "", false, err
		}
		if w.Node != nil && w.Node.IsTagged() {
			return "", true, nil
		}
		if w.UserProfile == nil {
			return "", false, errors.New("no user")
		}
		return w.UserProfile.LoginName, false, nil
	}
	hs := &http.Server{Handler: nodeHandler(sv.Handler(), s.CertDomains, whois), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10}
	n.mu.Lock()
	if n.srv != s {
		n.mu.Unlock()
		ln.Close()
		return
	}
	n.hs, n.serving = hs, true
	n.mu.Unlock()
	_, _ = sv.Append("log", "", map[string]string{"line": "daemon: serving on the embedded tailnet node (HTTPS, port 443)"})
	if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fail(err)
	}
}

// StopTailnet stops the embedded node; its state stays in TailnetDir for the next start.
func (sv *Server) StopTailnet() {
	n := &sv.node
	n.mu.Lock()
	s, hs := n.srv, n.hs
	n.srv, n.hs, n.state, n.serving, n.err = nil, nil, "", false, ""
	n.mu.Unlock()
	if hs != nil {
		hs.Close()
	}
	if s != nil {
		s.Close()
	}
}

// TailnetState is the embedded node's state now.
func (sv *Server) TailnetState(ctx context.Context) api.TailnetStatus {
	n := &sv.node
	n.mu.Lock()
	s, st := n.srv, api.TailnetStatus{State: n.state, Serving: n.serving, Error: n.err}
	n.mu.Unlock()
	if s == nil {
		return api.TailnetStatus{State: "off"}
	}
	if st.State == "failed" {
		return st
	}
	lc, err := s.LocalClient()
	if err != nil {
		return st
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ts, err := lc.StatusWithoutPeers(ctx)
	if err != nil {
		return st
	}
	st.State, st.AuthURL = ts.BackendState, ts.AuthURL
	if ts.Self != nil {
		st.DNSName = strings.TrimSuffix(ts.Self.DNSName, ".")
		st.Tagged = ts.Self.Tags != nil && ts.Self.Tags.Len() > 0
		if u, ok := ts.User[ts.Self.UserID]; ok && !st.Tagged {
			st.Login = strings.ToLower(u.LoginName)
		}
	}
	return st
}

// tailnetAPI is GET, POST and DELETE /v1/remote/tailnet, for the daemon token only.
func (sv *Server) tailnetAPI(w http.ResponseWriter, r *http.Request) {
	if !localOnly(w, r) {
		return
	}
	switch r.Method {
	case http.MethodPost:
		var o api.TailnetStart
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&o); err != nil && !errors.Is(err, io.EOF) {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if err := sv.StartTailnet(o); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
	case http.MethodDelete:
		sv.StopTailnet()
	}
	writeJSON(w, 200, sv.TailnetState(r.Context()))
}
