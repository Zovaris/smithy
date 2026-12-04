package daemon

import (
	"net/http"
	"time"

	"github.com/Zovaris/smithy/internal/stats"
)

// forgeStats is GET /v1/stats: the views of the forge read from local files, with the questions
// this daemon holds as the first rows of Decisions.
func (sv *Server) forgeStats(w http.ResponseWriter, _ *http.Request) {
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
	writeJSON(w, 200, stats.Build(stats.Sanitize(s)))
}
