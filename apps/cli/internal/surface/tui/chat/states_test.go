package chat

import (
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func TestVisitingASessionThatWaitsOnYouOpensItsCard(t *testing.T) {
	t.Parallel()
	m := scopeScene()
	m.sessions = []chatSession{{id: "s-a", title: "alpha", dir: "/w/codes/a", state: "running"}, {id: "s-b", title: "beta", dir: "/w/codes/a", state: "done"}}
	m.setPending([]api.Decision{{ID: "ask:q", Session: "s-b", Question: "Which?", Options: []string{"x", "y"}}})
	m.visit("s-b")
	if m.current != "s-b" || m.overlay != overlayAsk || m.pending[0].ID != "ask:q" {
		t.Fatalf("selecting it opens its card: current %q overlay %v", m.current, m.overlay)
	}
}

func TestFinishedSessionsDropBelowActiveOnesAfterAMoment(t *testing.T) {
	t.Parallel()
	ss := []chatSession{
		{id: "old", state: "done"},
		{id: "run", state: "running"},
		{id: "just", state: "done", doneAt: time.Now()},
		{id: "asks", state: "done", waits: true},
	}
	got := []string{}
	for _, s := range tree(ss) {
		got = append(got, s.id)
	}
	if got[len(got)-1] != "old" || got[0] == "old" {
		t.Fatalf("order %v: the long-finished one goes last; active, just-finished and waiting ones first", got)
	}
}
