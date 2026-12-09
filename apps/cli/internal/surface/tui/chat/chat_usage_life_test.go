package chat

import (
	"context"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/charmbracelet/x/ansi"
)

type fakeLife struct{ fakeUsage }

func (fakeLife) Life(context.Context) (events.LifeReport, error) {
	var l events.Life
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.Local)
	for d := range 40 {
		if d%3 != 1 {
			l.Add(events.Event{T: now.AddDate(0, 0, -d), Kind: "usage", Session: "s", Usage: &usage.Usage{Input: int64(1000 * (d + 1)), Output: 50, CacheRead: 300}}, time.Local, nil)
		}
	}
	return l.Report(now), nil
}

func openLife(t *testing.T, width int) chatView {
	t.Helper()
	m := newChatTest(0)
	m.height, m.width = 60, width
	m.cfg = &fakeLife{}
	m = cpress(typeIn(m, "/usage"), ckey("enter"))
	for m.pal.sel != usageLifetime {
		m = cpress(m, ckey("tab"))
	}
	return m
}

func TestUsageLifetimeShowsTilesHeatmapAndWeek(t *testing.T) {
	t.Parallel()
	m := openLife(t, 140)
	out := ansi.Strip(screen(m))
	for _, s := range []string{"lifetime", "tokens", "peak day", "days used", "streak", "first used", "Last 7 days", "Messages", "Cache read", "2026-11-27", "Mon", "less", "more"} {
		if !strings.Contains(out, s) {
			t.Fatalf("%q missing:\n%s", s, out)
		}
	}
	m = cpress(m, ckey("left"))
	if !strings.Contains(ansi.Strip(screen(m)), "2026-11-20") {
		t.Fatalf("left did not move a week back:\n%s", ansi.Strip(screen(m)))
	}
	m = cpress(m, ckey("up"))
	if !strings.Contains(ansi.Strip(screen(m)), "2026-11-19") {
		t.Fatalf("up did not move a day back")
	}
}

func TestUsageLifetimeFitsANarrowTerminal(t *testing.T) {
	t.Parallel()
	m := openLife(t, 60)
	for _, l := range strings.Split(screen(m), "\n") {
		if ansi.StringWidth(l) > 60 {
			t.Fatalf("line wider than 60: %q", ansi.Strip(l))
		}
	}
	if !strings.Contains(ansi.Strip(screen(m)), "Last 7 days") {
		t.Fatal("week table missing when narrow")
	}
}

func TestMixRGBKeepsTheEndsAndGoesStraight(t *testing.T) {
	t.Parallel()
	a, b := color.RGBA{0, 0, 0, 255}, color.RGBA{200, 100, 0, 255}
	if mixRGB(a, b, 0) != a || mixRGB(a, b, 1) != b || mixRGB(a, b, 0.5) != (color.RGBA{100, 50, 0, 255}) {
		t.Fatal(mixRGB(a, b, 0.5))
	}
}

func TestNearHueKeepsADimOrangeOrange(t *testing.T) {
	t.Parallel()
	accent := color.RGBA{0xF2, 0x76, 0x2E, 255}
	h0, _ := hueOf(accent)
	c := nearHue(mixRGB(color.RGBA{0x1a, 0x1a, 0x1a, 255}, accent, 0.35), accent)
	if h, s := hueOf(c); s < 0.3 || h < h0-20 || h > h0+20 {
		t.Fatalf("%v hue %v sat %v", c, h, s)
	}
}
