package events

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// SecretPrefix starts the decision id of a proxy ask: secret:<id>.
const SecretPrefix = "secret:"

// SecretWait is how long a proxy ask waits for its answer when the asker sets no other time.
const SecretWait = 5 * time.Minute

// MaxAsk is the most runes a secret_ask's Detail keeps.
const MaxAsk = 600

// ErrNoAsk means the proxy's log holds no ask with that id.
var ErrNoAsk = errors.New("no such ask is waiting")

// SecretDeadline is when the ask e is denied without an answer.
func SecretDeadline(e Event) time.Time {
	if e.Until.IsZero() {
		return e.T.Add(SecretWait)
	}
	return e.Until
}

// Approved reports whether e is an approval.
func Approved(e Event) bool { return e.Kind == "secret_approved" }

// secretLog reads the ask id and its first answer from the proxy's own log, in the order they were
// written. events.jsonl never counts: a worker may be able to write it.
func secretLog(id string) (ask, ans *Event, err error) {
	for _, f := range []string{ProxyFile() + ".1", ProxyFile()} {
		fh, err := os.Open(f)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			var e Event
			if !strings.Contains(sc.Text(), id) || json.Unmarshal(sc.Bytes(), &e) != nil || e.ID != id {
				continue
			}
			switch e.Kind {
			case "secret_ask":
				if ask == nil {
					ask = &e
				}
			case "secret_approved", "secret_denied":
				if ask != nil && ans == nil {
					ans = &e
				}
			}
		}
		err = sc.Err()
		fh.Close()
		if err != nil {
			return nil, nil, err
		}
	}
	return ask, ans, nil
}

// SecretAnswer is the answer the ask id has, nil while it waits.
func SecretAnswer(id string) (*Event, error) {
	_, ans, err := secretLog(id)
	return ans, err
}

// AnswerSecret is the one way to answer a proxy ask, whoever answers (smithy proxy approve|deny, the
// TUI, a chat app, the proxy's own timeout). A lock across processes makes the first answer the only
// one: won is false when the ask already had one, and e is then that answer. An approval after the
// ask's deadline is recorded as a denial.
func AnswerSecret(id string, approve bool, by string) (e Event, won bool, err error) {
	if id == "" {
		return Event{}, false, ErrNoAsk
	}
	if ask, _, err := secretLog(id); err != nil {
		return Event{}, false, err
	} else if ask == nil { // no lock file for an id nobody asked
		return Event{}, false, ErrNoAsk
	}
	err = config.WithLock(ProxyFile(), func() error {
		ask, ans, err := secretLog(id)
		switch {
		case err != nil:
			return err
		case ask == nil:
			return ErrNoAsk
		case ans != nil:
			e = *ans
			return nil
		}
		e = Event{T: time.Now(), Kind: "secret_denied", ID: id, Source: by, Detail: "answered by " + by}
		won = true
		switch {
		case !time.Now().Before(SecretDeadline(*ask)):
			e.Source, e.Detail, won = "timeout", "timed out", !approve
		case approve:
			e.Kind = "secret_approved"
		}
		return AppendProxy(e)
	})
	if err != nil {
		return Event{}, false, err
	}
	return e, won, nil
}
