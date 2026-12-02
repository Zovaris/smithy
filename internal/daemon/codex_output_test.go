//go:build harness

package daemon

import (
	"strings"
	"testing"
)

func TestCodexLegacyReply(t *testing.T) {
	t.Parallel()
	log := "warning: configuration\nOpenAI Codex v0.172.0\n--------\nworkdir: /tmp\nsession id: test\n--------\nuser\nContext from smithy\n\ncodex\nhello\n\ntokens used\n1,234\nhello\n"
	if got := codexLegacyReply(log); got != "hello" {
		t.Fatalf("legacy reply: %q", got)
	}
	normal := "OpenAI Codex v0.172.0 is installed.\n\ntokens used\n123"
	if got := codexLegacyReply(normal); got != normal {
		t.Fatalf("normal answer changed: %q", got)
	}
	if got := codexLegacyReply(strings.Split(log, "\ntokens used")[0]); got != "" {
		t.Fatalf("incomplete log leaked: %q", got)
	}
}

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
