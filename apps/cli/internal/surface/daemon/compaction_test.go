package daemon

import (
	"context"
	"fmt"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/limits"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

type compactTestRunner struct {
	answer string
	inputs [][]Exchange
	reset  []Exchange
}

func (r *compactTestRunner) Turn(context.Context, string, []Exchange, Emit) (string, error) {
	return "", nil
}
func (r *compactTestRunner) Close() {}
func (r *compactTestRunner) Compact(_ context.Context, h []Exchange, _ Emit) (string, error) {
	r.inputs = append(r.inputs, slicesCloneExchanges(h))
	if r.answer != "" {
		return r.answer, nil
	}
	return "brief", nil
}
func (r *compactTestRunner) ResetContext(h []Exchange) { r.reset = slicesCloneExchanges(h) }

func TestCLIPromptKeepsSummaryWithinTranscriptCap(t *testing.T) {
	t.Parallel()
	latest := strings.Repeat("字", MaxTranscript) + "newest exchange"
	got := CLIPrompt([]Exchange{
		{Role: "summary", Text: "keep decision TK-119"},
		{Role: "user", Text: "old " + strings.Repeat("x", MaxTranscript)},
		{Role: "agent", Text: latest},
	}, "continue")
	if !strings.Contains(got, "keep decision TK-119") || !strings.Contains(got, "newest exchange") || strings.Contains(got, "old ") || !utf8.ValidString(got) || len(got) > MaxTranscript+500 {
		t.Fatalf("prompt dropped summary or newest exchange, or kept stale exchange")
	}
}

func TestCompactInChunksBoundsInputsAndPreservesOrder(t *testing.T) {
	t.Parallel()
	r := &compactTestRunner{}
	h := make([]Exchange, 6)
	for i := range h {
		h[i] = Exchange{Role: "user", Text: fmt.Sprintf("exchange-%d %s", i, strings.Repeat("x", 15<<10))}
	}
	got, err := compactInChunks(context.Background(), r, h, quietEmit{})
	if err != nil {
		t.Fatal(err)
	}
	if got != "brief" || len(r.inputs) < 2 {
		t.Fatalf("summary/chunks: %q / %d", got, len(r.inputs))
	}
	for _, in := range r.inputs {
		if exchangeBytes(in) > compactChunkBudget {
			t.Errorf("chunk too large: %d", exchangeBytes(in))
		}
	}
	var joined string
	for _, in := range r.inputs {
		for _, x := range in {
			joined += x.Text
		}
	}
	for i := range h {
		if !strings.Contains(joined, fmt.Sprintf("exchange-%d", i)) {
			t.Errorf("chunk input omitted exchange %d", i)
		}
	}
}

func TestCompactInChunksRejectsNonshrinkingSummary(t *testing.T) {
	t.Parallel()
	r := &compactTestRunner{answer: strings.Repeat("x", 1024)}
	_, err := compactInChunks(context.Background(), r, []Exchange{{Role: "user", Text: "one"}, {Role: "agent", Text: "two"}}, quietEmit{})
	if err == nil || !strings.Contains(err.Error(), "not smaller") {
		t.Fatalf("nonshrinking summary error: %v", err)
	}
}

func TestDoCompactKeepsTranscriptAndPersistsSummary(t *testing.T) {
	sv, st := compactionTestServer(t)
	r := &compactTestRunner{}
	h := pairedHistory(12, "useful exchange")
	l := &live{s: Session{ID: "s-compact"}, runner: r, history: h}
	sv.sessions[l.s.ID] = l
	sv.doCompact(context.Background(), l, r)
	if l.compaction.State != "done" || l.compaction.Summary != "brief" || l.compaction.Through != 4 {
		t.Fatalf("compaction record: %+v", l.compaction)
	}
	if len(l.history) != len(h) {
		t.Fatalf("transcript changed: %d → %d", len(h), len(l.history))
	}
	if len(r.reset) != 9 || r.reset[0].Role != "summary" || r.reset[0].Text != "brief" {
		t.Fatalf("runner context: %+v", r.reset)
	}
	if _, err := st.Since(0); err != nil {
		t.Fatal(err)
	}
}

func TestDoCompactFailureRetainsPreviousSummary(t *testing.T) {
	sv, _ := compactionTestServer(t)
	r := &compactTestRunner{answer: strings.Repeat("x", 1024)}
	h := pairedHistory(12, "x")
	l := &live{s: Session{ID: "s-fail"}, runner: r, history: h, compaction: compactionRecord{State: "done", Summary: "prior summary", Through: 2}}
	sv.sessions[l.s.ID] = l
	sv.doCompact(context.Background(), l, r)
	if l.compaction.State != "failed" || l.compaction.Summary != "prior summary" || l.compaction.Through != 2 {
		t.Fatalf("failed compaction lost old context: %+v", l.compaction)
	}
	if len(l.history) != len(h) {
		t.Fatalf("failed compaction changed transcript: %d", len(l.history))
	}
}

// With session.auto_compact on, compaction starts at session.auto_compact_percent of the
// effective window (the model's, or the context limit); off, only the 95% safety net applies.
func TestAutoCompactionUsesPercentOrSafetyNet(t *testing.T) {
	limits.Fake(t, limits.TestCatalog)
	sv, _ := compactionTestServer(t)
	cfg := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	check := func(config string, window, used int64, want bool) {
		t.Helper()
		if err := os.WriteFile(cfg, []byte(config), 0o600); err != nil {
			t.Fatal(err)
		}
		l := &live{s: Session{ID: "s-auto", Agent: "codex", Model: "gpt-6-luna"}, runner: &compactTestRunner{}, history: pairedHistory(12, "useful exchange")}
		sv.sessions[l.s.ID] = l
		l.context = &ContextReport{Model: "gpt-6-luna", Window: 272000, Used: used}
		sv.maybeAutoCompact(l)
		if l.compactRequested != want {
			t.Errorf("%s window %d used %d: queued %v, want %v", config, window, used, l.compactRequested, want)
		}
	}
	for _, p := range []int64{50, 60, 70, 80, 90} {
		on := fmt.Sprintf(`{"session":{"auto_compact":true,"auto_compact_percent":%d}}`, p)
		capped := fmt.Sprintf(`{"session":{"auto_compact":true,"auto_compact_percent":%d},"context":{"limit":"200k"}}`, p)
		check(on, 272000, 272000*p/100, true)
		check(on, 272000, 272000*p/100-1, false)
		check(capped, 200000, 200000*p/100, true)
		check(capped, 200000, 200000*p/100-1, false)
	}
	for _, off := range []string{`{}`, `{"session":{"auto_compact_percent":50}}`} {
		check(off, 272000, 272000*95/100-1, false)
		check(off, 272000, 272000*95/100, true)
	}
	check(`{"context":{"limit":"200k"}}`, 200000, 189999, false)
	check(`{"context":{"limit":"200k"}}`, 200000, 190000, true)
}

func TestInterruptedCompactionReplayIsRetryableAndNotActive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	sv, err := New(st, "token", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = sv.Append(KindSessionStarted, "s-replay", Session{ID: "s-replay", Status: StatusDone}); err != nil {
		t.Fatal(err)
	}
	if _, err = sv.Append(KindSessionCompaction, "s-replay", compactionRecord{State: "running", Summary: "saved", Through: 4}); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st, err = store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	reloaded, err := New(st, "token", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := reloaded.sessions["s-replay"]
	if l == nil || l.compaction.State != "failed" || l.compaction.Summary != "saved" || l.compactRequested {
		t.Fatalf("replayed compaction: %+v", l)
	}
	reloaded.mu.Lock()
	active := reloaded.liveCountLocked()
	reloaded.mu.Unlock()
	if active != 0 {
		t.Fatalf("interrupted compaction counted as active: %d", active)
	}
}

func compactionTestServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "events.db"))
	if err != nil {
		t.Fatal(err)
	}
	sv, err := New(st, "token", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return sv, st
}

func pairedHistory(n int, body string) []Exchange {
	h := make([]Exchange, 0, n)
	for i := 0; i < n; i += 2 {
		h = append(h, Exchange{Role: "user", Text: fmt.Sprintf("user %d: %s", i, body)}, Exchange{Role: "agent", Text: fmt.Sprintf("agent %d: %s", i, body)})
	}
	return h
}

func slicesCloneExchanges(h []Exchange) []Exchange { return append([]Exchange(nil), h...) }

// A context limit caps the window the report shows and the 95% safety net applies to the cap
// with session.auto_compact off; a cap above the model's window changes nothing.
func TestContextLimitCapsDisplayAndCompaction(t *testing.T) {
	limits.Fake(t, limits.TestCatalog)
	sv, _ := compactionTestServer(t)
	cfg := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	for _, tc := range []struct {
		config string
		window int64
		from   string
		queued bool
	}{
		{`{}`, 272000, "", false},
		{`{"context":{"limit":"200k"}}`, 200000, "global", true},
		{`{"context":{"limit":"200k","limit_models":"gpt-6-luna=900k"}}`, 272000, "", false},
		{`{"context":{"limit":"900k","limit_providers":"codex=250k"}}`, 250000, "provider", false},
		{`{"context":{"limit_providers":"codex=250k","limit_models":"gpt-6-luna=210k"}}`, 210000, "model", true},
	} {
		if err := os.WriteFile(cfg, []byte(tc.config), 0o600); err != nil {
			t.Fatal(err)
		}
		r := &compactTestRunner{}
		l := &live{s: Session{ID: "s-cap", Agent: "codex", Model: "gpt-6-luna"}, runner: r, history: pairedHistory(12, "useful exchange")}
		sv.sessions[l.s.ID] = l
		l.context = &ContextReport{Model: "gpt-6-luna", Window: 272000, Used: 200000}
		report := sessionContext(l.s, l.history)
		if report.Window != tc.window || report.LimitFrom != tc.from {
			t.Errorf("%s: report window %d from %q, want %d from %q", tc.config, report.Window, report.LimitFrom, tc.window, tc.from)
		}
		sv.maybeAutoCompact(l)
		if l.compactRequested != tc.queued {
			t.Errorf("%s: queued %v, want %v", tc.config, l.compactRequested, tc.queued)
		}
	}
}
