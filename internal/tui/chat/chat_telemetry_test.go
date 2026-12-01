//go:build harness

package chat

import (
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/internal/daemon"
	"github.com/Zovaris/smithy/internal/limits"
	"github.com/Zovaris/smithy/internal/usage"
	"github.com/charmbracelet/x/ansi"
)

func TestComposerTelemetrySitsRightOfTheChips(t *testing.T) {
	limits.Fake(t, limits.TestCatalog)
	m := layoutView(140)
	m.ctx = map[string]int64{"s1": 56400}
	busEv(t, &m, daemon.KindSessionCache, "s1", usage.Usage{Input: 870, CacheRead: 130, CacheReadKnown: true})
	comp := m.composer(140)
	chips := ansi.Strip(comp[len(comp)-1])
	if !strings.Contains(chips, " claude ") || !strings.HasSuffix(strings.TrimRight(chips, " |"), "28% ctx "+m.th.G.Dot+" cache 13%") {
		t.Fatalf("telemetry is not right of the chips: %q", chips)
	}
	all := ansi.Strip(strings.Join(comp, "\n"))
	for _, bad := range []string{"unavailable", "unknown", "context 56"} {
		if strings.Contains(all, bad) {
			t.Fatalf("composer shows %q:\n%s", bad, all)
		}
	}
}

func TestCacheIndicatorOmitsUnknownParts(t *testing.T) {
	m := layoutView(140)
	now := time.Unix(1000, 0)
	m.clock = func() time.Time { return now }
	if got := m.cacheIndicator(); got != "" {
		t.Fatalf("no telemetry shows nothing: %q", got)
	}
	busEv(t, &m, daemon.KindSessionCache, "s1", usage.Usage{Input: 100, CacheReadKnown: true})
	if got := m.cacheIndicator(); got != "cache 0%" {
		t.Fatalf("measured miss: %q", got)
	}
	expires := now.Add(5 * time.Minute)
	busEv(t, &m, daemon.KindSessionCache, "s1", usage.Usage{Input: 50, CacheRead: 40, CacheWrite: 10, CacheExpiresAt: &expires})
	if got := m.cacheIndicator(); got != "cache 40% · ~5m" {
		t.Fatalf("cache with TTL: %q", got)
	}
	now = expires
	if got := m.cacheIndicator(); got != "cache 40%" {
		t.Fatalf("elapsed TTL is left out: %q", got)
	}
}

func TestFooterDropsTheUnlabelledContext(t *testing.T) {
	m := layoutView(140)
	m.ctx = map[string]int64{"s1": 29400}
	if foot := ansi.Strip(m.footer(140)); strings.Contains(foot, "29.4K") || strings.Contains(foot, "15%") {
		t.Fatalf("footer still shows context: %q", foot)
	}
}

func TestEverySurfaceReadsOneContext(t *testing.T) {
	m := layoutView(140)
	m.ctx = map[string]int64{"s1": 56400}
	n, _ := m.Update(contextMsg{id: "s1", report: usage.ContextReport{Model: "haiku", Used: 1300, Window: 200000, Estimated: true, Breakdown: true, System: 300, History: 1000}})
	m = n.(chatView)
	m.overlay = overlayNone
	side, _ := m.sideRows()
	sideText := ansi.Strip(strings.Join(side, "\n"))
	comp := ansi.Strip(strings.Join(m.composer(140), "\n"))
	modal := ansi.Strip(strings.Join(m.contextBox(make([]string, 40), 140, 40), "\n"))
	if !strings.Contains(sideText, "56.4K") || !strings.Contains(comp, "28% ctx") || !strings.Contains(modal, "56.4K") {
		t.Fatalf("an older estimate overrode measured use:\nside %s\ncomposer %s\nmodal %s", sideText, comp, modal)
	}
	busEv(t, &m, daemon.KindSessionContext, "s1", usage.ContextReport{Model: "haiku", Used: 1300, Window: 200000, Estimated: true})
	side, _ = m.sideRows()
	if s := ansi.Strip(strings.Join(side, "\n")); !strings.Contains(s, "~1.3K") || strings.Contains(s, "56.4K") {
		t.Fatalf("a newer estimate (after compaction) is the current context: %s", s)
	}
	if c := ansi.Strip(strings.Join(m.composer(140), "\n")); !strings.Contains(c, "~1% ctx") {
		t.Fatalf("composer disagrees with the sidebar: %s", c)
	}
}

func TestMeterShowsAnyUse(t *testing.T) {
	m := layoutView(140)
	if got := m.meter(20, 0.01); !strings.HasPrefix(got, "#") || len(got) != 20 {
		t.Fatalf("1%% shows an empty bar: %q", got)
	}
	if got := m.meter(20, 0); strings.Contains(got, "#") {
		t.Fatalf("nothing used fills the bar: %q", got)
	}
}

func TestContextModalIsTidy(t *testing.T) {
	m := layoutView(140)
	m.ctx = map[string]int64{"s1": 56400}
	m.context = &usage.ContextReport{Model: "haiku", Used: 56400, Window: 200000, Breakdown: true, System: 2000, History: 40000}
	m.overlay = overlayContext
	box := m.contextBox(make([]string, 40), 140, 40)
	out := ansi.Strip(strings.Join(box, "\n"))
	for _, bad := range []string{"unavailable", "current prompt and model window"} {
		if strings.Contains(out, bad) {
			t.Fatalf("modal shows %q:\n%s", bad, out)
		}
	}
	for _, want := range []string{"56.4K", "200.0K", "28%", "#", "Tools", "—", "haiku"} {
		if !strings.Contains(out, want) {
			t.Fatalf("modal lacks %q:\n%s", want, out)
		}
	}
	for _, l := range box {
		if ansi.StringWidth(l) > 140 {
			t.Fatalf("row overflows the screen: %q", ansi.Strip(l))
		}
	}
	var system, history int
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "System") {
			system = strings.Index(l, "2.0K")
		}
		if strings.Contains(l, "History") {
			history = strings.Index(l, "40.0K")
		}
	}
	if system < 0 || system+len("2.0K") != history+len("40.0K") {
		t.Fatalf("values are not right-aligned in one column:\n%s", out)
	}
}

func TestModelChangeDropsStaleContext(t *testing.T) {
	m := layoutView(140)
	m.context = &usage.ContextReport{Model: "haiku", Used: 1200, Window: 64000}
	m.sessions[0].model = "gpt-6-luna"
	if c := ansi.Strip(strings.Join(m.composer(140), "\n")); strings.Contains(c, "ctx") {
		t.Fatalf("stale context after a model change: %s", c)
	}
}

func TestContextUsedIsThePromptNotTheOutput(t *testing.T) {
	m := layoutView(140)
	busEv(t, &m, daemon.KindSessionUsage, "s1", usage.Usage{Input: 6, CacheRead: 75060, CacheWrite: 38176, Output: 548, Context: 38178})
	if m.ctx["s1"] != 38178 {
		t.Fatalf("context %d, want the last step's prompt", m.ctx["s1"])
	}
	busEv(t, &m, daemon.KindSessionUsage, "s2", usage.Usage{Input: 100, CacheRead: 50, Output: 900})
	if m.ctx["s2"] != 150 {
		t.Fatalf("context without a reported prompt %d, want input + cache, no output", m.ctx["s2"])
	}
}
