package chat

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
)

func (f *fakeFlows) Cron(context.Context) (api.CronList, error) { return f.tl, nil }

func (f *fakeFlows) SaveCron(_ context.Context, sc workflow.Schedule) (workflow.SchedInfo, error) {
	f.saved = append(f.saved, sc)
	return workflow.SchedInfo{Schedule: sc, Enabled: true}, nil
}

func (f *fakeFlows) RunCron(_ context.Context, name string) error {
	f.runs = append(f.runs, "task "+name)
	return nil
}

func (f *fakeFlows) Run(_ context.Context, req api.RunRequest) (api.RunStarted, error) {
	f.runs = append(f.runs, "run "+req.Workflow+req.Prompt+"|"+req.Save)
	if req.Save != "" || req.Prompt == "" {
		return api.RunStarted{Workflow: req.Workflow + req.Save}, nil
	}
	return api.RunStarted{Session: "s-1"}, nil
}

func (f *fakeFlows) RemoveSchedule(_ context.Context, name string) error {
	f.sets = append(f.sets, "rm "+name)
	return nil
}

func scheduledFake() *fakeFlows {
	next := time.Date(2026, 12, 3, 8, 30, 0, 0, time.Local)
	brief := workflow.TaskInfo{SchedInfo: workflow.SchedInfo{Schedule: workflow.Schedule{Name: "brief", Workflow: "task-brief", Cron: "30 8 * * 1-5",
		Task: &workflow.Task{Prompt: "Brief me", Template: "briefing"}}, Enabled: true, Next: &next,
		Last: &workflow.Record{Status: "ok", CostUSD: 0.04}}, Every: "weekdays at 08:30"}
	health := workflow.TaskInfo{SchedInfo: workflow.SchedInfo{Schedule: workflow.Schedule{Name: "health", Workflow: "task-health", Cron: "0 */6 * * *",
		Task: &workflow.Task{Prompt: "Check"}}}, Every: "every 6 hours"}
	return &fakeFlows{tl: api.CronList{Tasks: []workflow.TaskInfo{brief, health}, Templates: workflow.Templates, Running: []string{}},
		sl: api.ScheduleList{Schedules: []workflow.SchedInfo{brief.SchedInfo}}}
}

func TestScheduledPanelListsRunsAndPauses(t *testing.T) {
	t.Parallel()
	f := scheduledFake()
	m := newChatTest(0)
	m.width, m.height = 160, 48
	m.flows = f
	m = cpress(typeIn(m, "/cron"), ckey("enter"))
	if m.overlay != overlayScheduled {
		t.Fatal("/scheduled must open the panel")
	}
	out := screen(m)
	for _, s := range []string{"Automations", " Workflows ", " Cron ", " Templates ", "brief", "weekdays at 08:30", "$0.04", "health", "paused"} {
		if !strings.Contains(out, s) {
			t.Errorf("panel lacks %q:\n%s", s, out)
		}
	}
	m = cpress(m, pressCode('r'))
	m = cpress(m, pressCode('p'))
	if strings.Join(f.runs, ",") != "task brief" || strings.Join(f.sets, ",") != "off brief" {
		t.Fatalf("runs=%v sets=%v", f.runs, f.sets)
	}
	m = cpress(m, ckey("/"))
	m = typeIn(m, "heal")
	if out = screen(m); strings.Contains(out, "weekdays at 08:30") || !strings.Contains(out, "every 6 hours") {
		t.Fatalf("search:\n%s", out)
	}
}

func TestScheduledTemplateToTask(t *testing.T) {
	t.Parallel()
	f := scheduledFake()
	m := newChatTest(0)
	m.width, m.height = 160, 48
	m.flows = f
	m = cpress(typeIn(m, "/cron"), ckey("enter"))
	m = cpress(m, ckey("tab"))
	out := screen(m)
	for _, s := range []string{" Templates ", "Briefing", "Release notes drafter", "when a PR merges"} {
		if !strings.Contains(out, s) {
			t.Errorf("templates lack %q:\n%s", s, out)
		}
	}
	m = cpress(m, ckey("enter"))
	if out = screen(m); !strings.Contains(out, "New cron prompt") || !strings.Contains(out, "weekdays") || !strings.Contains(out, "08:30") {
		t.Fatalf("form:\n%s", out)
	}
	m = cpress(m, ckey("ctrl+s"))
	if len(f.saved) != 1 {
		t.Fatalf("saved %+v", f.saved)
	}
	s := f.saved[0]
	if s.Name != "briefing" || s.Cron != "30 8 * * 1-5" || s.Task == nil || s.Task.Template != "briefing" || !strings.Contains(s.Task.Prompt, "briefing") {
		t.Fatalf("%+v %+v", s, s.Task)
	}
}

func TestRunPromptAndTemplate(t *testing.T) {
	t.Parallel()
	f := scheduledFake()
	m := newChatTest(0)
	m.width, m.height = 160, 48
	m.flows = f
	m = cpress(typeIn(m, `/run "Sum up my PRs" --save pr-sum`), ckey("enter"))
	m = cpress(typeIn(m, `/run "Say hi"`), ckey("enter"))
	m = cpress(typeIn(m, "/cron"), ckey("enter"))
	m = cpress(m, ckey("tab"))
	m = cpress(m, pressCode('r'))
	if strings.Join(f.runs, ",") != "run Sum up my PRs|pr-sum,run Say hi|,run briefing|" {
		t.Fatalf("%q", f.runs)
	}
}
