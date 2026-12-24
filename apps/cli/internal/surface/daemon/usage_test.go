package daemon

import (
	"context"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

func TestUsageReportsSessionTokensByAgentAndModel(t *testing.T) {
	_, url, _ := sessionTest(t, func(_ context.Context, _ string, _ []Exchange, e Emit) (string, error) {
		e.Usage(usage.Usage{Input: 7, Output: 3})
		return "ok", nil
	})
	c := &Client{Base: url, Token: testToken}
	s, err := c.StartSession(context.Background(), "claude", t.TempDir(), "hi")
	if err != nil {
		t.Fatal(err)
	}
	var rep events.Report
	waitFor(t, func() bool {
		rep, err = c.Usage(context.Background(), s.ID)
		return err == nil && rep.Session.Runs == 1
	})
	if rep.Session.Total.Input != 7 || rep.Session.Agents["claude"].Output != 3 || rep.All.Total.Input < 7 {
		t.Fatalf("report %+v", rep)
	}
}

// A session that names no agent runs the default one, and its use counts for that one.
func TestUsageNamesTheDefaultAgent(t *testing.T) {
	_, url, _ := sessionTest(t, func(_ context.Context, _ string, _ []Exchange, e Emit) (string, error) {
		e.Usage(usage.Usage{Input: 7})
		return "ok", nil
	})
	t.Setenv("AGENT_CLI", "opencode")
	c := &Client{Base: url, Token: testToken}
	s, err := c.StartSession(context.Background(), "", t.TempDir(), "hi")
	if err != nil {
		t.Fatal(err)
	}
	var rep events.Report
	waitFor(t, func() bool {
		rep, err = c.Usage(context.Background(), s.ID)
		return err == nil && rep.Session.Runs == 1
	})
	if rep.Session.Agents["opencode"].Input != 7 {
		t.Fatalf("agents %+v", rep.Session.Agents)
	}
}

func TestLifeUsageServesTheDaySeries(t *testing.T) {
	_, url, _ := sessionTest(t, nil)
	if err := events.Append(events.Event{Kind: "usage", Model: "local", Usage: &usage.Usage{Input: 5, Output: 2}}); err != nil {
		t.Fatal(err)
	}
	r, err := (&Client{Base: url, Token: testToken}).Life(context.Background())
	if err != nil || r.Tokens < 7 || r.DaysUsed < 1 || r.Streak < 1 || len(r.Week) != 7 || len(r.Series) < 365 {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestEstimateKnowsModelFamiliesOnly(t *testing.T) {
	t.Parallel()
	if estimate("llama3", usage.Usage{Input: 1}) != nil || estimate("", usage.Usage{}) != nil {
		t.Fatal("unknown family priced")
	}
}

func TestBudgetServesTodaysSpendAndCap(t *testing.T) {
	_, url, _ := sessionTest(t, nil)
	if err := config.Set(config.UserFile(), "auto.max_cost_per_day", "5"); err != nil {
		t.Fatal(err)
	}
	cost := 1.25
	if err := events.Append(events.Event{Kind: "usage", Model: "local", Usage: &usage.Usage{Input: 1, CostUSD: &cost}}); err != nil {
		t.Fatal(err)
	}
	b, err := (&Client{Base: url, Token: testToken}).Budget(context.Background())
	if err != nil || b.Today != 1.25 || b.Cap == nil || *b.Cap != 5 {
		t.Fatalf("%+v %v", b, err)
	}
}
