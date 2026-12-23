package events

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func askFor(t *testing.T, id string, until time.Time) {
	t.Helper()
	if err := AppendProxy(Event{Kind: "secret_ask", ID: id, Detail: "POST api.test/x", Until: until}); err != nil {
		t.Fatal(err)
	}
}

func TestAnswerSecretFirstAnswerWins(t *testing.T) {
	t.Setenv("SMITHY_HOME", filepath.Join(t.TempDir(), "h"))
	askFor(t, "a1", time.Now().Add(time.Minute))
	var wg sync.WaitGroup
	var mu sync.Mutex
	wins, said := 0, map[string]bool{}
	for i := range 8 {
		wg.Go(func() {
			e, won, err := AnswerSecret("a1", i%2 == 0, "me")
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				t.Error(err)
			}
			if won {
				wins++
			}
			said[e.Kind] = true
		})
	}
	wg.Wait()
	if wins != 1 || len(said) != 1 {
		t.Fatalf("%d wins, answers %v: every caller must hear the one answer", wins, said)
	}
}

func TestAnswerSecretUnknownForgedAndLate(t *testing.T) {
	t.Setenv("SMITHY_HOME", filepath.Join(t.TempDir(), "h"))
	if _, _, err := AnswerSecret("nope", true, "me"); !errors.Is(err, ErrNoAsk) {
		t.Fatalf("an id nobody asked: %v", err)
	}
	if _, err := os.Stat(ProxyFile()); !os.IsNotExist(err) {
		t.Fatal("an unknown id wrote to the proxy log")
	}
	// An approval written before the ask, or in the log workers can write, is no answer.
	AppendProxy(Event{Kind: "secret_approved", ID: "f1"})
	askFor(t, "f1", time.Now().Add(time.Minute))
	Append(Event{Kind: "secret_approved", ID: "f1"})
	if e, err := SecretAnswer("f1"); e != nil || err != nil {
		t.Fatalf("a forged approval counts: %+v %v", e, err)
	}
	askFor(t, "l1", time.Now().Add(-time.Second))
	e, won, err := AnswerSecret("l1", true, "me")
	if err != nil || won || Approved(e) || e.Source != "timeout" {
		t.Fatalf("a late approval: %+v %v %v", e, won, err)
	}
	if e, _ := SecretAnswer("l1"); e == nil || Approved(*e) {
		t.Fatalf("the late ask is not closed as denied: %+v", e)
	}
	// An older proxy sets no deadline: five minutes from the ask.
	AppendProxy(Event{T: time.Now().Add(-SecretWait - time.Second), Kind: "secret_ask", ID: "o1"})
	if _, won, _ := AnswerSecret("o1", true, "me"); won {
		t.Fatal("an ask with no deadline waits forever")
	}
}

func TestProxyLogIsWrittenWithTheLogOff(t *testing.T) {
	t.Setenv("SMITHY_HOME", filepath.Join(t.TempDir(), "h"))
	Off = true
	defer func() { Off = false }()
	askFor(t, "s1", time.Now().Add(time.Minute))
	if _, won, err := AnswerSecret("s1", false, "me"); !won || err != nil {
		t.Fatalf("a chat session's ask is lost: %v %v", won, err)
	}
}
