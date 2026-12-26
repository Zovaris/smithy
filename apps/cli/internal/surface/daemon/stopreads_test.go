package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/gitx"
)

// A loop that waits on a slow GitHub ends with its context, not with the answer: smithy stop used to
// sit 5s and then end the daemon by force.
func TestLoopsEndWhileGitHubIsSlow(t *testing.T) {
	sv, url, _ := sessionTest(t, func(context.Context, string, []Exchange, Emit) (string, error) { return "ok", nil })
	code, m := post(t, url+"/v1/sessions", `{"agent":"claude","dir":"`+t.TempDir()+`","message":"see https://github.com/acme/app/pull/7"}`)
	if code != 201 {
		t.Fatalf("start %d", code)
	}
	waitStatus(t, sv, m["id"].(string), StatusDone)
	asked, answer := make(chan string, 8), make(chan struct{})
	t.Cleanup(func() { close(answer) })
	slow := func(who string) { asked <- who; <-answer }
	sv.Changes = &Changes{
		Git: func(string) (string, int, int, int, bool) { return "feat/x", 0, 0, 0, true },
		PRs: func(string, string) (*ChangePR, []ChangePR, error) { slow("changes"); return nil, nil, nil },
	}
	sv.Links = &Linker{Base: time.Minute, Max: time.Minute, Branch: func(string) string { return "" }, Repo: func(string) string { return "" },
		PR: func(string) (ghx.PRLink, error) { slow("links"); return ghx.PRLink{}, ghx.ErrNotFound }}
	sv.Tend = &Tender{Mode: func() string { return "watch" }, Sources: func() []TendRef { return []TendRef{{URL: "https://github.com/acme/app/pull/7"}} },
		Fetch: func(TendRef) (gitx.PRState, error) { slow("tend"); return gitx.PRState{}, nil }}
	for name, run := range map[string]func(context.Context){
		"changes": func(ctx context.Context) { sv.Changes.Run(ctx, sv, time.Hour) },
		"links":   func(ctx context.Context) { sv.Links.Run(ctx, sv, time.Hour) },
		"tend":    func(ctx context.Context) { sv.Tend.Run(ctx, time.Hour) },
	} {
		ctx, cancel := context.WithCancel(t.Context())
		ended := make(chan struct{})
		go func() { run(ctx); close(ended) }()
		select {
		case <-asked:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s never asked GitHub", name)
		}
		cancel()
		select {
		case <-ended:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s still runs after its context ended", name)
		}
	}
}
