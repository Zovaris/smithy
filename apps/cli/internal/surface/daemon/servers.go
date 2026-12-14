package daemon

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/net/bridge"
	"github.com/Zovaris/smithy/apps/cli/internal/net/qr"
	"github.com/Zovaris/smithy/apps/cli/internal/net/remote"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// RemoteServer is a saved server the web switcher can reach through this daemon.
type RemoteServer struct{ Name, URL, Token string }

type serverRow struct {
	Name     string            `json:"name"`
	ID       string            `json:"id,omitempty"`
	URL      string            `json:"url"`
	Online   bool              `json:"online"`
	Version  string            `json:"version,omitempty"`
	Agents   []string          `json:"agents"`
	Sessions []json.RawMessage `json:"sessions"`
	Err      string            `json:"error,omitempty"`
}

// localOnly lets only the daemon token through: saved servers' tokens and this machine's
// settings never serve a tailnet login or a paired device.
func localOnly(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("X-Smithy-Who") != "local" {
		writeJSON(w, 403, map[string]string{"error": "this needs this machine's daemon token"})
		return false
	}
	return true
}

// listServers is GET /v1/servers: the saved servers with their status, agents and sessions.
func (sv *Server) listServers(w http.ResponseWriter, r *http.Request) {
	if !localOnly(w, r) {
		return
	}
	ss, err := sv.servers()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	def := ""
	if sv.ServersFile != "" {
		l, _ := remote.Load(sv.ServersFile)
		def = l.Default
	}
	host, _ := os.Hostname()
	// self is this daemon, so a client shows a saved server that is this machine once.
	self := map[string]string{"id": sv.ID, "host": host}
	writeJSON(w, 200, map[string]any{"servers": probeAll(r.Context(), ss), "default": def, "self": self})
}

// editServer is PATCH /v1/servers/{name} {name?, default?}: renames a saved server and makes it
// (or local) the default.
func (sv *Server) editServer(w http.ResponseWriter, r *http.Request) {
	if !writeGuard(w, r) {
		return
	}
	var req struct {
		Name    string `json:"name"`
		Default bool   `json:"default"`
	}
	if !readBody(w, r, &req, `{"name":…,"default":true}`) {
		return
	}
	if sv.ServersFile == "" {
		writeJSON(w, 503, map[string]string{"error": "saved servers are off"})
		return
	}
	name := r.PathValue("name")
	if req.Name != "" && name != remote.Local {
		if err := remote.Rename(sv.ServersFile, name, req.Name); err != nil {
			writeJSON(w, 400, map[string]string{"error": text.Clean(err.Error())})
			return
		}
		name = strings.ToLower(strings.TrimSpace(req.Name))
	}
	if req.Default {
		if err := remote.Use(sv.ServersFile, name); err != nil {
			writeJSON(w, 404, map[string]string{"error": text.Clean(err.Error())})
			return
		}
	}
	writeJSON(w, 200, map[string]string{"name": name})
}

// listPeers is GET /v1/peers: the Tailscale peers running smithy that are not saved yet.
func (sv *Server) listPeers(w http.ResponseWriter, r *http.Request) {
	if !localOnly(w, r) {
		return
	}
	out := []remote.Found{}
	if sv.Peers == nil {
		writeJSON(w, 200, map[string]any{"peers": out})
		return
	}
	fs, err := sv.Peers(r.Context())
	ss, _ := sv.servers()
	for _, f := range fs {
		if !slices.ContainsFunc(ss, func(s RemoteServer) bool { return s.URL == f.URL }) {
			out = append(out, f)
		}
	}
	res := map[string]any{"peers": out}
	if err != nil {
		res["error"] = text.Clean(err.Error())
	}
	writeJSON(w, 200, res)
}

// joinFor is the join string for code and its QR modules (one string per row, 1 dark), or ""
// when nothing names a route another machine reaches this daemon on.
func (sv *Server) joinFor(ctx context.Context, code string) (string, []string) {
	if sv.Reach == nil {
		return "", nil
	}
	inv := sv.Reach(ctx)
	if len(inv.Routes) == 0 {
		return "", nil
	}
	inv.Code = code
	js := inv.String()
	q, err := qr.Encode(js)
	if err != nil {
		return js, nil
	}
	rows := make([]string, q.Size())
	for y := range rows {
		b := make([]byte, q.Size())
		for x := range b {
			b[x] = '0'
			if q.Dark(x, y) {
				b[x] = '1'
			}
		}
		rows[y] = string(b)
	}
	return js, rows
}

func probeAll(ctx context.Context, ss []RemoteServer) []serverRow {
	rows := make([]serverRow, len(ss))
	var wg sync.WaitGroup
	for i, s := range ss {
		wg.Add(1)
		go func() { defer wg.Done(); rows[i] = probeServer(ctx, s) }()
	}
	wg.Wait()
	return rows
}

// WatchServers probes the saved servers every interval while a client follows the servers
// topic, and pushes it when a status changed: one probe per daemon instead of one per tab.
func (sv *Server) WatchServers(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if sv.Hub().Subscribers(TopicServers) == 0 {
			continue
		}
		if ss, err := sv.servers(); err == nil && len(ss) > 0 {
			sv.Changed(TopicServers, probeAll(ctx, ss))
		}
	}
}

func probeServer(ctx context.Context, s RemoteServer) serverRow {
	row := serverRow{Name: s.Name, URL: s.URL, Agents: []string{}, Sessions: []json.RawMessage{}}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	get := func(path string, v any) error {
		c := &Client{Base: s.URL, Token: s.Token}
		req, err := c.NewRequest(ctx, "GET", path, nil)
		if err != nil {
			return err
		}
		res, err := c.HTTPClient().Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return &url.Error{Op: "GET", URL: path, Err: errStatus(res.Status)}
		}
		return json.NewDecoder(http.MaxBytesReader(nil, res.Body, 4<<20)).Decode(v)
	}
	var h struct {
		Smithy  bool   `json:"smithy"`
		Version string `json:"version"`
		ID      string `json:"id"`
	}
	if err := get("/v1/hello", &h); err != nil || !h.Smithy {
		row.Err = "offline"
		return row
	}
	row.Online, row.Version, row.ID = true, h.Version, h.ID
	var setup struct {
		Agents []struct {
			Name  string `json:"name"`
			Ready bool   `json:"ready"`
		} `json:"agents"`
	}
	if err := get("/v1/setup", &setup); err != nil {
		row.Err = err.Error()
		return row
	}
	for _, a := range setup.Agents {
		if a.Ready {
			row.Agents = append(row.Agents, a.Name)
		}
	}
	var sl struct {
		Sessions []json.RawMessage `json:"sessions"`
	}
	if err := get("/v1/sessions", &sl); err != nil {
		row.Err = err.Error()
		return row
	}
	if sl.Sessions != nil {
		row.Sessions = sl.Sessions
	}
	return row
}

type errStatus string

func (e errStatus) Error() string { return string(e) }

func (sv *Server) servers() ([]RemoteServer, error) {
	if sv.Servers == nil {
		if sv.ServersFile == "" {
			return nil, nil
		}
		l, err := remote.Load(sv.ServersFile)
		out := make([]RemoteServer, 0, len(l.Servers))
		for _, s := range l.Servers {
			out = append(out, RemoteServer{Name: s.Name, URL: s.URL, Token: s.Token})
		}
		return out, err
	}
	return sv.Servers()
}

// proxyServer is /v1/servers/{name}/v1/...: the same API on a saved server, sent with its token.
func (sv *Server) proxyServer(w http.ResponseWriter, r *http.Request) {
	if !localOnly(w, r) || !ownOrigin(w, r) {
		return
	}
	rest := "/" + r.PathValue("rest")
	if rest != "/v1" && !strings.HasPrefix(rest, "/v1/") || strings.Contains(rest, "..") {
		http.NotFound(w, r)
		return
	}
	ss, err := sv.servers()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	var target *RemoteServer
	for i := range ss {
		if ss[i].Name == r.PathValue("name") {
			target = &ss[i]
		}
	}
	if target == nil {
		writeJSON(w, 404, map[string]string{"error": "no saved server " + r.PathValue("name")})
		return
	}
	raw := target.URL
	var via http.RoundTripper
	if bridge.Is(raw) {
		t, err := bridge.Parse(raw)
		if err != nil {
			writeJSON(w, 502, map[string]string{"error": "bad server url"})
			return
		}
		raw, via = bridge.Base, bridge.HTTPClient(t, 0).Transport
	}
	u, err := url.Parse(raw)
	if err != nil {
		writeJSON(w, 502, map[string]string{"error": "bad server url"})
		return
	}
	rp := &httputil.ReverseProxy{
		Transport:     via,
		FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme, pr.Out.URL.Host = u.Scheme, u.Host
			pr.Out.URL.Path = strings.TrimRight(u.Path, "/") + rest
			pr.Out.URL.RawPath = ""
			pr.Out.Host = u.Host
			for _, h := range []string{"Authorization", "Cookie", "Origin", "Referer", "X-Smithy-Who", "X-Smithy-Scope", "X-Smithy-Hook", LoginHeader, "Sec-Fetch-Site", VersionHeader} {
				pr.Out.Header.Del(h)
			}
			if target.Token != "" {
				pr.Out.Header.Set("Authorization", "Bearer "+target.Token)
			}
		},
	}
	rp.ServeHTTP(w, r)
}
