package workflow

import (
	"context"
	"strings"
	"testing"
)

func routine(name, cron string) Schedule {
	return Schedule{Name: name, Cron: cron, TZ: "America/Bogota", Task: &Task{Prompt: "Tell what merged", Channel: "discord/1", Bot: "ideas"}}
}

// A routine is due at its own time of day, wherever the daemon is.
func TestRoutineFiresInItsZone(t *testing.T) {
	t.Parallel()
	s := store(t)
	if err := s.SaveTask(routine("digest", "0 9 * * *"), at("2026-11-27 00:00").UTC()); err != nil {
		t.Fatal(err)
	}
	ts, err := s.Tasks()
	if err != nil || len(ts) != 1 || ts[0].Every != "daily at 09:00 (America/Bogota)" || ts[0].Next == nil {
		t.Fatalf("%+v %v", ts, err)
	}
	n := *ts[0].Next
	if h, m, _ := n.Clock(); h != 9 || m != 0 || n.UTC().Hour() != 14 {
		t.Fatalf("next %v", n)
	}
	st := s.state()
	due := ts[0].NextRun(st.Since["digest"])
	if l := s.Due(due.Add(-1)); len(l) != 0 {
		t.Fatalf("due too early: %+v", l)
	}
	if l := s.Due(due); len(l) != 1 {
		t.Fatalf("not due: %+v", l)
	}
	ss := &sessions{}
	sc := &Scheduler{Store: s, Env: ss.env((&fake{}).env())}
	sc.Tick(context.Background(), due)
	sc.Wait()
	if len(ss.calls) != 1 || ss.calls[0].Schedule != "digest" {
		t.Fatalf("%+v", ss.calls)
	}
}

func TestRoutineIsRefused(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change func(*Schedule)
		why    string
	}{
		"too often":             {func(s *Schedule) { s.Cron = "*/5 * * * *" }, "every 15 minutes"},
		"no such zone":          {func(s *Schedule) { s.TZ = "Mars/Base" }, "America/Bogota"},
		"a zone and no time":    {func(s *Schedule) { s.Cron, s.Watch = "", "/tmp/x" }, "with cron"},
		"a bot with no channel": {func(s *Schedule) { s.Task.Channel = "" }, "needs the channel"},
	} {
		s := routine("digest", "0 9 * * *")
		s.Workflow = TaskPrefix + s.Name
		c.change(&s)
		if err := s.Validate(); err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: %v", name, err)
		}
	}
	plain := task("often", "*/5 * * * *")
	plain.Workflow = TaskPrefix + plain.Name
	if err := plain.Validate(); err != nil {
		t.Errorf("a prompt that posts nowhere may run often: %v", err)
	}
	if n := (Schedule{TZ: "Mars/Base", Cron: "0 9 * * *"}).NextRun(at("2026-11-27 00:00")); !n.IsZero() {
		t.Errorf("next in a zone that is not there: %v", n)
	}
}

func TestFailuresInARowAreCounted(t *testing.T) {
	t.Parallel()
	s := store(t)
	if err := s.SaveTask(routine("digest", "0 9 * * *"), at("2026-11-27 00:00")); err != nil {
		t.Fatal(err)
	}
	for i, c := range []struct {
		failed bool
		want   int
	}{{false, 0}, {true, 1}, {true, 2}, {false, 0}, {true, 1}} {
		if n, err := s.Ended("digest", c.failed); err != nil || n != c.want {
			t.Fatalf("%d: %d %v, want %d", i, n, err, c.want)
		}
	}
	if err := s.EnableSchedule("digest", at("2026-11-28 00:00")); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.Ended("digest", true); n != 1 {
		t.Fatalf("turning it on again starts the count over: %d", n)
	}
}

func TestCostAndTriggerInWords(t *testing.T) {
	t.Parallel()
	if Cost(0.001) != "<$0.01" || Cost(1.5) != "$1.50" {
		t.Fatal(Cost(0.001), Cost(1.5))
	}
	for want, s := range map[string]Schedule{
		"daily at 09:00":            {Cron: "0 9 * * *"},
		"when a PR merges in o/r":   {GitHub: &GitHubTrigger{Event: EventPRMerged, Repo: "o/r"}},
		"when /tmp/x changes":       {Watch: "/tmp/x"},
		"on webhook":                {Webhook: true},
		"daily at 09:00 (Asia/Goa)": {Cron: "0 9 * * *", TZ: "Asia/Goa"},
	} {
		if got := s.Words(); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
