package chat

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
)

type fakeFlows struct {
	bots  api.BotList
	l     api.WorkflowList
	sl    api.ScheduleList
	runs  []string
	sets  []string
	tl    api.CronList
	saved []workflow.Schedule
}

func (f *fakeFlows) Workflows(context.Context) (api.WorkflowList, error) { return f.l, nil }

func (f *fakeFlows) Workflow(_ context.Context, name string) (api.WorkflowDetail, error) {
	st := time.Date(2026, 11, 27, 17, 0, 0, 0, time.Local)
	return api.WorkflowDetail{Info: f.l.Workflows[0], History: []workflow.Record{{Workflow: name, Trigger: "schedule", Status: "ok", Started: st, Ended: st.Add(time.Minute),
		Steps: []workflow.StepResult{{ID: "judge", Kind: "agent", Answer: "yes", Why: "patch bump"}, {ID: "stale", Kind: "code", Output: `[{"number":7}]`}}}}}, nil
}

func (f *fakeFlows) RunWorkflow(_ context.Context, name, via string, _ map[string]string) error {
	f.runs = append(f.runs, name+"@"+via)
	return nil
}

func (f *fakeFlows) Schedules(context.Context) (api.ScheduleList, error) { return f.sl, nil }

func (f *fakeFlows) Schedule(_ context.Context, name string) (api.ScheduleDetail, error) {
	return api.ScheduleDetail{Info: f.sl.Schedules[0]}, nil
}

func (f *fakeFlows) SetSchedule(_ context.Context, name string, on bool) (workflow.SchedInfo, error) {
	if on {
		f.sets = append(f.sets, "on "+name)
		f.sl.Schedules[0].Enabled = true
	} else {
		f.sets = append(f.sets, "off "+name)
	}
	return f.sl.Schedules[0], nil
}

func TestWorkflowNoteShowsInChat(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.width, m.height = 160, 48
	m.event(daemon.KindWorkflowNote, "", time.Now(), []byte(`{"workflow":"dependabot-daily","title":"Dependabot: merge? yes","text":"patch bump, CI green"}`))
	if out := screen(m); !strings.Contains(out, "workflow dependabot-daily · Dependabot: merge? yes: patch bump, CI green") {
		t.Fatalf("note not shown:\n%s", out)
	}
}

func TestWorkflowsModal(t *testing.T) {
	t.Parallel()
	w, _ := workflow.Parse([]byte(workflow.Example))
	sch, _ := workflow.ParseSchedule([]byte(workflow.ExampleSchedules["dependabot-daily"]))
	f := &fakeFlows{l: api.WorkflowList{Workflows: []workflow.Info{{Workflow: w, File: "/nowhere/dependabot-daily.json", Schedules: []string{"dependabot-daily"}}}},
		sl: api.ScheduleList{Schedules: []workflow.SchedInfo{{Schedule: sch}}}}
	m := newChatTest(0)
	m.width, m.height = 160, 48
	m.flows = f
	m = cpress(typeIn(m, "/workflows"), ckey("enter"))
	if m.overlay != overlayWorkflows {
		t.Fatal("/workflows must open the modal")
	}
	out := screen(m)
	for _, s := range []string{"Automations", " Workflows ", " Cron ", "dependabot-daily", "4 steps", "schedules dependabot-daily", "run"} {
		if !strings.Contains(out, s) {
			t.Errorf("modal lacks %q:\n%s", s, out)
		}
	}
	m = cpress(m, pressCode('r'))
	if len(f.runs) != 1 || f.runs[0] != "dependabot-daily@tui" {
		t.Fatalf("r runs: %v", f.runs)
	}
	m = cpress(m, ckey("enter"))
	if out = screen(m); m.overlay != overlayInfo || !strings.Contains(out, "judge") || !strings.Contains(out, "patch bump") || !strings.Contains(out, "Steps") || !strings.Contains(out, `stale`) || !strings.Contains(out, `[{"number":7}]`) {
		t.Fatalf("enter shows steps and runs:\n%s", out)
	}
	m = cpress(m, ckey("backspace"))
	m = cpress(m, ckey("tab"))
	if out = screen(m); m.overlay != overlayScheduled || !strings.Contains(out, " Cron ") {
		t.Fatalf("tab opens /cron:\n%s", out)
	}
}

func TestRunCommand(t *testing.T) {
	t.Parallel()
	f := &fakeFlows{}
	m := newChatTest(0)
	m.width, m.height = 160, 48
	m.flows = f
	m = cpress(typeIn(m, "/run greet who=ana"), ckey("enter"))
	if len(f.runs) != 1 || f.runs[0] != "run greet|" {
		t.Fatalf("%v", f.runs)
	}
}

func (f *fakeFlows) AddExamples(context.Context) ([]string, error) {
	f.runs = append(f.runs, "examples")
	return []string{"repo-health"}, nil
}

func TestWorkflowsEmptyAddsExamples(t *testing.T) {
	t.Parallel()
	f := &fakeFlows{l: api.WorkflowList{}}
	m := newChatTest(0)
	m.width, m.height = 160, 48
	m.flows = f
	m = cpress(typeIn(m, "/workflows"), ckey("enter"))
	out := screen(m)
	for _, s := range []string{"Automations", " Workflows ", "no workflows yet", "x: add the examples", "smithy workflow example"} {
		if !strings.Contains(out, s) {
			t.Errorf("empty box lacks %q:\n%s", s, out)
		}
	}
	m = cpress(m, pressCode('x'))
	if len(f.runs) != 1 || f.runs[0] != "examples" {
		t.Fatalf("x adds the examples: %v", f.runs)
	}
}

func TestSkippedWorkflowRunIsNotAFailure(t *testing.T) {
	t.Parallel()
	w, _ := workflow.Parse([]byte(workflow.Example))
	f := &fakeFlows{l: api.WorkflowList{Workflows: []workflow.Info{{Workflow: w, File: "/nowhere/x.json", Last: &workflow.Record{Status: workflow.StatusSkipped}}}}}
	m := newChatTest(0)
	m.width, m.height = 160, 48
	m.flows = f
	m = cpress(typeIn(m, "/workflows"), ckey("enter"))
	out := screen(m)
	if !strings.Contains(out, "last skipped") || strings.Contains(out, m.th.G.Fail+"  dependabot-daily") {
		t.Fatalf("a skipped run reads as a failure:\n%s", out)
	}
}

func TestAutomationsTabsCycleLikeSettings(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	m.width, m.height = 160, 48
	m.flows = &fakeFlows{}
	m = cpress(typeIn(m, "/workflows"), ckey("enter"))
	if out := screen(m); strings.Contains(out, "[workflows]") || !strings.Contains(out, " Workflows   Cron   Templates ") {
		t.Fatalf("the tabs are not a tab bar:\n%s", out)
	}
	if out := screen(m); !blankUnderTabs(t, out, "Workflows   Cron   Templates") {
		t.Fatalf("no blank line under the Automations tabs:\n%s", out)
	}
	m = cpress(m, ckey("tab"))
	m = cpress(m, ckey("tab"))
	if m.overlay != overlayScheduled || !m.schedSt.tmpl {
		t.Fatalf("tab tab must reach Templates: overlay %v tmpl %v", m.overlay, m.schedSt.tmpl)
	}
	m = cpress(m, ckey("tab"))
	if m.overlay != overlayWorkflows {
		t.Fatalf("tab on Templates must wrap to Workflows, got %v", m.overlay)
	}
	m = cpress(m, ckey("shift+tab"))
	if m.overlay != overlayScheduled || !m.schedSt.tmpl {
		t.Fatal("shift+tab on Workflows must open Templates")
	}
	m = cpress(m, ckey("shift+tab"))
	if m.overlay != overlayScheduled || m.schedSt.tmpl {
		t.Fatal("shift+tab on Templates must open Cron")
	}
}
