package daemon

import (
	"net/http"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/work/stats"
)

// forgeStats is GET /v1/stats: the views of the forge read from local files, with the questions
// this daemon holds as the first rows of Decisions.
func (sv *Server) forgeStats(w http.ResponseWriter, r *http.Request) {
	sc, ok := sv.scoped(w, r)
	if !ok {
		return
	}
	now := time.Now()
	var s stats.Snapshot
	if sv.StatsDemo {
		s = stats.Demo(now)
	} else {
		s = stats.Load(now)
	}
	for _, d := range sv.Pending() {
		s.Waiting = append(s.Waiting, stats.Waiting{ID: d.ID, Question: d.Question, Session: d.Session, Options: d.Options, Asked: d.Asked})
	}
	if sc != nil {
		s = sc.snapshot(s)
	}
	writeJSON(w, 200, stats.Build(stats.Sanitize(s)))
}
