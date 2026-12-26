package daemon

import (
	"net/http"
	"sync"
	"time"

	livech "github.com/Zovaris/smithy/apps/cli/internal/surface/live"
)

// routeCounts counts API requests by mux pattern since the daemon started, for the
// measurement plan (requests per route, ADR 0018): GET /v1/metrics reads them.
type routeCounts struct {
	mu sync.Mutex
	n  map[string]int64
}

func (c *routeCounts) add(pattern string) {
	if pattern == "" {
		pattern = "(none)"
	}
	c.mu.Lock()
	if c.n == nil {
		c.n = map[string]int64{}
	}
	c.n[pattern]++
	c.mu.Unlock()
}

func (c *routeCounts) snapshot() map[string]int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]int64, len(c.n))
	for k, v := range c.n {
		out[k] = v
	}
	return out
}

// Metrics is GET /v1/metrics: requests per route and the live channel's counters since start.
type Metrics struct {
	Since    time.Time        `json:"since"`
	Requests map[string]int64 `json:"requests"`
	Live     livech.Stats     `json:"live"`
}

// counted serves r on mux and counts it under the pattern that matched.
func (sv *Server) counted(mux *http.ServeMux, w http.ResponseWriter, r *http.Request) {
	_, pattern := mux.Handler(r)
	sv.routes.add(pattern)
	w, done := packing(w, r)
	defer done()
	mux.ServeHTTP(w, r)
}

func (sv *Server) metrics(w http.ResponseWriter, r *http.Request) {
	if !localOnly(w, r) {
		return
	}
	writeJSON(w, 200, Metrics{Since: sv.started.UTC(), Requests: sv.routes.snapshot(), Live: sv.Hub().Stats()})
}
