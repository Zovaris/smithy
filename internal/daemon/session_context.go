//go:build harness

package daemon

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/Zovaris/smithy/internal/usage"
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

func sessionContext(s Session, h []Exchange) ContextReport {
	model := contextModel(s)
	report := ContextReport{
		Model: model, Window: usage.ContextWindow(model), Estimated: true, Breakdown: true,
		System: estimateTokens(len(SystemPrompt(s.Agent, false))), History: estimateTokens(exchangeBytes(h)),
	}
	report.Used = report.System + report.History
	return report
}

func (sv *Server) writeContextLocked(l *live, report ContextReport) {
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
	if snapshot != nil && snapshot.Model == contextModel(s) {
		writeJSON(w, http.StatusOK, snapshot)
		return
	}
	writeJSON(w, http.StatusOK, sessionContext(s, h))
}

func (r *apiRunner) describeContext(report *ContextReport) {
	report.System = estimateTokens(len(SystemPrompt("api:", hasRunCode(r.chat.Tools))))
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
