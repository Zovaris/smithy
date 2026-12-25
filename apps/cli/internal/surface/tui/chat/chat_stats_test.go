package chat

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/work/stats"
)

type statsSessions struct {
	fakeSettings
	calls int
}

func (f *statsSessions) Stats(_ context.Context, p stats.Period) (stats.Report, error) {
	f.calls++
	s := stats.Demo(time.Date(2026, 11, 23, 15, 0, 0, 0, time.UTC))
	s.Period = p
	if p == stats.Month {
		s.First = s.At.AddDate(0, 0, -3)
	}
	return stats.Build(s), nil
}

func TestStatsPeriodKeyCountsFurtherBack(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.width, m.height = 160, 44
	m.cfg = &statsSessions{}
	m = typeIn(m, "/stats")
	m = cpress(m, ckey("enter"))
	if out := screen(m); !strings.Contains(out, "launched, last 24 hours") {
		t.Fatalf("starts on a day:\n%s", out)
	}
	m = cpress(m, ckey("p"))
	if out := screen(m); !strings.Contains(out, "launched, last 7 days") || strings.Contains(out, "The record starts") {
		t.Fatalf("7 days:\n%s", out)
	}
	m = cpress(m, ckey("p"))
	if out := screen(m); !strings.Contains(out, "launched, last 30 days") || !strings.Contains(out, "The record starts on 20 November 2026") {
		t.Fatalf("30 days, with where the record starts:\n%s", out)
	}
	m = cpress(m, ckey("p"))
	if out := screen(m); !strings.Contains(out, "launched, last 24 hours") {
		t.Fatalf("back to a day:\n%s", out)
	}
}

func TestStatsOverlayShowsEveryViewAndItsRows(t *testing.T) {
	t.Parallel()
	f := &statsSessions{}
	m := newChatTest(0)
	m.width, m.height = 160, 44
	m.cfg = f
	m = typeIn(m, "/stats")
	m = cpress(m, ckey("enter"))
	out := screen(m)
	if m.overlay != overlayStats || f.calls == 0 {
		t.Fatalf("overlay %v calls %d", m.overlay, f.calls)
	}
	for _, n := range stats.Names {
		if !strings.Contains(out, n) {
			t.Errorf("no %s tab:\n%s", n, out)
		}
	}
	if !strings.Contains(out, "Watcher") || !strings.Contains(out, "launched today") {
		t.Fatalf("overview:\n%s", out)
	}
	m = cpress(m, ckey("right"))
	out = screen(m)
	if m.forge.tab != 1 || !strings.Contains(out, "issue") || !strings.Contains(out, "stage") {
		t.Fatalf("agents:\n%s", out)
	}
	m = cpress(m, ckey("down"))
	m = cpress(m, ckey("enter"))
	if out = screen(m); !m.forge.open || !strings.Contains(out, "worktree") {
		t.Fatalf("detail:\n%s", out)
	}
	m = cpress(m, ckey("esc"))
	if m.forge.open || m.overlay != overlayStats {
		t.Fatal("esc did not close the detail first")
	}
	m = cpress(m, ckey("esc"))
	if m.overlay != overlayNone {
		t.Fatal("esc did not close /stats")
	}
}

func TestStatsRowsSkipHeadings(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.width, m.height = 160, 44
	m.cfg = &statsSessions{}
	m = typeIn(m, "/stats")
	m = cpress(m, ckey("enter"))
	rs := m.statsRows()
	if rs[m.forge.sel].Head {
		t.Fatalf("selection starts on heading %q", rs[m.forge.sel].Cells)
	}
	for range len(rs) + 2 {
		m = cpress(m, ckey("down"))
		if rs[m.forge.sel].Head {
			t.Fatalf("down landed on heading %q", rs[m.forge.sel].Cells)
		}
	}
	for range len(rs) + 2 {
		m = cpress(m, ckey("up"))
		if rs[m.forge.sel].Head {
			t.Fatalf("up landed on heading %q", rs[m.forge.sel].Cells)
		}
	}
}

func TestStatsFlagOpensTheOverlay(t *testing.T) {
	t.Parallel()
	a, err := parseChatArgs([]string{"--stats"})
	if err != nil || !a.stats {
		t.Fatalf("%+v %v", a, err)
	}
}
