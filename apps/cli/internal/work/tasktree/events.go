package tasktree

import (
	"encoding/json"
	"os"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

const (
	kindStarted = "session_started"
	kindStatus  = "session_status"
)

const (
	StatusDone      = "done"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

// RunPrefix starts the id of a run made outside a chat and outside a task: it keeps no conversation.
const RunPrefix = "h-"

// Start describes a headless agent run for its session_started event.
type Start struct {
	ID     string `json:"id"`
	Agent  string `json:"agent"`
	Model  string `json:"model,omitempty"`
	Role   string `json:"role,omitempty"`
	Parent string `json:"parent,omitempty"`
	Dir    string `json:"dir"`
	Title  string `json:"title"`
	Status string `json:"status"`
	PID    int    `json:"pid,omitempty"`
	Start  string `json:"start,omitempty"`
}

// Announce appends session_started{parent, role, model, pid} for s (pid: this process unless set,
// so a restarted daemon keeps the session while it runs) and returns the call that appends its
// end status (StatusDone, StatusFailed or StatusCancelled). Write errors are ignored: the run goes
// on without them.
func Announce(st *store.Store, s Start) func(status string) {
	s.Status = "working"
	if s.PID == 0 {
		s.PID = os.Getpid()
	}
	data, _ := json.Marshal(s)
	_, _ = st.Append(store.Event{Kind: kindStarted, Session: s.ID, Data: data})
	return func(status string) {
		d, _ := json.Marshal(map[string]string{"status": status})
		_, _ = st.Append(store.Event{Kind: kindStatus, Session: s.ID, Data: d})
	}
}
