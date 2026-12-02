//go:build harness

package stats

import (
	"context"
	"time"

	"github.com/Zovaris/smithy/internal/api"
	"github.com/Zovaris/smithy/internal/daemon"
)

// daemonWaiting reads the questions waiting on you from the running daemon, the source smithy chat
// shows; none when no daemon runs.
func daemonWaiting() ([]Waiting, error) {
	i := daemon.Running()
	if i == nil {
		return nil, nil
	}
	tok, _ := daemon.LoadToken(daemon.TokenFile(), false)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	st, err := (&api.Client{Base: i.URL(), Token: tok}).State(ctx)
	out := make([]Waiting, len(st.Pending))
	for k, d := range st.Pending {
		out[k] = Waiting{ID: d.ID, Question: d.Question, Session: d.Session, Options: d.Options, Asked: d.Asked}
	}
	return out, err
}
