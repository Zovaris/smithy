package stats

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func TestEmptyStateWrapsInsteadOfCutting(t *testing.T) {
	fixture(t)
	m := newTest(130, 40, func(time.Time) Snapshot { return Snapshot{} })
	m.view = vAgents
	out := strings.Join(strings.Fields(ansi.Strip(m.View().Content)), " ")
	if !strings.Contains(out, "log preview.") {
		t.Fatalf("the agents empty state is cut:\n%s", ansi.Strip(m.View().Content))
	}
}

func TestDecisionsCountsTheDaemonsWaitingQuestions(t *testing.T) {
	fixture(t)
	waitingQuestions = func() ([]Waiting, error) {
		return []Waiting{{ID: "d1", Question: "Merge PR #9?", Asked: fixedNow.Add(-time.Minute)}, {ID: "d2", Question: "Which DB?", Session: "s1"}}, nil
	}
	s := Load(fixedNow)
	if len(s.Waiting) != 2 {
		t.Fatalf("waiting = %d, want the daemon's 2", len(s.Waiting))
	}
	m := newTest(130, 40, func(time.Time) Snapshot { return s })
	got := 0
	for _, r := range m.rows(vNeeds) {
		if r.chip == "answer" {
			got++
		}
	}
	if got != 2 {
		t.Fatalf("Decisions view lists %d waiting questions, want 2", got)
	}
	m.view = vNeeds
	if out := ansi.Strip(m.View().Content); !strings.Contains(out, "Merge PR #9?") {
		t.Fatalf("the waiting question is not shown:\n%s", out)
	}
}

func TestDecisionsWithoutDaemonIsNotAnError(t *testing.T) {
	fixture(t)
	if s := Load(fixedNow); len(s.Errors) != 0 || len(s.Waiting) != 0 {
		t.Fatalf("no daemon: errors %v waiting %d", s.Errors, len(s.Waiting))
	}
}
