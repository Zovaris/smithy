package tasktree

import (
	"encoding/json"
	"os"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

// Kinds the daemon's sessions use (daemon.KindSessionStarted, KindSessionStatus): a headless run
// or a spawned child writes the same events, so it shows in the session lists and the tree.
const (
	kindStarted = "session_started"
	kindStatus  = "session_status"
)

// The end statuses a run announces; the web treats every status but working and needs_you as not live.
const (
	StatusDone      = "done"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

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
