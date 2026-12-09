package chat

import (
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/charmbracelet/x/ansi"
)

func TestTokPerSecUsesReportedTokens(t *testing.T) {
	t.Parallel()
	r := tokPerSec(380, 9999, 10*time.Second)
	if r.rate != 38 || r.est {
		t.Fatalf("reported tokens: %+v", r)
	}
	if got := r.String(); got != "38 tok/s" {
		t.Fatalf("label %q", got)
	}
}

func TestTokPerSecEstimatesFromText(t *testing.T) {
	t.Parallel()
	r := tokPerSec(0, 1600, 10*time.Second)
	if r.rate != 40 || !r.est {
		t.Fatalf("estimate: %+v", r)
	}
	if got := r.String(); got != "~40 tok/s" {
		t.Fatalf("label %q", got)
	}
}

func TestTokPerSecZeroDurationIsUnknown(t *testing.T) {
	t.Parallel()
	for _, d := range []time.Duration{0, -time.Second, 400 * time.Millisecond} {
		if r := tokPerSec(500, 500, d); r.rate != 0 || r.String() != "" {
			t.Fatalf("%v: %+v %q", d, r, r.String())
		}
	}
	if r := tokPerSec(0, 0, 5*time.Second); r.String() != "" {
		t.Fatalf("no output: %q", r.String())
	}
}

func TestTokPerSecUpdatesOncePerSecond(t *testing.T) {
	t.Parallel()
	a, b := tokPerSec(100, 0, 2100*time.Millisecond), tokPerSec(100, 0, 2900*time.Millisecond)
	if a != b {
		t.Fatalf("rate moved inside one second: %+v %+v", a, b)
	}
}

func TestTPSAverage(t *testing.T) {
	t.Parallel()
	var s tpsStats
	s.add(tps{rate: 30})
	s.add(tps{rate: 50, est: true})
	if s.last.rate != 50 || s.avg().rate != 40 || !s.avg().est {
		t.Fatalf("stats %+v avg %+v", s, s.avg())
	}
	s.add(tps{})
	if s.n != 2 {
		t.Fatal("an unknown rate counted toward the average")
	}
}

func TestSpinRowShowsLiveTPS(t *testing.T) {
	t.Parallel()
	m := layoutView(140)
	now := time.Unix(1000, 0)
	m.clock = func() time.Time { return now }
	m.sessions[0].state, m.sessions[0].turn = "running", now.Add(-10*time.Second)
	m.addStreamed("s1", 1600)
	_, verb := kit.PickTurn("s1", m.sessions[0].turn)
	if row := ansi.Strip(m.spinRow(140)); !strings.Contains(row, verb+" "+m.th.G.Dot+" ~40 tok/s") {
		t.Fatalf("estimated live rate missing: %q", row)
	}
	busEv(t, &m, daemon.KindSessionUsage, "s1", usage.Usage{Output: 380})
	if row := ansi.Strip(m.spinRow(140)); !strings.Contains(row, verb+" "+m.th.G.Dot+" 38 tok/s") {
		t.Fatalf("reported live rate missing: %q", row)
	}
}

func TestSidebarWorkShowsLastAndAverageTPS(t *testing.T) {
	t.Parallel()
	m := layoutView(140)
	now := time.Unix(1000, 0)
	m.clock = func() time.Time { return now }
	m.sessions[0].turn = now.Add(-10 * time.Second)
	m.addStreamed("s1", 1200)
	m.endTurnTPS("s1")
	m.sessions[0].turn = now.Add(-10 * time.Second)
	m.addStreamed("s1", 400)
	m.endTurnTPS("s1")
	rows, _ := m.sideRows()
	all := ansi.Strip(strings.Join(rows, "\n"))
	if !strings.Contains(all, "work") || !strings.Contains(all, "~10 tok/s last · ~20 avg") {
		t.Fatalf("work block lacks tok/s:\n%s", all)
	}
}
