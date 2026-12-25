package daemon

import (
	"net/http"

	"github.com/Zovaris/smithy/apps/cli/internal/work/stats"
)

// forgeStats is GET /v1/stats?period=24h|7d|30d (24h by default): the views of the forge read from
// local files, with the questions this daemon holds as the first rows of Decisions, and what its
// sessions did.
func (sv *Server) forgeStats(w http.ResponseWriter, r *http.Request) {
	sc, ok := sv.scoped(w, r)
	if !ok {
		return
	}
	p, ok := stats.ParsePeriod(r.URL.Query().Get("period"))
	if !ok {
		writeJSON(w, 400, map[string]string{"error": "period must be 24h, 7d or 30d"})
		return
	}
	now := timeIn(r)
	var s stats.Snapshot
	if sv.StatsDemo {
		s = stats.Demo(now)
	} else {
		s = stats.Load(now)
	}
	s.Period = p
	sv.mu.Lock()
	for id, l := range sv.sessions {
		s.Sessions = append(s.Sessions, stats.Session{ID: id, Title: l.s.Title, Created: l.s.Created, Failed: l.s.Status == StatusFailed})
	}
	sv.mu.Unlock()
	for _, d := range sv.Pending() {
		s.Waiting = append(s.Waiting, stats.Waiting{ID: d.ID, Question: d.Question, Session: d.Session, Options: d.Options, Asked: d.Asked})
	}
	if sc != nil {
		s = sc.snapshot(s)
	}
	writeJSON(w, 200, stats.Build(stats.Sanitize(s)))
}
