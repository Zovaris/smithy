package daemon

import (
	"context"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/work/stats"
)

func TestStatsServesEveryViewWithPendingQuestions(t *testing.T) {
	sv, url, _ := sessionTest(t, nil)
	sv.Ask("ask:q1", "Ship it?", []string{"yes", "no"})
	r, err := (&Client{Base: url, Token: testToken}).Stats(context.Background())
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

func TestStatsDemoServesTheDemoWorld(t *testing.T) {
	sv, url, _ := sessionTest(t, nil)
	sv.StatsDemo = true
	r, err := (&Client{Base: url, Token: testToken}).Stats(context.Background())
	if err != nil || !r.Demo || len(r.Views[1].Rows) == 0 {
		t.Fatalf("%+v %v", r, err)
	}
}
