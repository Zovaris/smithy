package workflow

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

type sessions struct {
	mu    sync.Mutex
	calls []SessionCall
}

func (ss *sessions) env(e Env) Env {
	e.Session = func(_ context.Context, c SessionCall) (string, error) {
		ss.mu.Lock()
		defer ss.mu.Unlock()
		ss.calls = append(ss.calls, c)
		return "s1", nil
	}
	e.SessionWait = func(context.Context, string) (string, float64, error) { return "done", 0.25, nil }
	return e
}

func task(name, cron string) Schedule {
	return Schedule{Name: name, Cron: cron, Dir: "/repo", Task: &Task{Prompt: "Sum up the open PRs", Agent: "claude", Model: "haiku", Effort: "low", Template: "briefing"}}
}

func TestSaveTaskRunsOneSession(t *testing.T) {
	t.Parallel()
	s := store(t)
	if err := s.SaveTask(task("brief", "0 9 * * *"), at("2026-11-27 08:00")); err != nil {
		t.Fatal(err)
	}
	ss := &sessions{}
	sc := &Scheduler{Store: s, Env: ss.env((&fake{}).env())}
	sc.Tick(context.Background(), at("2026-11-27 09:00"))
	sc.Wait()
	h, _ := s.ScheduleHistory("brief", 5)
	if len(ss.calls) != 1 || len(h) != 1 {
		t.Fatalf("calls=%+v runs=%+v", ss.calls, h)
	}
	c := ss.calls[0]
	if c.Dir != "/repo" || c.Agent != "claude" || c.Model != "haiku" || c.Effort != "low" || !strings.Contains(c.Prompt, "open PRs") {
		t.Fatalf("%+v", c)
	}
	if h[0].Status != StatusOK || h[0].CostUSD != 0.25 || h[0].Steps[0].Output != "s1" {
		t.Fatalf("%+v", h[0])
	}
	l, _ := s.Tasks()
	if len(l) != 1 || !l[0].Enabled || l[0].Every != "daily at 09:00" || l[0].Task.Template != "briefing" {
		t.Fatalf("%+v", l)
	}
}

func TestTaskNameLeavesRoomForItsWorkflow(t *testing.T) {
	t.Parallel()
	s := store(t)
	if err := s.SaveTask(task(strings.Repeat("a", 44), "0 9 * * *"), time.Now()); err == nil {
		t.Fatal("want a name error")
	}
	if err := s.SaveTask(Schedule{Name: "x", Cron: "0 9 * * *", Task: &Task{}}, time.Now()); err == nil {
		t.Fatal("want a prompt error")
	}
}

func TestRemoveTaskRemovesItsWorkflow(t *testing.T) {
	t.Parallel()
	s := store(t)
	s.SaveTask(task("brief", "0 9 * * *"), time.Now())
	if err := s.RemoveSchedule("brief"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Get("task-brief"); err == nil {
		t.Fatal("task workflow kept")
	}
}

func TestRunTaskNowKeepsItInTheHistory(t *testing.T) {
	t.Parallel()
	s := store(t)
	s.SaveTask(task("brief", "0 9 * * *"), time.Now())
	s.DisableSchedule("brief")
	sc := &Scheduler{Store: s, Env: (&sessions{}).env((&fake{}).env())}
	if err := sc.RunTask(context.Background(), "brief"); err != nil {
		t.Fatal(err)
	}
	sc.Wait()
	h, _ := s.ScheduleHistory("brief", 5)
	if len(h) != 1 || h[0].Trigger != TriggerManual {
		t.Fatalf("%+v", h)
	}
}

func TestMissedRunWithinGraceRunsOnceElseSkipped(t *testing.T) {
	t.Parallel()
	s := store(t)
	s.Grace = time.Hour
	s.SaveTask(task("brief", "0 9 * * *"), at("2026-11-27 08:00"))
	ss := &sessions{}
	sc := &Scheduler{Store: s, Env: ss.env((&fake{}).env())}
	sc.Missed(at("2026-11-27 09:40"))
	sc.Tick(context.Background(), at("2026-11-27 09:40"))
	sc.Wait()
	sc.Tick(context.Background(), at("2026-11-27 09:41"))
	sc.Wait()
	if len(ss.calls) != 1 {
		t.Fatalf("within grace: %d runs", len(ss.calls))
	}

	s.SaveTask(task("late", "0 9 * * *"), at("2026-11-27 08:00"))
	sc.Missed(at("2026-11-27 12:00"))
	sc.Tick(context.Background(), at("2026-11-27 12:00"))
	sc.Wait()
	h, _ := s.ScheduleHistory("late", 5)
	if len(ss.calls) != 1 || len(h) != 1 || h[0].Status != StatusSkipped || !h[0].Started.Equal(at("2026-11-27 09:00")) {
		t.Fatalf("calls=%d %+v", len(ss.calls), h)
	}
	sc.Missed(at("2026-11-27 12:01"))
	if h, _ := s.ScheduleHistory("late", 5); len(h) != 1 {
		t.Fatalf("skipped twice: %+v", h)
	}
}

func TestPRMergedFiresMatchingTasks(t *testing.T) {
	t.Parallel()
	s := store(t)
	tk := task("notes", "")
	tk.GitHub = &GitHubTrigger{Event: EventPRMerged, Repo: "acme/app"}
	if err := s.SaveTask(tk, time.Now()); err != nil {
		t.Fatal(err)
	}
	ss := &sessions{}
	sc := &Scheduler{Store: s, Env: ss.env((&fake{}).env())}
	sc.Hook(context.Background(), Event{ID: "7", Title: "Fix login", URL: "https://github.com/acme/other/pull/7"}, "acme/other", EventPRMerged)
	sc.Hook(context.Background(), Event{ID: "7", Title: "Fix login", URL: "https://github.com/acme/app/pull/7"}, "acme/app", EventPRMerged)
	sc.Wait()
	h, _ := s.ScheduleHistory("notes", 5)
	if len(h) != 1 || !strings.Contains(h[0].Inputs["event"], "Fix login") || !strings.Contains(ss.calls[0].Prompt, "https://github.com/acme/app/pull/7") || strings.Contains(ss.calls[0].Prompt, "Fix login") {
		t.Fatalf("%+v %+v", h, ss.calls)
	}
}

func TestWhenCronAndWords(t *testing.T) {
	t.Parallel()
	cases := []struct {
		w          When
		cron, text string
	}{
		{When{Kind: "daily", At: "09:30"}, "30 9 * * *", "daily at 09:30"},
		{When{Kind: "weekdays", At: "08:00"}, "0 8 * * 1-5", "weekdays at 08:00"},
		{When{Kind: "weekly", At: "17:00", Day: "fri"}, "0 17 * * 5", "Fridays at 17:00"},
		{When{Kind: "hours", Hours: 4}, "0 */4 * * *", "every 4 hours"},
		{When{Kind: "minutes", Minutes: 1}, "* * * * *", "every minute"},
		{When{Kind: "cron", Cron: "5 1 1 * *"}, "5 1 1 * *", "cron 5 1 1 * *"},
	}
	for _, c := range cases {
		got, err := c.w.Line()
		if err != nil || got != c.cron || Words(got) != c.text {
			t.Errorf("%+v: %q %v %q", c.w, got, err, Words(got))
		}
	}
	if _, err := (When{Kind: "daily", At: "25:00"}).Line(); err == nil {
		t.Error("want a time error")
	}
}

func TestTemplatesAreValidTasks(t *testing.T) {
	t.Parallel()
	if len(Templates) < 7 {
		t.Fatalf("%d templates", len(Templates))
	}
	for _, tp := range Templates {
		sc := tp.Schedule("t")
		if sc.GitHub != nil {
			sc.GitHub.Repo = "acme/app"
		}
		if err := sc.Validate(); err != nil || sc.Task == nil || sc.Task.Template != tp.ID {
			t.Errorf("%s: %v", tp.ID, err)
		}
	}
}

func TestParseWhen(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"daily at 9:00": "0 9 * * *", "weekdays at 7:30": "30 7 * * 1-5", "mon at 9:00": "0 9 * * 1",
		"Fridays 17:00": "0 17 * * 5", "every 4 hours": "0 */4 * * *", "every minute": "* * * * *", "every 15 minutes": "*/15 * * * *"} {
		w, err := ParseWhen(in)
		c, lerr := w.Line()
		if err != nil || lerr != nil || c != want {
			t.Errorf("%q: %q %v %v", in, c, err, lerr)
		}
	}
	if _, err := ParseWhen("sometimes"); err == nil {
		t.Error("want an error")
	}
}

func TestPromptWorkflowIsValid(t *testing.T) {
	t.Parallel()
	w := PromptWorkflow("hi", "/repo", Task{Prompt: "Say hi"})
	if err := w.Validate(); err != nil || w.Steps[0].Kind != KindSession || !w.Steps[0].Wait {
		t.Fatalf("%v %+v", err, w)
	}
}
