package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/models"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/pool"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usagescript"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

// LimitWindow is one usage window of an agent's plan: its id ("five_hour", "seven_day", "month",
// else "<n>m"), its length in minutes, the share used (0 to 1), when it resets (Unix seconds) and
// the agent's own status word. Only what the agent reported: a figure it did not give is absent.
type LimitWindow struct {
	ID          string  `json:"id"`
	Minutes     int     `json:"minutes,omitempty"`
	Utilization float64 `json:"utilization"`
	ResetsAt    int64   `json:"resets_at,omitempty"`
	Status      string  `json:"status,omitempty"`
	// Label is a usage script's own name for the window.
	Label string `json:"label,omitempty"`
}

// AgentLimits is what smithy knows of one agent's plan limits. Source says where the windows
// came from: "session" (claude's rate_limit_event in a turn), "cli" (the agent's own CLI asked
// for the account's limits) or "script" (the user's usage script Script, docs/usage-scripts.md;
// Error is why its last run gave nothing, SpendToday the spend it reported). LimitedUntil is a pool account's recorded usage limit (smithy pool);
// Turns the agent's runs in the last 7 days, the order of the list.
type AgentLimits struct {
	Agent        string        `json:"agent"`
	Source       string        `json:"source,omitempty"`
	At           int64         `json:"at,omitempty"`
	Windows      []LimitWindow `json:"windows"`
	LimitedUntil int64         `json:"limited_until,omitempty"`
	Turns        int           `json:"turns"`
	Script       string        `json:"script,omitempty"`
	Error        string        `json:"error,omitempty"`
	SpendToday   *float64      `json:"spend_today,omitempty"`
}

// UsageLimits is GET /v1/usage/limits.
type UsageLimits struct {
	Agents []AgentLimits `json:"agents"`
}

// LimitProbe asks an agent's own CLI for the signed-in account's windows.
type LimitProbe func(context.Context) ([]models.Window, error)

// limitProbeAge is how long a CLI's answer is served before it is asked again.
const limitProbeAge = 5 * time.Minute

var defaultLimitProbes = map[string]LimitProbe{"codex": models.CodexLimits}

// limitState is the windows the daemon holds between requests: claude's as its turns reported
// them (replayed from the store at start), and each CLI's last answer.
type limitState struct {
	mu      sync.Mutex
	claude  PlanLimits
	claudeT time.Time
	probed  map[string]probedLimits
	scripts map[string]*scriptRun
}

type probedLimits struct {
	at      time.Time
	windows []models.Window
	ok      bool
	err     string
}

// keepLimits merges one session_limits event: claude names one window per event, so each window
// stays until a newer report of it.
func (sv *Server) keepLimits(p PlanLimits, at time.Time) {
	l := &sv.limits
	l.mu.Lock()
	defer l.mu.Unlock()
	if p.FiveHour != nil {
		l.claude.FiveHour = p.FiveHour
	}
	if p.SevenDay != nil {
		l.claude.SevenDay = p.SevenDay
	}
	if at.After(l.claudeT) {
		l.claudeT = at
	}
}

func windowID(minutes int) string { return usagescript.WindowID(minutes) }

// probe is name's windows from its CLI, asked at most every limitProbeAge; a CLI that fails keeps
// no answer (the agent then has no windows, never old ones presented as new).
func (sv *Server) probe(ctx context.Context, name string, ask LimitProbe, now time.Time) (probedLimits, bool) {
	l := &sv.limits
	l.mu.Lock()
	p, ok := l.probed[name]
	l.mu.Unlock()
	if ok && now.Sub(p.at) < limitProbeAge {
		return p, p.ok
	}
	ws, err := ask(ctx)
	was := p.err
	p = probedLimits{at: now, windows: ws, ok: err == nil}
	if err != nil {
		// Said once per reason, not at every asking: an agent that is not installed stays silent after.
		if p.err = err.Error(); p.err != was && sv.log != nil {
			sv.log("usage limits: " + name + ": " + p.err)
		}
	}
	l.mu.Lock()
	if l.probed == nil {
		l.probed = map[string]probedLimits{}
	}
	l.probed[name] = p
	l.mu.Unlock()
	return p, p.ok
}

// usageLimits is GET /v1/usage/limits: each agent's plan windows from every source smithy has
// (claude's own reports kept from its sessions, an agent CLI's account limits, a pool account's
// recorded limit), most used first. A window past its reset is dropped.
func (sv *Server) usageLimits(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	by := map[string]*AgentLimits{}
	at := func(name string) *AgentLimits {
		if by[name] == nil {
			by[name] = &AgentLimits{Agent: name, Windows: []LimitWindow{}}
		}
		return by[name]
	}
	live := func(reset int64) bool { return reset == 0 || reset > now.Unix() }

	l := &sv.limits
	l.mu.Lock()
	claude, claudeT := l.claude, l.claudeT
	l.mu.Unlock()
	for _, pw := range []struct {
		w       *PlanWindow
		minutes int
	}{{claude.FiveHour, 300}, {claude.SevenDay, 7 * 24 * 60}} {
		if pw.w != nil && live(pw.w.ResetsAt) {
			a := at("claude")
			a.Source, a.At = "session", claudeT.Unix()
			a.Windows = append(a.Windows, LimitWindow{ID: windowID(pw.minutes), Minutes: pw.minutes, Utilization: pw.w.Utilization, ResetsAt: pw.w.ResetsAt, Status: pw.w.Status})
		}
	}

	probes := sv.LimitProbes
	if probes == nil {
		probes = defaultLimitProbes
	}
	for name, ask := range probes {
		p, ok := sv.probe(r.Context(), name, ask, now)
		if !ok {
			continue
		}
		for _, pw := range p.windows {
			if live(pw.ResetsAt) {
				a := at(name)
				a.Source, a.At = "cli", p.at.Unix()
				a.Windows = append(a.Windows, LimitWindow{ID: windowID(pw.Minutes), Minutes: pw.Minutes, Utilization: pw.Used, ResetsAt: pw.ResetsAt})
			}
		}
	}

	for _, run := range sv.usageScripts(r.Context(), now) {
		a := at(run.agent)
		a.Source, a.Script, a.At, a.Error, a.SpendToday = "script", run.name, run.at.Unix(), run.err, run.report.SpendToday
		a.Windows = []LimitWindow{}
		for _, w := range run.report.Windows {
			if live(w.ResetsAt) {
				a.Windows = append(a.Windows, LimitWindow{ID: w.ID, Minutes: w.Minutes, Utilization: w.Used, ResetsAt: w.ResetsAt, Label: w.Label})
			}
		}
	}

	if as, err := pool.Load(); err == nil {
		for _, acc := range as {
			if until, all := pool.Earliest(acc.Harness, now); all {
				at(acc.Harness).LimitedUntil = until.Unix()
			}
		}
	}

	es, _ := events.Read(now.AddDate(0, 0, -7), 0)
	for _, e := range es {
		if e.Kind == "usage" && e.Agent != "" && e.Agent != "default" { // older logs: no agent named
			at(strings.TrimPrefix(e.Agent, "acp:")).Turns++
		}
	}

	out := UsageLimits{Agents: make([]AgentLimits, 0, len(by))}
	for _, a := range by {
		out.Agents = append(out.Agents, *a)
	}
	slices.SortFunc(out.Agents, func(a, b AgentLimits) int {
		return cmp.Or(cmp.Compare(b.Turns, a.Turns), cmp.Compare(a.Agent, b.Agent))
	})
	writeJSON(w, 200, out)
}

func (sv *Server) applyLimits(data json.RawMessage, at time.Time) {
	var p PlanLimits
	if json.Unmarshal(data, &p) == nil {
		sv.keepLimits(p, at)
	}
}
