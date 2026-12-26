package daemon

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/work/stats"
)

func TestStatsServesEveryViewWithPendingQuestions(t *testing.T) {
	sv, url, _ := sessionTest(t, nil)
	sv.Ask("ask:q1", "Ship it?", []string{"yes", "no"})
	r, err := (&Client{Base: url, Token: testToken}).Stats(context.Background(), stats.Day)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Views) != len(stats.Names) || r.Views[3].Name != "Decisions" {
		t.Fatalf("views %+v", r.Views)
	}
	if len(r.Views[3].Rows) == 0 || r.Views[3].Rows[0].Cells[1] != "Answer: Ship it?" {
		t.Fatalf("decisions %+v", r.Views[3].Rows)
	}
}

func TestStatsCountsThePeriodInTheReadersZone(t *testing.T) {
	sv, url, _ := sessionTest(t, nil)
	if res := do(t, "GET", url+"/v1/stats?period=1y", "", auth); res.StatusCode != 400 {
		t.Errorf("1y: %d, want 400", res.StatusCode)
	}
	sv.mu.Lock()
	for id, age := range map[string]time.Duration{"a": time.Hour, "b": 60 * time.Hour, "c": 40 * 24 * time.Hour} {
		sv.sessions[id] = &live{s: Session{ID: id, Title: id, Created: time.Now().Add(-age), Status: StatusDone}}
	}
	sv.mu.Unlock()
	for q, want := range map[string]int{"": 1, "?period=24h": 1, "?period=7d": 2, "?period=30d&tz=Asia/Tokyo": 2, "?period=7d&tz=No/Where": 2} {
		var r stats.Report
		if c := getJSONAt(t, url+"/v1/stats"+q, &r); c != 200 {
			t.Fatalf("%s: %d", q, c)
		}
		n := 0
		for _, x := range r.Sessions.Started {
			n += x.N
		}
		if n != want {
			t.Errorf("%q: %d sessions started, want %d", q, n, want)
		}
		if strings.Contains(q, "Tokyo") && r.From.Format("15:04-07:00") != "00:00+09:00" {
			t.Errorf("a day in Tokyo begins at %s", r.From)
		}
	}
}

func TestStatsDemoServesTheDemoWorld(t *testing.T) {
	sv, url, _ := sessionTest(t, nil)
	sv.StatsDemo = true
	r, err := (&Client{Base: url, Token: testToken}).Stats(context.Background(), stats.Day)
	if err != nil || !r.Demo || len(r.Views[1].Rows) == 0 {
		t.Fatalf("%+v %v", r, err)
	}
}
