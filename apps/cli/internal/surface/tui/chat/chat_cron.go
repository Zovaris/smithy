package chat

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
)

// scheduledView is the open /cron: your entries (a prompt or a workflow on a trigger) or the
// template gallery, a search, a filter,
// a sort, and the new-task form when open.
type scheduledView struct {
	tmpl      bool
	l         *api.CronList
	sel       int
	query     string
	searching bool
	filter    int
	order     int
	form      *taskForm
	err       string
}

var (
	schedFilters = []string{"all", "on", "paused", "failed"}
	schedOrders  = []string{"name", "next run", "last run"}
	whenKinds    = []string{"daily", "weekdays", "weekly", "hours", "minutes", "cron", "pr merged"}
	weekDays     = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}
	effortOpts   = []string{"", "low", "medium", "high"}
)

type scheduledMsg struct {
	l   api.CronList
	err error
}

// openScheduled is /cron.
func (m chatView) openScheduled() (tea.Model, tea.Cmd) {
	if m.flows == nil {
		m.system("/cron needs the daemon")
		return m, nil
	}
	m.overlay, m.schedSt = overlayScheduled, scheduledView{}
	return m, m.loadCron()
}

func (m chatView) loadCron() tea.Cmd {
	api := m.flows
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		l, err := api.Cron(m.scopeCtx(ctx))
		return scheduledMsg{l: l, err: err}
	}
}

func (m chatView) scheduledLoaded(msg scheduledMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.schedSt.err = msg.err.Error()
		return m, nil
	}
	m.schedSt.l, m.schedSt.err = &msg.l, ""
	return m, nil
}

func (m chatView) taskRunning(name string) bool {
	if m.schedSt.l == nil {
		return false
	}
	for _, n := range m.schedSt.l.Running {
		if n == name {
			return true
		}
	}
	return false
}

// tasks are your tasks after the search, the filter and the sort.
func (m chatView) tasks() []workflow.TaskInfo {
	st := m.schedSt
	if st.l == nil {
		return nil
	}
	q := strings.ToLower(st.query)
	var out []workflow.TaskInfo
	for _, t := range st.l.Tasks {
		if q != "" && !strings.Contains(strings.ToLower(t.Name+" "+entryWhat(t.Schedule)+" "+t.Every), q) {
			continue
		}
		failed := t.Last != nil && t.Last.Status != workflow.StatusOK
		if (st.filter == 1 && !t.Enabled) || (st.filter == 2 && t.Enabled) || (st.filter == 3 && !failed) {
			continue
		}
		out = append(out, t)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch st.order {
		case 1:
			if (a.Next == nil) != (b.Next == nil) {
				return a.Next != nil
			}
			if a.Next != nil && !a.Next.Equal(*b.Next) {
				return a.Next.Before(*b.Next)
			}
		case 2:
			if (a.Last == nil) != (b.Last == nil) {
				return a.Last != nil
			}
			if a.Last != nil && !a.Last.Started.Equal(b.Last.Started) {
				return a.Last.Started.After(b.Last.Started)
			}
		}
		return a.Name < b.Name
	})
	return out
}

func (m chatView) templates() []workflow.Template {
	if m.schedSt.l == nil {
		return nil
	}
	q := strings.ToLower(m.schedSt.query)
	var out []workflow.Template
	for _, t := range m.schedSt.l.Templates {
		if q == "" || strings.Contains(strings.ToLower(t.Title+" "+t.Description), q) {
			out = append(out, t)
		}
	}
	return out
}

// entryWhat is what a cron entry runs: its prompt, or → its workflow.
func entryWhat(s workflow.Schedule) string {
	if s.Task != nil {
		return s.Task.Prompt
	}
	return "→ " + s.Workflow
}

func templateWords(t workflow.Template) string {
	if t.Event != "" {
		return "when a PR merges"
	}
	c, _ := t.When.Line()
	return workflow.Words(c)
}

func (m chatView) scheduledBox(screen []string, w, h int) []string {
	if m.schedSt.form != nil {
		return m.taskFormBox(screen, w, h)
	}
	t := m.th
	bw, bh := m.boxSize(w, h)
	st := m.schedSt
	title := "Automations · " + m.scopeTag()
	if !st.tmpl {
		title += " " + t.G.Dot + " " + schedFilters[st.filter] + " by " + schedOrders[st.order]
	}
	var items []boxItem
	switch {
	case st.err != "":
		items = append(items, boxItem{glyph: t.G.Off, color: t.Err, label: st.err, static: true})
	case st.l == nil:
		items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: "reading the cron entries…", static: true})
	case st.tmpl:
		for _, tp := range m.templates() {
			items = append(items, boxItem{glyph: t.G.Dot, color: t.Info, label: tp.Title, hint: templateWords(tp) + " " + t.G.Dot + " " + tp.Description})
		}
	case len(m.tasks()) == 0:
		items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: "nothing on cron yet", hint: "n: a new prompt on a schedule " + t.G.Dot + ` smithy cron add nightly --workflow repo-health --when "weekdays at 9:00"`, static: true})
	default:
		for _, in := range m.tasks() {
			g, col, key := t.G.Off, t.Muted, "paused"
			switch {
			case m.taskRunning(in.Name):
				g, col, key = t.G.Half, t.Info, "running"
			case in.Err != "":
				g, col, key = t.G.Fail, t.Err, "error"
			case in.Changed:
				g, col, key = t.G.Wait, t.Warn, "changed"
			case in.Enabled:
				g, col, key = t.G.On, t.Ok, "on"
			}
			hint := []string{in.Every}
			if in.Task == nil {
				hint = append(hint, "→ "+in.Workflow)
			}
			if in.Next != nil && in.Enabled {
				hint = append(hint, "next "+in.Next.Local().Format("Mon 15:04"))
			}
			if l := in.Last; l != nil {
				s := "last " + l.Status
				if l.CostUSD > 0 {
					s += " " + workflow.Cost(l.CostUSD)
				}
				hint = append(hint, s)
			}
			items = append(items, boxItem{glyph: g, color: col, label: in.Name, hint: strings.Join(hint, " "+t.G.Dot+" "), key: key})
		}
	}
	foot := "  " + keyHints(t, "r", "run now", "p", "pause", "enter", "runs", "n", "new", "e", "edit", "D", "delete", "/", "search", "f", "filter", "s", "sort", "tab", "next tab")
	if st.tmpl {
		foot = "  " + keyHints(t, "↑↓", "move", "enter", "use", "r", "run once", "/", "search", "tab", "next tab", "esc", "close")
	}
	q := ""
	if st.searching || st.query != "" {
		q = "/" + st.query
	}
	cur := autoCron
	if st.tmpl {
		cur = autoTemplates
	}
	return m.overBox(screen, m.autoTabs(m.floatBox(bw, bh, q, title, items, st.sel, foot), cur, bw), w)
}

// The Automations box's tabs: tab and shift+tab walk them in this order.
const (
	autoWorkflows = "Workflows"
	autoCron      = "Cron"
	autoTemplates = "Templates"
)

// autoTabs puts the Automations tab bar on the blank row under the box's search line, a blank row
// under it, as /config.
func (m chatView) autoTabs(box []string, cur string, bw int) []string {
	if len(box) > 2 {
		box[2] = fill(on(m.th.Raised), bw, m.tabBar([]string{autoWorkflows, autoCron, autoTemplates}, cur, bw))
		box = slices.Insert(box, 3, fill(on(m.th.Raised), bw, ""))
	}
	return box
}

func (m chatView) scheduledKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.schedSt.form != nil {
		return m.taskFormKey(msg)
	}
	k := msg.String()
	st := &m.schedSt
	if st.searching {
		switch k {
		case "esc", "enter":
			st.searching = false
		case "backspace":
			if r := []rune(st.query); len(r) > 0 {
				st.query = string(r[:len(r)-1])
			}
		default:
			if msg.Text != "" {
				st.query += msg.Text
			}
		}
		st.sel = 0
		return m, nil
	}
	n := len(m.tasks())
	if st.tmpl {
		n = len(m.templates())
	}
	switch k {
	case "esc", "q":
		if st.query != "" {
			st.query, st.sel = "", 0
			return m, nil
		}
		m.overlay = overlayNone
		return m, nil
	case "tab", "shift+tab":
		if (k == "tab") == st.tmpl {
			return m.openWorkflows()
		}
		st.tmpl, st.sel = !st.tmpl, 0
		return m, nil
	case "/":
		st.searching = true
		return m, nil
	case "up", "k":
		if st.sel > 0 {
			st.sel--
		}
		return m, nil
	case "down", "j":
		if st.sel+1 < n {
			st.sel++
		}
		return m, nil
	case "n":
		st.form = newTaskForm(workflow.Template{When: workflow.When{Kind: "daily", At: "09:00"}}, m.dir)
		return m, nil
	}
	if st.tmpl {
		if st.sel >= n {
			return m, nil
		}
		tp := m.templates()[st.sel]
		switch k {
		case "enter":
			st.form = newTaskForm(tp, m.dir)
		case "r":
			c, dir := m.flows, m.dir
			m.status("running " + tp.Title + " once")
			return m, func() tea.Msg {
				ctx, cancel := daemonCtx()
				defer cancel()
				out, err := c.Run(ctx, apiRun{Workflow: tp.ID, Dir: dir, Via: "tui"})
				return workflowDoneMsg{what: "started as session " + out.Session, name: tp.Title, err: err}
			}
		}
		return m, nil
	}
	if !st.tmpl && k == "f" {
		st.filter, st.sel = (st.filter+1)%len(schedFilters), 0
		return m, nil
	}
	if !st.tmpl && k == "s" {
		st.order = (st.order + 1) % len(schedOrders)
		return m, nil
	}
	if st.sel >= n {
		return m, nil
	}
	in := m.tasks()[st.sel]
	name, api := in.Name, m.flows
	switch k {
	case "r":
		m.status("running " + name)
		return m, func() tea.Msg {
			ctx, cancel := daemonCtx()
			defer cancel()
			return workflowDoneMsg{what: "started: its session opens now", name: name, err: api.RunCron(ctx, name)}
		}
	case "p", "space":
		on := !in.Enabled
		return m, func() tea.Msg {
			ctx, cancel := daemonCtx()
			defer cancel()
			_, err := api.SetSchedule(ctx, name, on)
			return workflowDoneMsg{what: map[bool]string{true: "resumed", false: "paused"}[on], name: name, err: err}
		}
	case "e":
		if in.Task == nil {
			m.status(name + " runs workflow " + in.Workflow + ": edit it from /workflows")
			return m, nil
		}
		st.form = editTaskForm(in.Schedule)
		return m, nil
	case "D":
		return m, func() tea.Msg {
			ctx, cancel := daemonCtx()
			defer cancel()
			return workflowDoneMsg{what: "deleted", name: name, err: api.RemoveSchedule(ctx, name)}
		}
	case "enter":
		return m, func() tea.Msg {
			ctx, cancel := daemonCtx()
			defer cancel()
			d, err := api.Schedule(ctx, name)
			return workflowDetailMsg{sd: &d, err: err}
		}
	}
	return m, nil
}

// taskForm is the new or edited task: one row per field, typed into or cycled with ←→.
type taskForm struct {
	edit     bool
	template string
	was      workflow.Schedule // the one being edited: what the form does not show is kept
	fields   []formField
	sel      int
	err      string
}

type formField struct {
	key, label, value string
	opts              []string
}

func newTaskForm(tp workflow.Template, dir string) *taskForm {
	kind, at, day, n := tp.When.Kind, tp.When.At, tp.When.Day, ""
	switch {
	case tp.Event != "":
		kind = "pr merged"
	case kind == "hours":
		n = strconv.Itoa(tp.When.Hours)
	case kind == "minutes":
		n = strconv.Itoa(tp.When.Minutes)
	}
	return &taskForm{template: tp.ID, fields: []formField{
		{key: "name", label: "Name", value: tp.ID},
		{key: "prompt", label: "Prompt", value: tp.Prompt},
		{key: "agent", label: "Agent"},
		{key: "model", label: "Model"},
		{key: "effort", label: "Effort", opts: effortOpts},
		{key: "dir", label: "Project", value: dir},
		{key: "when", label: "When", value: kind, opts: whenKinds},
		{key: "at", label: "At", value: at},
		{key: "day", label: "Day", value: or(day, "mon"), opts: weekDays},
		{key: "n", label: "Every", value: n},
		{key: "cron", label: "Cron", value: tp.When.Cron},
		{key: "repo", label: "Repo"},
	}}
}

func or(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func editTaskForm(s workflow.Schedule) *taskForm {
	f := newTaskForm(workflow.Template{ID: s.Name, Prompt: s.Task.Prompt, When: workflow.When{Kind: "cron", Cron: s.Cron}}, s.Dir)
	f.edit, f.template, f.was = true, s.Task.Template, s
	f.set("agent", s.Task.Agent)
	f.set("model", s.Task.Model)
	f.set("effort", s.Task.Effort)
	if g := s.GitHub; g != nil && g.Event == workflow.EventPRMerged {
		f.set("when", "pr merged")
		f.set("repo", g.Repo)
	}
	return f
}

func (f *taskForm) get(k string) string {
	for _, x := range f.fields {
		if x.key == k {
			return x.value
		}
	}
	return ""
}

func (f *taskForm) set(k, v string) {
	for i := range f.fields {
		if f.fields[i].key == k {
			f.fields[i].value = v
		}
	}
}

// shown are the rows the chosen When uses.
func (f *taskForm) shown() []int {
	need := map[string][]string{"daily": {"at"}, "weekdays": {"at"}, "weekly": {"at", "day"}, "hours": {"n"}, "minutes": {"n"}, "cron": {"cron"}, "pr merged": {"repo"}}[f.get("when")]
	var out []int
	for i, x := range f.fields {
		switch x.key {
		case "at", "day", "n", "cron", "repo":
			ok := false
			for _, k := range need {
				ok = ok || k == x.key
			}
			if !ok {
				continue
			}
		}
		out = append(out, i)
	}
	return out
}

// schedule is the form as a task schedule.
func (f *taskForm) schedule() (workflow.Schedule, error) {
	s := workflow.Schedule{Name: strings.TrimSpace(f.get("name")), Dir: strings.TrimSpace(f.get("dir")),
		Task: &workflow.Task{Prompt: strings.TrimSpace(f.get("prompt")), Agent: strings.TrimSpace(f.get("agent")),
			Model: strings.TrimSpace(f.get("model")), Effort: f.get("effort"), Template: f.template}}
	if f.was.Task != nil {
		s.Task.Channel, s.Task.Bot = f.was.Task.Channel, f.was.Task.Bot
	}
	s.Workflow = workflow.TaskPrefix + s.Name
	if f.get("when") == "pr merged" {
		s.GitHub = &workflow.GitHubTrigger{Event: workflow.EventPRMerged, Repo: strings.TrimSpace(f.get("repo"))}
		return s, s.Validate()
	}
	n, _ := strconv.Atoi(strings.TrimSpace(f.get("n")))
	c, err := workflow.When{Kind: f.get("when"), At: strings.TrimSpace(f.get("at")), Day: f.get("day"), Hours: n, Minutes: n, Cron: f.get("cron")}.Line()
	if err != nil {
		return s, err
	}
	s.Cron, s.TZ = c, f.was.TZ
	return s, s.Validate()
}

func (m chatView) taskFormBox(screen []string, w, h int) []string {
	t := m.th
	bw, bh := m.boxSize(w, h)
	f := m.schedSt.form
	title := "New cron prompt"
	if f.edit {
		title = "Edit " + f.get("name")
	}
	var items []boxItem
	sel := 0
	for j, i := range f.shown() {
		x := f.fields[i]
		v := x.value
		if x.opts != nil {
			v = "‹ " + or(v, "default") + " ›"
		} else if i == f.sel {
			v += "▏"
		}
		if i == f.sel {
			sel = j
		}
		if r := []rune(v); len(r) > bw-24 && bw > 40 {
			v = "…" + string(r[len(r)-(bw-25):])
		}
		items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: x.label, hint: v})
	}
	if s, err := f.schedule(); err == nil {
		items = append(items, boxItem{glyph: t.G.On, color: t.Ok, label: "runs " + s.Words(), static: true})
	} else {
		items = append(items, boxItem{glyph: t.G.Off, color: t.Warn, label: err.Error(), static: true})
	}
	if f.err != "" {
		items = append(items, boxItem{glyph: t.G.Fail, color: t.Err, label: f.err, static: true})
	}
	foot := "  " + keyHints(t, "↑↓", "field", "type", "edit", "←→", "choose", "ctrl+s", "save", "esc", "back")
	return m.overBox(screen, m.floatBox(bw, bh, "", title, items, sel, foot), w)
}

func (m chatView) taskFormKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	f := m.schedSt.form
	k := msg.String()
	shown := f.shown()
	pos := 0
	for j, i := range shown {
		if i == f.sel {
			pos = j
		}
	}
	x := &f.fields[f.sel]
	switch k {
	case "esc":
		m.schedSt.form = nil
		return m, nil
	case "up", "shift+tab":
		f.sel = shown[max(pos-1, 0)]
		return m, nil
	case "down", "tab", "enter":
		f.sel = shown[min(pos+1, len(shown)-1)]
		return m, nil
	case "left", "right":
		if x.opts != nil {
			d := 1
			if k == "left" {
				d = len(x.opts) - 1
			}
			cur := 0
			for i, o := range x.opts {
				if o == x.value {
					cur = i
				}
			}
			x.value = x.opts[(cur+d)%len(x.opts)]
		}
		return m, nil
	case "backspace":
		if r := []rune(x.value); x.opts == nil && len(r) > 0 {
			x.value = string(r[:len(r)-1])
		}
		return m, nil
	case "ctrl+u":
		if x.opts == nil {
			x.value = ""
		}
		return m, nil
	case "ctrl+s":
		s, err := f.schedule()
		if err != nil {
			f.err = err.Error()
			return m, nil
		}
		api := m.flows
		m.schedSt.form = nil
		return m, func() tea.Msg {
			ctx, cancel := daemonCtx()
			defer cancel()
			_, err := api.SaveCron(ctx, s)
			return workflowDoneMsg{what: "saved: runs " + s.Words(), name: s.Name, err: err}
		}
	}
	if x.opts == nil && msg.Text != "" {
		x.value += msg.Text
	}
	return m, nil
}
