package daemon

import (
	"context"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/bots"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

// A bot is talked to from smithy itself: on its own instructions, with its tools, in no chat app.
func TestTalkingToABotOutsideAChatApp(t *testing.T) {
	sv, c := routineServer(t)
	answering(sv, "Two pull requests merged.")
	srv := httptest.NewServer(sv.Handler())
	t.Cleanup(srv.Close)
	if res := do(t, "POST", srv.URL+"/v1/sessions", `{"bot":"ideas","dir":"`+c.TempDir()+`","message":"a loyalty card"}`, auth); res.StatusCode != 201 {
		t.Fatalf("%d", res.StatusCode)
	}
	if res := do(t, "POST", srv.URL+"/v1/sessions", `{"bot":"nobody","message":"hi"}`, auth); res.StatusCode != 400 {
		t.Fatalf("a bot that is not there: %d", res.StatusCode)
	}
	s := sv.Sessions()[0]
	b, _ := bots.Load("ideas")
	if s.Bot != "ideas" || s.Channel != webChannel || s.Instructions != chatInstructions(b, "") || c.h.IsChat(s.ID) {
		t.Fatalf("%+v", s)
	}

	said, err := sv.Routine(t.Context(), sv.BusKey(s.ID), aRoutine)
	if err != nil || !strings.Contains(said, "only once a person presses it") {
		t.Fatalf("%q %v", said, err)
	}
	for _, d := range sv.Pending() {
		if _, err := sv.Answer(d.ID, startRoutine, "local"); err != nil {
			t.Fatal(err)
		}
	}
	last := func() Session { // the newest run
		run(t, sv, "digest")
		for _, r := range sv.Sessions() {
			if r.Routine == "digest" {
				return r
			}
		}
		t.Fatal("it did not run")
		return Session{}
	}
	if r := last(); r.Bot != "ideas" || r.Channel != webChannel || r.Archived {
		t.Fatalf("%+v", r)
	}
	answering(sv, "Nothing merged.\nNO_REPLY")
	if r := last(); !r.Archived {
		t.Fatalf("a run with nothing to say stays in the way: %+v", r)
	}
	sv.Runners = func(string, string, string, string) (Runner, error) {
		return &fakeRunner{fn: func(context.Context, string, []Exchange, Emit) (string, error) { return "", errors.New("no network") }}, nil
	}
	r := last()
	if evs, _ := sv.st.Since(0); !slices.ContainsFunc(evs, func(e store.Event) bool {
		return e.Kind == KindSessionNotice && e.Session == r.ID && strings.Contains(string(e.Data), "The routine digest failed: no network")
	}) {
		t.Fatal("a failed run says nothing")
	}
}
