//go:build harness

package daemon

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"

	livech "github.com/Zovaris/smithy/internal/live"
)

// TopicEvents is the live topic carrying the whole event log; its seq
// is the store's, so a client resumes from the last event it has, across daemon restarts.
const TopicEvents = "events"

// Topics clients watch instead of polling: a push on one means "read it again" (ADR 0018).
const (
	TopicTend  = "tend"
	TopicLinks = "links"
	// TopicWorkflows pushes {"workflow": name} when a run starts, makes progress or ends.
	TopicWorkflows = "workflows"
	// TopicBench pushes when a web-started bench run starts, logs more or ends.
	TopicBench = "bench"
	// TopicServers pushes when a saved server's status changed (probed while someone watches).
	TopicServers = "servers"
)

// kindTopics are the event kinds that also touch a watched topic, published as the event lands.
var kindTopics = map[string]string{KindSessionLinks: TopicLinks, KindSessionLink: TopicLinks, KindSessionUnlink: TopicLinks}

type liveHub struct {
	once sync.Once
	hub  *livech.Hub
	mu   sync.Mutex
	last map[string][32]byte
}

// Changed publishes on topic when v differs from what it was last time (by its JSON); the
// caller leaves out fields that change every read, like a checked time.
func (sv *Server) Changed(topic string, v any) bool {
	b, err := json.Marshal(v)
	if err != nil {
		return false
	}
	sum := sha256.Sum256(b)
	sv.live.mu.Lock()
	if sv.live.last == nil {
		sv.live.last = map[string][32]byte{}
	}
	prev, seen := sv.live.last[topic]
	sv.live.last[topic] = sum
	sv.live.mu.Unlock()
	if seen && prev == sum {
		return false
	}
	sv.Hub().Publish(topic, struct{}{})
	return true
}

// Hub is the daemon's live channel hub (ADR 0018), started on first use.
func (sv *Server) Hub() *livech.Hub {
	sv.live.once.Do(func() {
		h := livech.NewHub()
		h.Snapshot = sv.jobSnapshot
		h.Backlog = func(topic string, since int64) ([]livech.Item, bool) {
			if topic != TopicEvents {
				return nil, false
			}
			evs, err := sv.st.Since(since)
			if err != nil {
				return nil, false
			}
			out := make([]livech.Item, 0, len(evs))
			for _, e := range evs {
				if sv.cleanCodexEvent(&e) {
					out = append(out, livech.Item{Seq: e.Seq, Data: e})
				}
			}
			return out, true
		}
		sv.mu.Lock()
		last, wake := sv.lastSeq, sv.wake
		sv.mu.Unlock()
		h.SetSeq(TopicEvents, last)
		sv.live.hub = h
		go sv.pumpEvents(last, wake)
	})
	return sv.live.hub
}

// pumpEvents publishes each new store event to the events topic, for the daemon's lifetime.
func (sv *Server) pumpEvents(last int64, wake chan struct{}) {
	for {
		<-wake
		sv.mu.Lock()
		wake = sv.wake
		sv.mu.Unlock()
		evs, err := sv.st.Since(last)
		if err != nil {
			continue
		}
		touched := map[string]bool{}
		for _, e := range evs {
			last = e.Seq
			if t := kindTopics[e.Kind]; t != "" {
				touched[t] = true
			}
			if sv.cleanCodexEvent(&e) {
				sv.live.hub.PublishAt(TopicEvents, e.Seq, e)
			}
		}
		for t := range touched {
			sv.live.hub.Publish(t, struct{}{})
		}
	}
}

// liveSocket is GET /v1/live. A browser cannot set headers on a WebSocket, so the route takes
// the token as ?token= (moved into the Authorization header before the usual check) and must
// come from this page's own origin.
func (sv *Server) liveSocket(w http.ResponseWriter, r *http.Request) {
	if !ownOrigin(w, r) {
		return
	}
	sv.clients.Add(1)
	defer func() { sv.touch(); sv.clients.Add(-1) }()
	sv.Hub().ServeHTTP(w, r)
}

// ownOrigin refuses, with a 403, a browser request from another page's origin.
func ownOrigin(w http.ResponseWriter, r *http.Request) bool {
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		if err != nil || !strings.EqualFold(u.Host, r.Host) {
			http.Error(w, "foreign origin", http.StatusForbidden)
			return false
		}
	}
	return true
}

// liveToken moves a /v1/live ?token= into the Authorization header and out of the URL, also for
// a saved server's live channel through the proxy (/v1/servers/<name>/v1/live).
func liveToken(r *http.Request) {
	p := r.URL.Path
	if p != "/v1/live" && !(strings.HasPrefix(p, "/v1/servers/") && strings.HasSuffix(p, "/v1/live")) || r.Header.Get("Authorization") != "" {
		return
	}
	q := r.URL.Query()
	if t := q.Get("token"); t != "" {
		r.Header.Set("Authorization", "Bearer "+t)
		q.Del("token")
		r.URL.RawQuery = q.Encode()
	}
}
