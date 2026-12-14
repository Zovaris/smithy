package daemon

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// APIVersion is the REST and live API a client speaks with this daemon, reported in State. It
// goes up only on a change an older bundled client (the desktop app, the detached PWA) cannot
// read; such a client offers the daemon's own UI instead.
const APIVersion = 1

// OriginList parses daemon.origins: a comma list of exact page origins (scheme://host[:port]) a
// detached client may call the API from. Only https, or http on a loopback host for local
// testing; no wildcard, path or query.
func OriginList(s string) ([]string, error) {
	var out []string
	for _, f := range strings.Split(s, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		u, err := url.Parse(f)
		if err != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || strings.Contains(u.Host, "*") {
			return nil, fmt.Errorf("daemon.origins: %q is not an origin like https://host[:port]", f)
		}
		if u.Scheme != "https" && (u.Scheme != "http" || !loopbackHost(u.Hostname())) {
			return nil, fmt.Errorf("daemon.origins: %q must be https (http only on localhost)", f)
		}
		out = append(out, strings.ToLower(u.Scheme+"://"+u.Host))
	}
	return out, nil
}

func loopbackHost(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

type originKey struct{}

// cors answers for a page on an origin listed in daemon.origins: it echoes that exact origin (never
// *, never credentials: the client sends a bearer token), answers the preflight itself and marks
// the request so sameOrigin and ownOrigin let it through. Any other Origin gets no CORS header and
// meets the usual guards. It reports whether the request was answered (a preflight).
func (sv *Server) cors(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	o := r.Header.Get("Origin")
	if o == "" || !slices.Contains(sv.Origins, o) {
		return r, false
	}
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", o)
	h.Add("Vary", "Origin")
	if preflight(r) {
		h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE")
		h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Smithy-Version")
		h.Set("Access-Control-Max-Age", "600")
		w.WriteHeader(http.StatusNoContent)
		return r, true
	}
	return r.WithContext(context.WithValue(r.Context(), originKey{}, true)), false
}

// preflight reports whether r is a CORS preflight: an OPTIONS that names the method it will send.
func preflight(r *http.Request) bool {
	return r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != ""
}

// answersPreflight reports whether cors answers r itself with no route reached: a preflight from an
// origin listed in daemon.origins. The container listener lets only these through without a token.
func (sv *Server) answersPreflight(r *http.Request) bool {
	o := r.Header.Get("Origin")
	return o != "" && slices.Contains(sv.Origins, o) && preflight(r)
}

func allowedOrigin(r *http.Request) bool {
	ok, _ := r.Context().Value(originKey{}).(bool)
	return ok
}
