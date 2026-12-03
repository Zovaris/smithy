//go:build harness

package daemon

import "testing"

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
