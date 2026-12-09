package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
)

// listCron is GET /v1/cron: the tasks, the templates and what runs now.
func (sv *Server) listCron(w http.ResponseWriter, r *http.Request) {
	if !sv.workflowsOn(w) {
		return
	}
	sc, ok := sv.scoped(w, r)
	if !ok {
		return
	}
	l, _ := sv.Workflows.Store.Tasks()
	if sc != nil {
		l = slices.DeleteFunc(l, func(t workflow.TaskInfo) bool { return t.Dir != "" && !sc.in(t.Dir) })
	}
	out := CronList{Tasks: l, Templates: workflow.Templates, Running: []string{}}
	run := sv.Workflows.Running()
	for _, t := range l {
		if run[t.Workflow] {
			out.Running = append(out.Running, t.Name)
		}
	}
	sort.Strings(out.Running)
	writeJSON(w, 200, out)
}

// saveCron is PUT /v1/cron/{name}: a task schedule (prompt, agent, model, project and
// one trigger) and its workflow; a new task is on from now.
func (sv *Server) saveCron(w http.ResponseWriter, r *http.Request) {
	if !writeGuard(w, r) || !sv.workflowsOn(w) {
		return
	}
	b, err := readAllCapped(w, r, 32<<10)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be a task up to 32 KiB"})
		return
	}
	name := r.PathValue("name")
	if !strings.Contains(string(b), `"workflow"`) {
		b = []byte(strings.Replace(string(b), "{", `{"workflow":"`+workflow.TaskPrefix+name+`",`, 1))
	}
	sc, err := workflow.ParseSchedule(b)
	switch {
	case err != nil:
	case sc.Name != name:
		err = fmt.Errorf("the body's name is %q, the path's %q", sc.Name, name)
	default:
		if old, _, gerr := sv.Workflows.Store.GetSchedule(name); gerr == nil && old.Task == nil {
			err = fmt.Errorf("schedule %s exists and is not a task", name)
		}
	}
	if err == nil {
		err = sv.Workflows.Store.SaveTask(sc, time.Now())
	}
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	sv.Hub().Publish(TopicWorkflows, map[string]string{"workflow": workflow.TaskPrefix + name})
	in, _ := sv.schedInfo(name)
	writeJSON(w, 200, in)
}

// runCron is POST /v1/cron/{name}/run: run it now, on or paused; 202 while it runs.
func (sv *Server) runCron(w http.ResponseWriter, r *http.Request) {
	name, ok := sv.scheduleWrite(w, r)
	if !ok {
		return
	}
	if err := sv.Workflows.RunTask(sv.lifetime(), name); err != nil {
		writeJSON(w, 409, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 202, map[string]string{"status": "running"})
}

// sessionWait is a waiting session step: it polls session id until its turn ends and returns
// its status and reported cost.
func (sv *Server) sessionWait(ctx context.Context, id string) (string, float64, error) {
	seen := false
	start := time.Now()
	for {
		s, ok := sv.session(id)
		if !ok {
			return StatusFailed, 0, fmt.Errorf("session %s is gone", id)
		}
		working := s.Status == StatusWorking || s.Status == ""
		seen = seen || working
		if !working && (seen || time.Since(start) > 30*time.Second) {
			cost := 0.0
			if s.Usage != nil && s.Usage.CostUSD != nil {
				cost = *s.Usage.CostUSD
			}
			return s.Status, cost, nil
		}
		select {
		case <-ctx.Done():
			return s.Status, 0, fmt.Errorf("session %s still works after the task's time", id)
		case <-time.After(time.Second):
		}
	}
}

// taskNote tells the notification channels a scheduled task's run ended, with its session.
func (sv *Server) taskNote(r workflow.Record) {
	if !strings.HasPrefix(r.Workflow, workflow.TaskPrefix) || r.Schedule == "" || r.Status == workflow.StatusSkipped {
		return
	}
	var parts []string
	for _, s := range r.Steps {
		if s.Kind == workflow.KindSession && s.Output != "" {
			parts = append(parts, "session "+s.Output)
		}
	}
	if r.CostUSD > 0 {
		parts = append(parts, workflow.Cost(r.CostUSD))
	}
	if r.Error != "" {
		parts = append(parts, r.Error)
	}
	_, _ = sv.Append(KindWorkflowNote, "", workflowNote{Workflow: r.Workflow, Title: "Cron " + r.Schedule + ": " + r.Status, Text: strings.Join(parts, " · ")})
}

// scheduleGrace is schedule.grace: minutes a cron run missed while the daemon was down may
// still start late (at least 1: a tick lands a moment after the minute).
func scheduleGrace() time.Duration {
	n, err := strconv.Atoi(config.Get("schedule.grace", "60"))
	if err != nil {
		n = 60
	}
	return time.Duration(max(n, 1)) * time.Minute
}

// runNow is POST /v1/run: a workflow by name, a template's prompt, or a one-off prompt (a new
// session, or a saved prompt workflow run at once with save).
func (sv *Server) runNow(w http.ResponseWriter, r *http.Request) {
	if !writeGuard(w, r) || !sv.workflowsOn(w) {
		return
	}
	var req RunRequest
	if b, err := readAllCapped(w, r, 64<<10); err != nil || json.Unmarshal(b, &req) != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"workflow\": …} or {\"prompt\": …, \"save\": …}"})
		return
	}
	out, code, err := sv.startRun(req)
	if err != nil {
		writeJSON(w, code, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 202, out)
}

func (sv *Server) startRun(req RunRequest) (RunStarted, int, error) {
	st := sv.Workflows.Store
	trigger := cmp.Or(req.Via, "web")
	if req.Workflow != "" && req.Prompt == "" {
		if _, _, err := st.Get(req.Workflow); err == nil {
			if sv.Workflows.Running()[req.Workflow] {
				return RunStarted{}, 409, fmt.Errorf("workflow %s is already running", req.Workflow)
			}
			sv.Workflows.Go(func() {
				_, _ = sv.Workflows.Start(sv.lifetime(), req.Workflow, workflow.Invocation{Trigger: trigger, Inputs: req.Inputs})
			})
			return RunStarted{Workflow: req.Workflow}, 0, nil
		}
		t, ok := workflow.TemplateByID(req.Workflow)
		if !ok {
			return RunStarted{}, 404, fmt.Errorf("no workflow or template named %s", req.Workflow)
		}
		req.Prompt = t.Prompt
	}
	if strings.TrimSpace(req.Prompt) == "" {
		return RunStarted{}, 400, fmt.Errorf("run needs a workflow or a prompt")
	}
	task := workflow.Task{Prompt: req.Prompt, Agent: req.Agent, Model: req.Model, Effort: req.Effort}
	if req.Save == "" {
		s, err := sv.StartSessionEffort(task.Agent, task.Model, task.Effort, req.Dir, task.Prompt, trigger)
		if err != nil {
			return RunStarted{}, 400, err
		}
		return RunStarted{Session: s.ID}, 0, nil
	}
	if _, _, err := st.Get(req.Save); err == nil {
		return RunStarted{}, 409, fmt.Errorf("workflow %s already exists", req.Save)
	}
	if err := st.Save(workflow.PromptWorkflow(req.Save, req.Dir, task)); err != nil {
		return RunStarted{}, 400, err
	}
	sv.Hub().Publish(TopicWorkflows, map[string]string{"workflow": req.Save})
	sv.Workflows.Go(func() {
		_, _ = sv.Workflows.Start(sv.lifetime(), req.Save, workflow.Invocation{Trigger: trigger})
	})
	return RunStarted{Workflow: req.Save}, 0, nil
}
