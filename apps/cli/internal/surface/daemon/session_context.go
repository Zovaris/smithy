package daemon

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/models"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

const KindSessionContext = "session_context"

type ContextReport = usage.ContextReport

// estimateTokens approximates UTF-8 text and schema size where a provider supplies no breakdown.
func estimateTokens(bytes int) int64 {
	return int64((bytes + 3) / 4)
}

func contextModel(s Session) string {
	model := s.Model
	if model == "" && strings.HasPrefix(s.Agent, "api:") {
		_, model, _ = strings.Cut(strings.TrimPrefix(s.Agent, "api:"), "/")
	}
	return model
}

// sessionContextWindow is the window Smithy works with for s on model: the model's own, capped by
// the context limit settings, and the level whose cap applied.
func sessionContextWindow(s Session, model string) (int64, string) {
	agent := strings.TrimPrefix(s.Agent, "acp:")
	if provider, ok := strings.CutPrefix(agent, "api:"); ok {
		provider, _, _ = strings.Cut(provider, "/")
		agent = "api:" + provider
	}
	catalog, _ := models.Cached(models.DefaultDeps(), agent)
	return config.CapWindow(catalog.Window(model), s.Agent, model)
}

// capContext sets report's window to the effective one of s on model.
func capContext(s Session, model string, report *ContextReport) {
	report.Window, report.LimitFrom = sessionContextWindow(s, model)
}

// reportFor reports whether r still describes s: a session left on the agent's usual model takes
// whichever one the agent said it ran.
func reportFor(r *ContextReport, s Session) bool {
	m := contextModel(s)
	return r != nil && (m == "" || r.Model == m)
}

func sessionContext(s Session, h []Exchange) ContextReport {
	model := contextModel(s)
	report := ContextReport{
		Model: model, Estimated: true, Breakdown: true,
		System: estimateTokens(len(withInstructions(SystemPrompt(s.Agent, false), s.Instructions))), History: estimateTokens(exchangeBytes(h)),
	}
	report.Used = report.System + report.History
	capContext(s, model, &report)
	return report
}

func (sv *Server) writeContextLocked(l *live, report ContextReport) {
	if report.Window > 0 {
		report.Window, report.LimitFrom = config.CapWindow(report.Window, l.s.Agent, report.Model)
	} else {
		capContext(l.s, report.Model, &report)
	}
	if _, err := sv.appendLocked(KindSessionContext, l.s.ID, report); err == nil {
		l.context = &report
	}
}

func (sv *Server) getSessionContext(w http.ResponseWriter, r *http.Request) {
	sv.mu.Lock()
	l := sv.sessions[r.PathValue("id")]
	if l == nil {
		sv.mu.Unlock()
		sessionErr(w, errNoSession)
		return
	}
	snapshot := l.context
	s, h := l.s, sv.effectiveHistoryLocked(l)
	sv.mu.Unlock()
	if reportFor(snapshot, s) {
		report := *snapshot
		capContext(s, report.Model, &report)
		writeJSON(w, http.StatusOK, report)
		return
	}
	writeJSON(w, http.StatusOK, sessionContext(s, h))
}

func (r *apiRunner) describeContext(report *ContextReport) {
	report.System = estimateTokens(len(r.system()))
	history, _ := json.Marshal(r.msgs)
	report.History = estimateTokens(len(history))
	report.ToolsKnown, report.SkillsKnown = true, true
	if r.chat.Tools == nil {
		report.Used = report.System + report.History
		return
	}
	for _, spec := range r.chat.Tools.Specs() {
		schema, _ := json.Marshal(spec)
		tokens := estimateTokens(len(schema))
		report.Tools += tokens
		report.ToolDetails = append(report.ToolDetails, usage.ContextItem{Name: spec.Name, Tokens: tokens})
	}
	report.Used = report.System + report.Tools + report.History
}
