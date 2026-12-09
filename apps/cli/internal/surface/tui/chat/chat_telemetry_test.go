package chat

import (
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/limits"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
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
	if _, _, right := m.grid(140); ansi.StringWidth(strings.TrimRight(chips, " ")) != right-1 {
		t.Fatalf("telemetry touches the composer's right edge, want the 1-cell inset of the left side: %q", chips)
	}
	all := ansi.Strip(strings.Join(comp, "\n"))
	for _, bad := range []string{"unavailable", "unknown", "context 56"} {
		if strings.Contains(all, bad) {
			t.Fatalf("composer shows %q:\n%s", bad, all)
		}
	}
}

func TestCacheIndicatorOmitsUnknownParts(t *testing.T) {
	t.Parallel()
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
	if got := m.cacheIndicator(); got != "cache 40% · 5m left" {
		t.Fatalf("cache with TTL: %q", got)
	}
	floor := now.Add(4*time.Minute + 30*time.Second)
	busEv(t, &m, daemon.KindSessionCache, "s1", usage.Usage{Input: 50, CacheRead: 40, CacheWrite: 10, CacheExpiresAt: &floor, CacheExpiryMinimum: true})
	if got := m.cacheIndicator(); got != "cache 40% · ≥ 4m left" {
		t.Fatalf("cache with a minimum TTL: %q", got)
	}
	now = expires
	if got := m.cacheIndicator(); got != "cache 40%" {
		t.Fatalf("elapsed TTL is left out: %q", got)
	}
}

func TestFooterDropsTheUnlabelledContext(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	m := layoutView(140)
	if got := m.meter(20, 0.01); !strings.HasPrefix(got, "#") || len(got) != 20 {
		t.Fatalf("1%% shows an empty bar: %q", got)
	}
	if got := m.meter(20, 0); strings.Contains(got, "#") {
		t.Fatalf("nothing used fills the bar: %q", got)
	}
}

func TestContextModalIsTidy(t *testing.T) {
	t.Parallel()
	m := layoutView(140)
	m.ctx = map[string]int64{"s1": 56400}
	m.context = &usage.ContextReport{Model: "haiku", Used: 56400, Window: 200000, Breakdown: true, System: 2000, History: 40000}
	m.overlay = overlayContext
	box := m.contextBox(make([]string, 40), 140, 40)
	out := ansi.Strip(strings.Join(box, "\n"))
	for _, bad := range []string{"unavailable", "current prompt and model window", "—", "Tools", "Other"} {
		if strings.Contains(out, bad) {
			t.Fatalf("modal shows %q:\n%s", bad, out)
		}
	}
	for _, want := range []string{"56.4K", "200.0K", "28%", "=###", "haiku", "System prompt", "Messages", "Free space", "143.6K"} {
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
		if strings.Contains(l, "System prompt") {
			system = strings.Index(l, "2.7K")
		}
		if strings.Contains(l, "Messages") {
			history = strings.Index(l, "53.7K")
		}
	}
	if system <= 0 || system+len("2.7K") != history+len("53.7K") {
		t.Fatalf("values are not right-aligned in one column, or do not sum to the measured total:\n%s", out)
	}
}

func TestContextModalSplitsEveryCategory(t *testing.T) {
	t.Parallel()
	m := layoutView(140)
	m.ctx = map[string]int64{"s1": 100000}
	m.context = &usage.ContextReport{Model: "haiku", Used: 90000, Window: 1000000, Breakdown: true, Reserved: 33000, Parts: []usage.ContextItem{
		{Name: usage.PartSystem, Tokens: 5000}, {Name: usage.PartTools, Tokens: 18000}, {Name: usage.PartMCP, Tokens: 0},
		{Name: usage.PartSkills, Tokens: 4000}, {Name: usage.PartMemory, Tokens: 3000}, {Name: usage.PartMessages, Tokens: 52000},
	}}
	out := ansi.Strip(strings.Join(m.contextBox(make([]string, 40), 140, 40), "\n"))
	for _, want := range []string{"Built-in tools", "18.0K", "Skills", "Memory files", "Other", "8.0K", "0.8%", "Autocompact buffer", "33.0K", "Free space", "877.0K"} {
		if !strings.Contains(out, want) {
			t.Fatalf("modal lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "MCP tools") {
		t.Fatalf("an empty category shows:\n%s", out)
	}
}

func TestSegmentBarFillsItsWidth(t *testing.T) {
	t.Parallel()
	m := layoutView(140)
	parts := []usage.ContextItem{{Name: usage.PartSystem, Tokens: 10}, {Name: usage.PartMessages, Tokens: 30}}
	got := m.segBar(40, parts, 100, 20)
	if ansi.StringWidth(got) != 40 {
		t.Fatalf("bar width %d", ansi.StringWidth(got))
	}
	if g := ansi.Strip(got); g != "===="+strings.Repeat("#", 12)+strings.Repeat(".", 16)+"////////" {
		t.Fatalf("one solid segment for the largest part, shades for the rest: %q", g)
	}
}

func TestModelChangeDropsStaleContext(t *testing.T) {
	t.Parallel()
	m := layoutView(140)
	m.context = &usage.ContextReport{Model: "haiku", Used: 1200, Window: 64000}
	m.sessions[0].model = "gpt-6-luna"
	if c := ansi.Strip(strings.Join(m.composer(140), "\n")); strings.Contains(c, "ctx") {
		t.Fatalf("stale context after a model change: %s", c)
	}
}

func TestContextUsedIsThePromptNotTheOutput(t *testing.T) {
	t.Parallel()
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
