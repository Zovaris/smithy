package daemon

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	livech "github.com/Zovaris/smithy/apps/cli/internal/surface/live"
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
		h.Backlog = func(topic string, since int64, compact bool) ([]livech.Item, bool) {
			if topic != TopicEvents {
				return nil, false
			}
			if compact {
				items, err := sv.shortHistory(since)
				return items, err == nil
			}
			evs, err := sv.st.Since(since)
			if err != nil {
				return nil, false
			}
			out := make([]livech.Item, 0, len(evs))
			for _, e := range openStarts(evs) {
				out = append(out, livech.Item{Seq: e.Seq, Data: e})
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

// openStarts is evs without the start of each call that has ended: a client that reads the log from the
// beginning needs the end only. The call of a stopped turn has no end, so its start stays to tell of it.
func openStarts(evs []store.Event) []store.Event {
	ended := map[string]bool{}
	keep := make([]bool, len(evs))
	for i, e := range slices.Backward(evs) {
		keep[i] = true
		switch e.Kind {
		case KindSessionTool, KindSessionToolStart:
			var t struct{ ID string }
			_ = json.Unmarshal(e.Data, &t)
			call := e.Session + "|" + t.ID
			if e.Kind == KindSessionTool {
				ended[call] = true
			} else {
				keep[i] = !ended[call]
			}
		}
	}
	out := evs[:0]
	for i, e := range evs {
		if keep[i] {
			out = append(out, e)
		}
	}
	return out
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
			sv.live.hub.PublishAt(TopicEvents, e.Seq, e)
		}
		for t := range touched {
			sv.live.hub.Publish(t, struct{}{})
		}
	}
}

// liveSocket is GET /v1/live. A browser cannot set headers on a WebSocket, so it opens the route
// with a ticket from POST /v1/live/ticket, and must come from this
// page's own origin. Revoking a paired device closes its sockets.
func (sv *Server) liveSocket(w http.ResponseWriter, r *http.Request) {
	if !ownOrigin(w, r) {
		return
	}
	if nearby(r) {
		r.Header.Del("Sec-WebSocket-Extensions") // nothing to save: no compression
	}
	sv.clients.Add(1)
	defer func() { sv.touch(); sv.clients.Add(-1) }()
	r, done := sv.trackSocket(r)
	defer done()
	sv.Hub().ServeHTTP(w, r)
}

// ownOrigin refuses, with a 403, a browser request from another page's origin unless it is listed
// in daemon.origins.
func ownOrigin(w http.ResponseWriter, r *http.Request) bool {
	if o := r.Header.Get("Origin"); o != "" && !allowedOrigin(r) {
		u, err := url.Parse(o)
		if err != nil || !strings.EqualFold(u.Host, r.Host) {
			http.Error(w, "foreign origin", http.StatusForbidden)
			return false
		}
	}
	return true
}
