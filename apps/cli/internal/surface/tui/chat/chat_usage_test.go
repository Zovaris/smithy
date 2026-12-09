package chat

import (
	"context"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

type fakeUsage struct {
	fakeSettings
	session string
}

func (f *fakeUsage) Usage(_ context.Context, session string) (events.Report, error) {
	f.session = session
	c := 1.25
	u := usage.Usage{Input: 12000, Output: 3400, CacheRead: 56000, CostUSD: &c}
	t := events.Tokens{Total: u, Runs: 2, Agents: map[string]usage.Usage{"claude": u}, Models: map[string]usage.Usage{"haiku": u}}
	return events.Report{Session: t, Today: t, Week: t, All: t}, nil
}

func TestUsageOpensAModalWithPeriodsAgentsAndModels(t *testing.T) {
	t.Parallel()
	f := &fakeUsage{}
	m := newChatTest(0)
	m.height = 50
	m.cfg = f
	m.current = "s1"
	m = cpress(typeIn(m, "/usage"), ckey("enter"))
	if f.session != "s1" {
		t.Fatalf("asked for session %q", f.session)
	}
	out := screen(m)
	for _, s := range []string{"Usage", "this session", "today", "7 days", "all time", "claude", "haiku", "3.4k", "56.0k", "$1.25"} {
		if !strings.Contains(out, s) {
			t.Fatalf("%q missing:\n%s", s, out)
		}
	}
}

func TestUsageWithoutReportsSaysSo(t *testing.T) {
	t.Parallel()
	p := usagePanel(events.Report{})
	if !strings.Contains(strings.Join(p.lines, "\n"), "no token use recorded") {
		t.Fatalf("%v", p.lines)
	}
}

type fakeBudget struct {
	fakeUsage
	cap *float64
}

func (f *fakeBudget) Budget(context.Context) (events.Budget, error) {
	return events.Budget{Today: 1.25, Cap: f.cap}, nil
}

func TestUsageShowsTheDailyCap(t *testing.T) {
	t.Parallel()
	c := 10.0
	for _, tc := range []struct {
		cap  *float64
		want string
	}{{&c, "$1.25 of $10.00 today"}, {nil, "no daily cap"}} {
		m := newChatTest(0)
		m.height = 50
		m.cfg = &fakeBudget{cap: tc.cap}
		m = cpress(typeIn(m, "/usage"), ckey("enter"))
		if out := screen(m); !strings.Contains(out, "Daily cap") || !strings.Contains(out, tc.want) {
			t.Fatalf("%q missing:\n%s", tc.want, out)
		}
	}
}
