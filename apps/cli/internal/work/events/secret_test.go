package events

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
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

// An answer is taken only when it can be read against its ask and written down: anything else is an
// error, never a yes.
func TestAnswerSecretFailsClosedOnABadLog(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("file modes don't stop this user")
	}
	for name, damage := range map[string]func(t *testing.T){
		"the log can't be read":         func(t *testing.T) { chmod(t, ProxyFile(), 0) },
		"the older log can't be read":   func(t *testing.T) { os.WriteFile(ProxyFile()+".1", nil, 0) },
		"the log is a folder":           func(t *testing.T) { os.Remove(ProxyFile()); os.Mkdir(ProxyFile(), 0o700) },
		"the answer can't be written":   func(t *testing.T) { chmod(t, ProxyFile(), 0o400) },
		"the lock file can't be placed": func(t *testing.T) { chmod(t, filepath.Dir(ProxyFile()), 0o500) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("SMITHY_HOME", filepath.Join(t.TempDir(), "h"))
			askFor(t, "a1", time.Now().Add(time.Minute))
			damage(t)
			e, won, err := AnswerSecret("a1", true, "me")
			if err == nil || errors.Is(err, ErrNoAsk) || won || Approved(e) {
				t.Fatalf("%+v won %v, err %v", e, won, err)
			}
			if e, _ := SecretAnswer("a1"); e != nil {
				t.Fatalf("an answer that failed is on record: %+v", e)
			}
		})
	}
}

func chmod(t *testing.T, f string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(f, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(f, 0o700) })
}

func TestAnswerSecretAcrossARotation(t *testing.T) {
	t.Setenv("SMITHY_HOME", filepath.Join(t.TempDir(), "h"))
	askFor(t, "r1", time.Now().Add(time.Minute))
	if err := os.Rename(ProxyFile(), ProxyFile()+".1"); err != nil {
		t.Fatal(err)
	}
	if e, won, err := AnswerSecret("r1", true, "me"); err != nil || !won || !Approved(e) {
		t.Fatalf("an ask in the older log: %+v %v %v", e, won, err)
	}
	if e, won, err := AnswerSecret("r1", false, "you"); err != nil || won || !Approved(e) || e.Source != "me" {
		t.Fatalf("a second answer after the rotation: %+v %v %v", e, won, err)
	}
}

func TestOnlyAnAsksOwnLinesAnswerIt(t *testing.T) {
	t.Setenv("SMITHY_HOME", filepath.Join(t.TempDir(), "h"))
	if _, _, err := AnswerSecret("", true, "me"); !errors.Is(err, ErrNoAsk) {
		t.Fatalf("an empty id: %v", err)
	}
	askFor(t, "a1", time.Now().Add(time.Minute))
	AppendProxy(Event{Kind: "secret_approved", ID: "b2", Detail: "for a1"}) // another ask's, naming this one
	AppendProxy(Event{Kind: "proxy_denied", ID: "a1"})
	f, err := os.OpenFile(ProxyFile(), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(`{"kind":"secret_approved","id":"a1"` + "\n") // a line cut short by a crash
	f.Close()
	if e, err := SecretAnswer("a1"); e != nil || err != nil {
		t.Fatalf("%+v %v", e, err)
	}
	// Asking the same id again neither reopens it nor moves its deadline.
	askFor(t, "l1", time.Now().Add(-time.Second))
	askFor(t, "l1", time.Now().Add(time.Hour))
	if e, won, err := AnswerSecret("l1", true, "me"); err != nil || won || Approved(e) {
		t.Fatalf("a repeated ask got more time: %+v %v %v", e, won, err)
	}
}

func TestDecisionID(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		e         Event
		key, want string
	}{
		{Event{Kind: "secret_ask", ID: "a1"}, "", "secret:a1"},
		{Event{Kind: "secret_denied", ID: "a1"}, "", "secret:a1"},
		{Event{Kind: "secret_ask"}, "", ""},
		{Event{Kind: "proxy_denied", ID: "a1"}, "", ""},
		{Event{Kind: "stage", Batch: "b", Item: "i", Detail: "ready"}, "", "merge:b/i"},
		{Event{Kind: "stage", Item: "i", Detail: "ready"}, "", ""},
		{Event{Kind: "stage", Batch: "b", Item: "i", Detail: "needs_decision"}, "db", "decide:b/i/db"},
		{Event{Kind: "stage", Batch: "b", Item: "i", Detail: "needs_decision"}, "", ""},
	} {
		if got := DecisionID(c.e, c.key); got != c.want {
			t.Errorf("%+v with key %q = %q, want %q", c.e, c.key, got, c.want)
		}
	}
}
