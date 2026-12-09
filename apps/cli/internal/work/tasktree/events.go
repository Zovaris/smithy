package tasktree

import (
	"encoding/json"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

// Kinds the daemon's sessions use (daemon.KindSessionStarted, KindSessionStatus): a headless run
// or a spawned child writes the same events, so it shows in the session lists and the tree.
const (
	kindStarted = "session_started"
	kindStatus  = "session_status"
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
}

// Announce appends session_started{parent, role, model} for s and returns the call that appends
// its end status (done or error). Write errors are ignored: the run goes on without them.
func Announce(st *store.Store, s Start) func(status string) {
	s.Status = "working"
	data, _ := json.Marshal(s)
	_, _ = st.Append(store.Event{Kind: kindStarted, Session: s.ID, Data: data})
	return func(status string) {
		d, _ := json.Marshal(map[string]string{"status": status})
		_, _ = st.Append(store.Event{Kind: kindStatus, Session: s.ID, Data: d})
	}
}
