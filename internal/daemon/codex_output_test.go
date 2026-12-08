package daemon

import (
	"testing"
	"time"
)

func TestCodexTurnUsageSeparatesCachedInput(t *testing.T) {
	t.Parallel()
	u, message := codexTurnUpdate([]byte(`{"type":"turn.completed","usage":{"input_tokens":6500,"cached_input_tokens":2000,"output_tokens":34}}`))
	if message != "" || u == nil || u.Input != 4500 || u.CacheRead != 2000 || u.Output != 34 {
		t.Fatalf("unexpected usage: %+v, %q", u, message)
	}
}

func TestCodexCacheZeroDistinguishesMissing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		cached string
		known  bool
	}{{`,"cached_input_tokens":0`, true}, {"", false}} {
		u, _ := codexTurnUpdate([]byte(`{"type":"turn.completed","usage":{"input_tokens":6500` + tc.cached + `}}`))
		if u == nil {
			t.Fatal("missing usage")
		}
		if rate, known := u.CacheHitRate(); rate != 0 || known != tc.known || u.CacheExpiresAt != nil {
			t.Fatalf("usage %+v, rate %v, known %v", u, rate, known)
		}
	}
}

func TestCodexTurnIsTimedFromStartToCompletion(t *testing.T) {
	t.Parallel()
	if !codexStarted([]byte(`{"type":"turn.started"}`+"\n")) || codexStarted([]byte(`{"type":"turn.completed","usage":{}}`)) {
		t.Fatal("turn.started not told apart")
	}
	at := time.Unix(100, 0)
	if got := codexGen(at, at.Add(2500*time.Millisecond)); got != 2500 {
		t.Fatalf("gen %d", got)
	}
	if codexGen(time.Time{}, at) != 0 || codexGen(at, at.Add(-time.Second)) != 0 {
		t.Fatal("an unseen start or a clock step back must time nothing")
	}
}
