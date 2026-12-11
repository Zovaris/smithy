package daemon

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// Asker is smithy mcp's ask tool backend: the running daemon records the question and holds the answer.
// Session, when set, is the daemon session the questions come from.
type Asker struct {
	C       *Client
	Session string
}

// LocalAsker connects to the running local daemon, or fails when none runs.
func LocalAsker() (*Asker, error) {
	i := Running()
	if i == nil {
		return nil, errors.New("no smithy daemon is running")
	}
	tok, err := LoadToken(TokenFile(), false)
	if err != nil {
		return nil, err
	}
	return &Asker{C: &Client{Base: i.URL(), Token: tok}, Session: os.Getenv("SMITHY_SESSION")}, nil
}

// Ask records the decision on the daemon.
func (a *Asker) Ask(ctx context.Context, id, question string, options []string) error {
	return a.C.Ask(ctx, id, question, options)
}

// AskMulti records a decision whose options may be picked together.
func (a *Asker) AskMulti(ctx context.Context, id, question string, options []string, multi bool) error {
	return a.C.AskIn(ctx, a.Session, id, question, options, multi)
}

// AskSpec records a question with optional previews and topic, from a.Session.
func (a *Asker) AskSpec(ctx context.Context, q api.AskSpec) error {
	q.Session = a.Session
	return a.C.AskSpec(ctx, q)
}

// OutcomeWait is how long one Outcome call waits on the daemon for the answer.
const OutcomeWait = 25 * time.Second

// Outcome reads the daemon's recorded answer, waiting up to OutcomeWait for it to arrive.
func (a *Asker) Outcome(ctx context.Context, id string) (string, bool, error) {
	d, err := a.C.WaitDecision(ctx, id, OutcomeWait)
	if err != nil || d.Outcome == nil {
		return "", false, err
	}
	return d.Outcome.Answer, true, nil
}
