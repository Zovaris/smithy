package chat

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
)

type apiRun = api.RunRequest

// workflowAPI is the part of the daemon client /workflows and /cron use.
type workflowAPI interface {
	Workflows(ctx context.Context) (api.WorkflowList, error)
	Workflow(ctx context.Context, name string) (api.WorkflowDetail, error)
	RunWorkflow(ctx context.Context, name, via string, inputs map[string]string) error
	AddExamples(ctx context.Context) ([]string, error)
	Schedule(ctx context.Context, name string) (api.ScheduleDetail, error)
	SetSchedule(ctx context.Context, name string, on bool) (workflow.SchedInfo, error)
	Cron(ctx context.Context) (api.CronList, error)
	Bots(ctx context.Context) (api.BotList, error)
	SaveCron(ctx context.Context, sc workflow.Schedule) (workflow.SchedInfo, error)
	RunCron(ctx context.Context, name string) error
	RemoveSchedule(ctx context.Context, name string) error
	Run(ctx context.Context, req api.RunRequest) (api.RunStarted, error)
}

// workflowsView is the open /workflows: the list and the selection (tab goes to /cron).
type workflowsView struct {
	wl   *api.WorkflowList
	name string
	err  string
}

type workflowsMsg struct {
	wl  api.WorkflowList
	err error
}

type workflowDoneMsg struct {
	what, name string
	err        error
}

type workflowDetailMsg struct {
	d   api.WorkflowDetail
	sd  *api.ScheduleDetail
	err error
}

// openWorkflows is /workflows: the list in the shared modal.
func (m chatView) openWorkflows() (tea.Model, tea.Cmd) {
	if m.flows == nil {
		m.system("/workflows needs the daemon")
		return m, nil
	}
	m.overlay, m.flowSt = overlayWorkflows, workflowsView{}
	return m, m.loadWorkflows()
}

// runWorkflowCmd is /run <workflow|template> [k=v]... or /run "<prompt>" [--save <name>]: run it
// now. A prompt opens a session in this project; --save keeps it as a workflow.
func (m chatView) runWorkflowCmd(arg string) (tea.Model, tea.Cmd) {
	f := strings.Fields(arg)
	if m.flows == nil || len(f) == 0 {
		m.system(`usage: /run <workflow|template> [input=value]…  or  /run "<prompt>" [--save <name>]`)
		return m, nil
	}
	if q := strings.TrimSpace(arg); strings.HasPrefix(q, `"`) {
		end := strings.LastIndex(q, `"`)
		if end <= 0 {
			m.system(`usage: /run "<prompt>" [--save <name>]`)
			return m, nil
		}
		req := api.RunRequest{Prompt: q[1:end], Dir: m.dir, Via: "tui"}
		if rest := strings.Fields(q[end+1:]); len(rest) == 2 && rest[0] == "--save" {
			req.Save = rest[1]
		} else if len(rest) > 0 {
			m.system(`usage: /run "<prompt>" [--save <name>]`)
			return m, nil
		}
		c := m.flows
		m.status("running the prompt")
		return m, func() tea.Msg {
			ctx, cancel := daemonCtx()
			defer cancel()
			out, err := c.Run(ctx, req)
			what, name := "saved and started: /workflows shows it", out.Workflow
			if out.Session != "" {
				what, name = "started: /sessions opens it", "session "+out.Session
			}
			return workflowDoneMsg{what: what, name: name, err: err}
		}
	}
	in := map[string]string{}
	for _, kv := range f[1:] {
		if k, v, ok := strings.Cut(kv, "="); ok && k != "" {
			in[k] = v
		}
	}
	api, name, dir := m.flows, f[0], m.dir
	m.status("running " + name)
	return m, func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		out, err := api.Run(ctx, apiRun{Workflow: name, Inputs: in, Dir: dir, Via: "tui"})
		what := "started: /workflows shows it live"
		if out.Session != "" {
			what = "started as session " + out.Session
		}
		return workflowDoneMsg{what: what, name: name, err: err}
	}
}

func (m chatView) loadWorkflows() tea.Cmd {
	api := m.flows
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		wl, err := api.Workflows(m.scopeCtx(ctx))
		return workflowsMsg{wl: wl, err: err}
	}
}

func (m chatView) workflowsLoaded(msg workflowsMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.flowSt.err = msg.err.Error()
		return m, nil
	}
	m.flowSt.wl, m.flowSt.err = &msg.wl, ""
	if m.flowSel() < 0 {
		m.flowSt.name = ""
		if n := m.flowNames(); len(n) > 0 {
			m.flowSt.name = n[0]
		}
	}
	return m, nil
}

func (m chatView) flowNames() []string {
	var out []string
	if m.flowSt.wl != nil {
		for _, w := range m.flowSt.wl.Workflows {
			out = append(out, w.Name)
		}
	}
	return out
}

func (m chatView) flowSel() int {
	for i, n := range m.flowNames() {
		if n == m.flowSt.name {
			return i
		}
	}
	return -1
}

func (m chatView) flowRunning(name string) bool {
	if m.flowSt.wl == nil {
		return false
	}
	for _, n := range m.flowSt.wl.Running {
		if n == name {
			return true
		}
	}
	return false
}

func (m chatView) workflowsBox(screen []string, w, h int) []string {
	t := m.th
	bw, bh := m.boxSize(w, h)
	st := m.flowSt
	title := "Automations · " + m.scopeTag()
	var items []boxItem
	switch {
	case st.err != "":
		items = append(items, boxItem{glyph: t.G.Off, color: t.Err, label: st.err, static: true})
	case st.wl == nil:
		items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: "reading the workflows…", static: true})
	case len(m.flowNames()) == 0:
		items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: "no workflows yet", hint: "x: add the examples " + t.G.Dot + " smithy workflow example", static: true})
	default:
		for _, in := range st.wl.Workflows {
			g, col, key := t.G.Off, t.Muted, ""
			switch {
			case m.flowRunning(in.Name):
				g, col, key = t.G.Half, t.Info, "running"
			case in.Err != "":
				g, col, key = t.G.Fail, t.Err, "error"
			case in.Last != nil && in.Last.Status == workflow.StatusOK:
				g, col = t.G.Pass, t.Ok
			case in.Last != nil && in.Last.Status == workflow.StatusSkipped:
				g, col = t.G.Dot, t.Muted
			case in.Last != nil:
				g, col = t.G.Fail, t.Warn
			}
			hint := []string{fmt.Sprintf("%d step%s", len(in.Steps), plural(len(in.Steps)))}
			if len(in.Schedules) > 0 {
				hint = append(hint, "schedules "+strings.Join(in.Schedules, ", "))
			}
			if in.Last != nil {
				hint = append(hint, "last "+in.Last.Status)
			}
			items = append(items, boxItem{glyph: g, color: col, label: in.Name, hint: strings.Join(hint, " "+t.G.Dot+" "), key: key})
		}
	}
	sel := max(m.flowSel(), 0)
	foot := "  " + keyHints(t, "↑↓", "move", "r", "run", "enter", "steps · live · history", "e", "edit", "tab", "next tab", "esc", "close")
	return m.overBox(screen, m.autoTabs(m.floatBox(bw, bh, "", title, items, sel, foot), autoWorkflows, bw), w)
}

func (m chatView) workflowsKey(k string) (tea.Model, tea.Cmd) {
	names := m.flowNames()
	cur := m.flowSel()
	api := m.flows
	switch k {
	case "esc", "q":
		m.overlay = overlayNone
		return m, nil
	case "tab":
		return m.openScheduled()
	case "shift+tab":
		mm, cmd := m.openScheduled()
		if v, ok := mm.(chatView); ok {
			v.schedSt.tmpl = true
			return v, cmd
		}
		return mm, cmd
	case "up", "k":
		if cur > 0 {
			m.flowSt.name = names[cur-1]
		}
		return m, nil
	case "down", "j":
		if cur+1 < len(names) {
			m.flowSt.name = names[cur+1]
		}
		return m, nil
	case "x":
		if len(names) > 0 {
			return m, nil
		}
		m.status("adding the example workflows")
		return m, func() tea.Msg {
			ctx, cancel := daemonCtx()
			defer cancel()
			added, err := api.AddExamples(ctx)
			return workflowDoneMsg{what: "added", name: strings.Join(added, ", "), err: err}
		}
	}
	if cur < 0 {
		return m, nil
	}
	name := names[cur]
	in := m.flowSt.wl.Workflows[cur]
	switch k {
	case "r":
		if len(in.Inputs) > 0 {
			m.overlay = overlayNone
			m.input.SetValue("/run " + name + " " + inputsLine(in.Inputs))
			m.input.CursorEnd()
			m.status("set the inputs, then enter")
			return m, nil
		}
		m.status("running " + name)
		return m, func() tea.Msg {
			ctx, cancel := daemonCtx()
			defer cancel()
			return workflowDoneMsg{what: "started", name: name, err: api.RunWorkflow(ctx, name, "tui", nil)}
		}
	case "enter":
		return m, func() tea.Msg {
			ctx, cancel := daemonCtx()
			defer cancel()
			d, err := api.Workflow(ctx, name)
			return workflowDetailMsg{d: d, err: err}
		}
	case "e":
		if _, err := os.Stat(in.File); err != nil {
			m.status("the file is on the daemon's machine: " + in.File)
			return m, nil
		}
		open := m.opener
		if open == nil {
			open = kit.OpenURL
		}
		m.status("opening " + in.File + " (a change turns off its schedules until enabled again)")
		f := in.File
		return m, func() tea.Msg {
			if err := open(f); err != nil {
				return sessionErrMsg{what: "open the workflow file", err: err}
			}
			return nil
		}
	}
	return m, nil
}

func inputsLine(in map[string]string) string {
	var parts []string
	for _, k := range sortedNames(in) {
		parts = append(parts, k+"="+in[k])
	}
	return strings.Join(parts, " ")
}

func sortedNames(m map[string]string) []string {
	var k []string
	for x := range m {
		k = append(k, x)
	}
	for i := 1; i < len(k); i++ {
		for j := i; j > 0 && k[j] < k[j-1]; j-- {
			k[j], k[j-1] = k[j-1], k[j]
		}
	}
	return k
}

func (m chatView) workflowDone(msg workflowDoneMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.status(msg.name + ": " + msg.err.Error())
		return m, nil
	}
	m.status(msg.name + " " + msg.what)
	if m.overlay == overlayWorkflows {
		return m, m.loadWorkflows()
	}
	if m.overlay == overlayScheduled {
		return m, m.loadCron()
	}
	if m.overlay == overlayBots {
		return m, m.loadBots()
	}
	return m, nil
}

// workflowDetail shows a workflow's live run, steps and runs, or a schedule's runs; esc goes back.
func (m chatView) workflowDetail(msg workflowDetailMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.status(msg.err.Error())
		return m, nil
	}
	var lines []string
	var title string
	var hist []workflow.Record
	if sd := msg.sd; sd != nil {
		title = sd.Info.Name + " · " + sd.Info.Trigger() + " → " + sd.Info.Workflow
		if sd.Info.Task != nil {
			title = sd.Info.Name + " · " + sd.Info.Words()
		}
		lines = append(lines, "-> "+sd.Info.File)
		if sd.Hook != "" {
			lines = append(lines, "webhook\tPOST /v1/hooks/schedules/"+sd.Info.Name+" (smithy cron hook "+sd.Info.Name+")")
		}
		hist = sd.History
	} else {
		d := msg.d
		title = d.Info.Name
		lines = append(lines, "-> "+d.Info.File)
		for _, k := range sortedNames(d.Info.Inputs) {
			lines = append(lines, "input "+k+"\tdefault "+d.Info.Inputs[k])
		}
		if d.Live != nil {
			lines = append(lines, "#RUNNING NOW")
			lines = append(lines, resultLines(d.Live.Steps, "")...)
		}
		lines = append(lines, "#STEPS")
		lines = append(lines, stepLines(d.Info.Steps, "")...)
		hist = d.History
	}
	lines = append(lines, "#RUNS")
	if len(hist) == 0 {
		lines = append(lines, "no runs yet")
	}
	for _, r := range hist {
		trig := r.Trigger
		if r.Schedule != "" {
			trig += ":" + r.Schedule
		}
		head := fmt.Sprintf("%s %s %s\t%s", r.Started.Local().Format("Jan 2 15:04"), r.Status, trig, r.Ended.Sub(r.Started).Round(time.Second))
		if r.CostUSD > 0 {
			head += " · " + workflow.Cost(r.CostUSD)
		}
		if r.Error != "" {
			head += " · " + r.Error
		}
		lines = append(lines, head)
		lines = append(lines, resultLines(r.Steps, "  ")...)
	}
	m.info = infoPanel{title: title, lines: lines, scroll: true}
	back := overlayWorkflows
	if m.overlay == overlayBots {
		back = overlayBots
	}
	if m.overlay == overlayScheduled {
		back = overlayScheduled
	}
	m.overlay, m.infoBack = overlayInfo, back
	return m, nil
}

func stepLines(steps []workflow.Step, indent string) []string {
	var out []string
	for i, s := range steps {
		out = append(out, fmt.Sprintf("%s%d. %s %s\t%s", indent, i+1, s.Kind, s.ID, s.Summary()))
		out = append(out, stepLines(s.Do, indent+"   ")...)
	}
	return out
}

func resultLines(rs []workflow.StepResult, indent string) []string {
	var out []string
	for _, s := range rs {
		out = append(out, fmt.Sprintf("%s%s %s\t%s", indent, s.ID, s.Status, s.Line()))
		out = append(out, resultLines(s.Steps, indent+"  ")...)
	}
	return out
}
