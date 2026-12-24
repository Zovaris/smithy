package daemon

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
)

// A pull request that somebody merged or closed on GitHub leaves nothing to ask.
func TestAMergeQuestionClosesWithItsPullRequest(t *testing.T) {
	const gone, still = "https://github.com/acme/app/pull/9", "https://github.com/acme/app/pull/8"
	sv, base, _ := sessionTest(t, func(context.Context, string, []Exchange, Emit) (string, error) {
		return "opened " + gone + " and " + still, nil
	})
	f := &fakeLinks{prs: map[string]ghx.PRLink{gone: {URL: gone, Number: 9, State: "CLOSED"}, still: {URL: still, Number: 8, State: "OPEN"}}}
	sv.Links = f.linker()
	_, m := post(t, base+"/v1/sessions", `{"agent":"claude","dir":"`+t.TempDir()+`","message":"go"}`)
	id := m["id"].(string)
	waitStatus(t, sv, id, StatusDone)
	ask := func(pr string) string {
		q := "pr:" + url.QueryEscape(pr) + "/" + strings.Repeat("a", 40) + "/00aa11bb22cc"
		if err := sv.askDecision(Decision{ID: q, Question: "Merge it?\n" + pr, Options: []string{mergeIt, leaveMerge}, Session: id}); err != nil {
			t.Fatal(err)
		}
		return q
	}
	a, b, c := ask(gone), ask(still), "merge:batch/01"
	if err := sv.Ask(c, "Merge "+gone+" (batch/01)?", []string{"merge", "hold"}); err != nil {
		t.Fatal(err)
	}
	sv.refreshLinks(id)
	sv.mu.Lock()
	defer sv.mu.Unlock()
	for _, q := range []string{a, c} {
		if o := sv.decisions[q].Outcome; o == nil || o.Answer != "already closed" || !sv.routed[q] {
			t.Errorf("%s: %+v", q, o)
		}
	}
	if o := sv.decisions[b].Outcome; o != nil {
		t.Errorf("an open pull request still waits: %+v", o)
	}
}
