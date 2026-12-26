package daemon

import (
	"net/http"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

// timeIn is now in the reader's time zone (?tz=America/Bogota), whose days the counts follow; the
// daemon's own when it names none this machine knows.
func timeIn(r *http.Request) time.Time {
	if tz := r.URL.Query().Get("tz"); tz != "" {
		if l, err := time.LoadLocation(tz); err == nil {
			return time.Now().In(l)
		}
	}
	return time.Now()
}

// tokenUsage is GET /v1/usage?session=<id>: the token use smithy stats reads from the events
// log, for the session, today, the last 7 days and all time, per agent and model.
func (sv *Server) tokenUsage(w http.ResponseWriter, r *http.Request) {
	sc, ok := sv.scoped(w, r)
	if !ok {
		return
	}
	es, err := events.Read(time.Time{}, 0)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if sc != nil {
		es = sc.events(es)
	}
	writeJSON(w, 200, events.Tally(es, timeIn(r), r.URL.Query().Get("session")))
}

// lifeUsage is GET /v1/usage/life: lifetime totals, streaks, the last 53 weeks per local day and
// the last 7 days, from the events log.
func (sv *Server) lifeUsage(w http.ResponseWriter, req *http.Request) {
	r, err := sv.life.Report(timeIn(req), estimate)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, r)
}

// budget is GET /v1/usage/budget: today's reported spend and auto.max_cost_per_day, the figures
// the TUI shows as "$x today · cap $y".
func (sv *Server) budget(w http.ResponseWriter, _ *http.Request) {
	t := time.Now()
	es, err := events.Read(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()), 0)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	b := events.Budget{Today: events.Spend(es, t, 1)[0]}
	if s, err := auto.LoadSettings(); err == nil {
		b.Cap = s.MaxCostPerDay
	}
	writeJSON(w, 200, b)
}

// estimate prices a run that recorded no cost from the model feed, the provider read from the
// model id's family; nil when the family or model is not listed.
func estimate(model string, u usage.Usage) *float64 {
	m := strings.ToLower(model)
	p := ""
	switch {
	case strings.HasPrefix(m, "claude-"):
		p = "anthropic"
	case strings.HasPrefix(m, "gpt-"), strings.HasPrefix(m, "codex-"), len(m) > 1 && m[0] == 'o' && m[1] >= '1' && m[1] <= '9':
		p = "openai"
	case strings.HasPrefix(m, "gemini-"):
		p = "gemini"
	case strings.HasPrefix(m, "deepseek-"):
		p = "deepseek"
	case strings.Contains(m, "/"):
		p = "openrouter"
	default:
		return nil
	}
	return apiloop.Cost(p, model, u)
}
