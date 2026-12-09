package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/models"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/pool"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

func limitsOf(t *testing.T, url string) map[string]AgentLimits {
	t.Helper()
	res := do(t, "GET", url+"/v1/usage/limits", "", auth)
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	var out UsageLimits
	if res.StatusCode != 200 || json.Unmarshal(b, &out) != nil {
		t.Fatalf("%d %s", res.StatusCode, b)
	}
	m := map[string]AgentLimits{}
	for _, a := range out.Agents {
		m[a.Agent] = a
	}
	return m
}

func noProbes(sv *Server) { sv.LimitProbes = map[string]LimitProbe{} }

func TestUsageLimitsKeepsClaudesWindowsOutsideALiveSession(t *testing.T) {
	sv, url, _ := sessionTest(t, nil)
	noProbes(sv)
	if got := limitsOf(t, url); len(got) != 0 {
		t.Fatalf("limits with nothing reported: %+v", got)
	}
	soon := time.Now().Add(time.Hour).Unix()
	// claude names one window per event; the bar needs both, so each is kept until it resets.
	(&emitter{sv: sv, id: "s-1"}).Limits(PlanLimits{FiveHour: &PlanWindow{Utilization: 0.31, ResetsAt: soon, Status: "allowed"}})
	(&emitter{sv: sv, id: "s-1"}).Limits(PlanLimits{SevenDay: &PlanWindow{Utilization: 0.12, ResetsAt: soon}})
	c := limitsOf(t, url)["claude"]
	if c.Source != "session" || c.At == 0 || len(c.Windows) != 2 {
		t.Fatalf("claude %+v", c)
	}
	if w := c.Windows[0]; w.ID != "five_hour" || w.Minutes != 300 || w.Utilization != 0.31 || w.ResetsAt != soon || w.Status != "allowed" {
		t.Fatalf("five_hour %+v", w)
	}
	if w := c.Windows[1]; w.ID != "seven_day" || w.Minutes != 10080 || w.Utilization != 0.12 {
		t.Fatalf("seven_day %+v", w)
	}
}

func TestUsageLimitsReplaysTheStoreAndDropsAWindowPastItsReset(t *testing.T) {
	sv, url, _ := sessionTest(t, nil)
	noProbes(sv)
	past, soon := time.Now().Add(-time.Minute).Unix(), time.Now().Add(time.Hour).Unix()
	b, _ := json.Marshal(PlanLimits{FiveHour: &PlanWindow{Utilization: 0.9, ResetsAt: past}, SevenDay: &PlanWindow{Utilization: 0.4, ResetsAt: soon}})
	sv.apply(store.Event{Kind: KindSessionLimits, Session: "s-old", Time: time.Now().Add(-2 * time.Hour), Data: b})
	c := limitsOf(t, url)["claude"]
	if len(c.Windows) != 1 || c.Windows[0].ID != "seven_day" || c.Windows[0].Utilization != 0.4 {
		t.Fatalf("a window past its reset is not a number to show: %+v", c)
	}
}

func TestUsageLimitsAsksEachAgentsOwnCLIAndKeepsTheAnswerAWhile(t *testing.T) {
	sv, url, _ := sessionTest(t, nil)
	calls := 0
	soon := time.Now().Add(time.Hour).Unix()
	sv.LimitProbes = map[string]LimitProbe{
		"codex": func(context.Context) ([]models.Window, error) {
			calls++
			return []models.Window{{Minutes: 300, Used: 0.02, ResetsAt: soon}, {Minutes: 10080, Used: 0.5, ResetsAt: soon}, {Minutes: 43200, Used: 0.25}}, nil
		},
		"pi": func(context.Context) ([]models.Window, error) { return nil, errors.New("not signed in") },
	}
	got := limitsOf(t, url)
	x := limitsOf(t, url)["codex"]
	if calls != 1 {
		t.Fatalf("the CLI was asked %d times for two reads", calls)
	}
	if len(x.Windows) != 3 || x.Windows[0].ID != "five_hour" || x.Windows[1].ID != "seven_day" || x.Windows[2].ID != "month" || x.Windows[2].Utilization != 0.25 || x.Source != "cli" || x.At == 0 {
		t.Fatalf("codex %+v", x)
	}
	if _, ok := got["pi"]; ok {
		t.Fatalf("an agent that could not answer has no entry: %+v", got["pi"])
	}
}

func TestUsageLimitsOrdersByUseAndNamesAPoolLimit(t *testing.T) {
	sv, url, _ := sessionTest(t, nil)
	noProbes(sv)
	for _, a := range []string{"opencode", "opencode", "acp:opencode", "claude"} {
		if err := events.Append(events.Event{Kind: "usage", Agent: a, Usage: &usage.Usage{Input: 1}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Add("work", "opencode", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(3 * time.Hour).Truncate(time.Second)
	if err := pool.MarkLimited("work", until); err != nil {
		t.Fatal(err)
	}
	res := do(t, "GET", url+"/v1/usage/limits", "", auth)
	defer res.Body.Close()
	var out UsageLimits
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || len(out.Agents) != 2 {
		t.Fatalf("%+v %v", out, err)
	}
	o := out.Agents[0]
	if o.Agent != "opencode" || o.Turns != 3 || o.LimitedUntil != until.Unix() || len(o.Windows) != 0 {
		t.Fatalf("opencode first, limited, with no invented window: %+v", o)
	}
	if c := out.Agents[1]; c.Agent != "claude" || c.Turns != 1 || c.LimitedUntil != 0 {
		t.Fatalf("claude %+v", c)
	}
}
