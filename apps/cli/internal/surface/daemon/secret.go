package daemon

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// secretByAPI is what the API answers to an approval of the proxy ask id. The API can't tell the user
// from an agent that read the daemon's token or a paired device's, so there a secret: decision can
// only be denied.
func secretByAPI(id string) string {
	return "Approve it in the TUI on the machine that asks, in a chat app connected there, or with smithy proxy approve " +
		text.Clean(strings.TrimPrefix(id, events.SecretPrefix)) + " in a terminal of your own; here it can only be denied."
}

// askSecret records the decision for a proxy ask, or denies it when it can't be recorded. An ask past
// its deadline (read late, after a restart) is not asked.
func (sv *Server) askSecret(e events.Event) {
	if e.T.IsZero() {
		e.T = time.Now()
	}
	until := events.SecretDeadline(e)
	if !time.Now().Before(until) {
		return
	}
	d := Decision{ID: events.DecisionID(e, ""), Options: []string{"approve", "deny"}, Until: until}
	from := line1(e.From, 160)
	if from == "" {
		from = "a program on this machine"
	}
	sv.mu.Lock()
	if sv.sessions[e.Session] != nil {
		d.Session = e.Session
	}
	sv.mu.Unlock()
	d.Question = fmt.Sprintf("Allow %s?\nAsked by %s. Denied at %s if nobody answers.", line1(e.Detail, events.MaxAsk), from, until.Local().Format("15:04:05"))
	if err := sv.askDecision(d); err != nil {
		_ = events.AppendProxy(events.Event{Kind: "secret_denied", ID: e.ID, Detail: "daemon could not record the ask: " + text.Clean(err.Error())})
	}
}

// answerSecret answers a proxy ask. The proxy's log decides which answer is the first (another process
// may have answered it), and the decision then records that one.
func (sv *Server) answerSecret(id, answer, by string) (Outcome, error) {
	sv.mu.Lock()
	d := sv.decisions[id]
	var had *Outcome
	if d != nil {
		had = d.Outcome
	}
	sv.mu.Unlock()
	switch {
	case d == nil:
		return Outcome{}, errNotFound
	case had != nil:
		o := *had
		o.Won = false
		return o, nil
	case answer != "approve" && answer != "deny":
		return Outcome{}, fmt.Errorf("%w: answer must be one of approve, deny", errBadRequest)
	}
	e, won, err := events.AnswerSecret(strings.TrimPrefix(id, events.SecretPrefix), answer == "approve", by)
	switch {
	case errors.Is(err, events.ErrNoAsk): // the proxy's log is gone, and the asker with it
		e, won = events.Event{Source: "timeout"}, false
	case err != nil:
		return Outcome{}, err
	}
	said := "deny"
	if events.Approved(e) {
		said = "approve"
	}
	sv.closeAnswered(id, said, line1(e.Source, 80))
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if d.Outcome == nil { // the store refused it; the tail closes it from the log
		return Outcome{}, errors.New("the answer was given but not recorded")
	}
	o := *d.Outcome
	o.Won = won
	return o, nil
}

// expireSecrets denies every secret: decision past its deadline, so one whose asker died (or that an
// older daemon left open) does not wait forever. The second of grace leaves the asker to say it first.
func (sv *Server) expireSecrets(now time.Time) {
	for _, d := range sv.Pending() {
		if !strings.HasPrefix(d.ID, events.SecretPrefix) {
			continue
		}
		until := d.Until
		if until.IsZero() {
			until = d.Asked.Add(events.SecretWait)
		}
		if now.After(until.Add(time.Second)) {
			_, _ = sv.answerSecret(d.ID, "deny", "timeout")
		}
	}
}

// ExpireSecrets runs expireSecrets every interval until ctx ends.
func (sv *Server) ExpireSecrets(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		sv.expireSecrets(time.Now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
