package daemon

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
)

func routineServer(t *testing.T) (*Server, *chat) {
	t.Helper()
	withLinear(t, nil)
	sv, c := talkServer(t)
	sv.Workflows = sv.NewWorkflows(workflow.Store{Dir: filepath.Join(t.TempDir(), "workflows")})
	t.Cleanup(sv.Workflows.Wait)
	return sv, c
}

func (c *chat) session(thread string) string {
	c.Helper()
	for _, s := range c.sv.Sessions() {
		if c.h.IsChat(s.ID) && s.Channel == "discord/200" && s.Routine == "" {
			return s.ID
		}
	}
	c.Fatal("no chat session")
	return ""
}

var aRoutine = api.RoutineReq{Action: "add", Name: "digest", Prompt: "Tell what merged.", Cron: "0 9 * * 1-5", TZ: "America/Bogota"}

// A routine asked for in a chat runs only after a person says yes, and answers in a thread of its own.
func TestARoutineIsTurnedOnInTheChatAndPostsThere(t *testing.T) {
	sv, c := routineServer(t)
	got := answering(sv, "Two pull requests merged.")
	c.say("1", "", "every morning tell me what merged")
	c.see("t1", "Two pull requests")
	key := sv.BusKey(c.session("t1"))
	if said, err := sv.Routine(t.Context(), key, aRoutine); err != nil || !strings.Contains(said, "only once a person presses it") {
		t.Fatalf("%q %v", said, err)
	}
	if on := sv.Workflows.Store.Enabled(); len(on) != 0 {
		t.Fatalf("on without a yes: %+v", on)
	}
	p := c.see("t1", "Turn on the routine digest?")
	if !strings.Contains(p.n.Text, "weekdays at 09:00 (America/Bogota)") || !strings.Contains(p.n.Text, "Tell what merged.") {
		t.Fatalf("%+v", p.n)
	}
	c.press(p, startRoutine, "5")
	c.see("t1", "The routine digest is on: weekdays at 09:00 (America/Bogota). Next: ")
	on := sv.Workflows.Store.Enabled()
	if len(on) != 1 || on[0].Task.Channel != "discord/200" || on[0].TZ != "America/Bogota" {
		t.Fatalf("%+v", on)
	}
	if err := sv.Workflows.RunTask(context.Background(), "digest"); err != nil {
		t.Fatal(err)
	}
	c.see("new-digest", "Two pull requests merged.")
	if l := got(); !strings.HasPrefix(l[len(l)-1], "Tell what merged.") || !strings.Contains(l[len(l)-1], nothingToSay) {
		t.Fatalf("%q", l)
	}
	n := len(got())
	c.say("9", "new-digest", "which ones?")
	eventually(t, "the reply reaches the routine's session", func() bool { l := got(); return len(l) > n && strings.Contains(l[len(l)-1], "which ones?") })
	if said, err := sv.Routine(t.Context(), key, api.RoutineReq{Action: "list"}); err != nil || !strings.Contains(said, "digest: weekdays at 09:00 (America/Bogota), on.") {
		t.Fatalf("%q %v", said, err)
	}
	if _, err := sv.Routine(t.Context(), key, api.RoutineReq{Action: "off", Name: "digest"}); err != nil || len(sv.Workflows.Store.Enabled()) != 0 {
		t.Fatalf("off: %v", err)
	}
}

func TestARoutineWithNothingToSayPostsNothing(t *testing.T) {
	sv, c := routineServer(t)
	answering(sv, "Nothing merged.\n"+nothingToSay)
	run(t, sv, "quiet")
	c.notes()
	if p, ok := c.room.last("200/new-quiet", ""); ok {
		t.Fatalf("posted %+v", p)
	}
	for s, want := range map[string]bool{"NO_REPLY": true, "x\n**NO_REPLY**\n": true, "I would say NO_REPLY here": false, "": false} {
		if quiet(s) != want {
			t.Errorf("quiet(%q) = %v", s, !want)
		}
	}
}

// A bot without a chat channel answers in smithy itself, in the folder of its routine.
func TestARoutineAnswersInSmithy(t *testing.T) {
	sv, _ := routineServer(t)
	answering(sv, "Two pull requests wait for you.")
	dir := t.TempDir()
	st := sv.Workflows.Store
	if err := st.SaveTask(workflow.Schedule{Name: "here", Dir: dir, Cron: "0 9 * * *", Task: &workflow.Task{Prompt: "Look.", Channel: webChannel, Bot: "smithy"}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	run(t, sv, "here")
	h, err := st.History("task-here", 1)
	if err != nil || len(h) != 1 || h[0].Status != workflow.StatusOK {
		t.Fatalf("%+v %v", h, err)
	}
	s, ok := sv.session(h[0].Steps[0].Output)
	if !ok || s.Bot != "smithy" || s.Channel != webChannel || s.Routine != "here" {
		t.Fatalf("%+v", s)
	}
}

// A failure is always told, and one that goes on turns the routine off.
func TestARoutineThatKeepsFailingIsTurnedOff(t *testing.T) {
	sv, c := routineServer(t)
	sv.Runners = func(string, string, string, string) (Runner, error) { return nil, errors.New("no such agent") }
	for range maxRoutineFails {
		if len(sv.Workflows.Store.Enabled()) == 0 && c.failed() {
			t.Fatal("turned off too early")
		}
		run(t, sv, "broken")
	}
	c.see("new-broken", "The routine broken failed: ")
	c.see("new-broken", "3 times in a row, so I turned it off")
	if on := sv.Workflows.Store.Enabled(); len(on) != 0 {
		t.Fatalf("%+v", on)
	}
}

func (c *chat) failed() bool { _, ok := c.room.last("200/new-broken", "failed"); return ok }

// run saves routine name when it is new and runs it to its end.
func run(t *testing.T, sv *Server, name string) {
	t.Helper()
	st := sv.Workflows.Store
	if _, _, err := st.GetSchedule(name); err != nil {
		if err := st.SaveTask(workflow.Schedule{Name: name, Cron: "0 9 * * *", Task: &workflow.Task{Prompt: "Look.", Channel: "discord/200"}}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if err := sv.Workflows.RunTask(context.Background(), name); err != nil {
		t.Fatal(err)
	}
	sv.Workflows.Wait()
}

func TestWhatARoutineMayNotDo(t *testing.T) {
	sv, c := routineServer(t)
	answering(sv, "ok")
	c.say("1", "", "hi")
	c.see("t1", "ok")
	key := sv.BusKey(c.session("t1"))
	with := func(f func(*api.RoutineReq)) api.RoutineReq { q := aRoutine; f(&q); return q }
	for name, q := range map[string]api.RoutineReq{
		"too often":     with(func(q *api.RoutineReq) { q.Cron = "*/5 * * * *" }),
		"no such zone":  with(func(q *api.RoutineReq) { q.TZ = "Mars/Base" }),
		"a secret":      with(func(q *api.RoutineReq) { q.Prompt = "use 123456789:" + strings.Repeat("A", 35) }),
		"not its own":   {Action: "off", Name: "other"},
		"unknown":       {Action: "run", Name: "digest"},
		"path for name": with(func(q *api.RoutineReq) { q.Name = "../x" }),
	} {
		if _, err := sv.Routine(t.Context(), key, q); err == nil {
			t.Errorf("%s: allowed", name)
		}
	}
	if err := sv.Workflows.Store.SaveTask(workflow.Schedule{Name: "other", Cron: "0 9 * * *", Task: &workflow.Task{Prompt: "Mine."}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := sv.Routine(t.Context(), key, with(func(q *api.RoutineReq) { q.Name = "other" })); err == nil {
		t.Error("it took over a schedule of the person")
	}
	id, _, err := sv.startRoutine(workflow.SessionCall{Prompt: "x", Schedule: "other"})
	if id != "" || err != nil {
		t.Fatalf("a plain task ran as a bot: %s %v", id, err)
	}
	s, err := sv.newSessionIn(seat{bot: "smithy", channel: "discord/200", routine: "digest"}, "", "claude", "", "", t.TempDir(), "x", "routine:digest", "Talk.")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sv.Routine(t.Context(), sv.BusKey(s.ID), aRoutine); !errors.Is(err, errBusDenied) || !strings.Contains(err.Error(), "no person is in this conversation") {
		t.Errorf("a routine made a routine: %v", err)
	}
	if err := sv.SendSession(s.ID, "make it Tuesdays", "discord:5"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "its turn", func() bool { return !sv.alone(s) })
	if said, err := sv.Routine(t.Context(), sv.BusKey(s.ID), aRoutine); err != nil || !strings.Contains(said, "button") {
		t.Errorf("a person asked for it in the thread: %q %v", said, err)
	}
}

// What a routine asks opens its thread, so a person can answer it there.
func TestARoutineAsksInItsThread(t *testing.T) {
	sv, c := routineServer(t)
	answering(sv, "ok")
	s, err := sv.newSessionIn(seat{bot: "smithy", channel: "discord/200", routine: "digest"}, "", "claude", "", "", t.TempDir(), "x", "me", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := sv.askDecision(Decision{ID: "ask-1", Question: "Delete it?", Options: []string{"yes", "no"}, Session: s.ID}); err != nil {
		t.Fatal(err)
	}
	c.see("new-digest", "Delete it?")
}
