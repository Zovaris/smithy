package chat

import (
	"context"
	"fmt"
	"image/color"
	"path"
	"regexp"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/charmbracelet/x/ansi"
)

// plansAPI is the daemon's plans: GET /v1/plans, one plan, and one of its files.
type plansAPI interface {
	Plans(ctx context.Context) (api.PlanList, error)
	Plan(ctx context.Context, repo, plan string) (api.Plan, error)
	PlanFile(ctx context.Context, repo, plan, file string) (api.PlanFile, error)
}

// planMarkdown draws a plan file; tests swap it for a stand-in.
var planMarkdown = kit.Markdown

// plansPanel is /plans, read-only: the list, the open plan, and the open file drawn as markdown.
// Each level keeps its own selection; esc goes back one level.
type plansPanel struct {
	list   *api.PlanList
	plan   *api.Plan
	file   *api.PlanFile
	lines  []string // the open file, drawn
	err    string
	sel    int // the selected plan
	row    int // the selected row of the open plan: 0 is its spec, then its tasks
	scroll int // the open file's first shown line
	seq    int
}

type plansMsg struct {
	seq int
	l   api.PlanList
	err error
}

type planMsg struct {
	seq int
	p   api.Plan
	err error
}

type planFileMsg struct {
	seq   int
	f     api.PlanFile
	lines []string
	err   error
}

// openPlans is /plans: every plan in the plans folder, then a plan's spec and tasks, then a file.
func (m chatView) openPlans() (chatView, tea.Cmd) {
	if _, ok := m.cfg.(plansAPI); !ok {
		m.system("/plans needs a daemon this chat can reach")
		return m, nil
	}
	m.plans = plansPanel{seq: m.plans.seq + 1, sel: m.plans.sel}
	m.overlay = overlayPlans
	return m, m.loadPlans()
}

func (m chatView) loadPlans() tea.Cmd {
	a, _ := m.cfg.(plansAPI)
	seq := m.plans.seq
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		l, err := a.Plans(m.scopeCtx(ctx))
		return plansMsg{seq: seq, l: l, err: err}
	}
}

func (m chatView) loadPlan(repo, name string) tea.Cmd {
	a, _ := m.cfg.(plansAPI)
	seq := m.plans.seq
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		p, err := a.Plan(ctx, repo, name)
		return planMsg{seq: seq, p: p, err: err}
	}
}

// loadPlanFile reads a file and draws it off the UI loop, at the box's text width.
func (m chatView) loadPlanFile(repo, name, file string) tea.Cmd {
	a, _ := m.cfg.(plansAPI)
	seq, th := m.plans.seq, m.th
	w := max(m.plansWidth()-8, 20)
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		f, err := a.PlanFile(ctx, repo, name, file)
		if err != nil {
			return planFileMsg{seq: seq, err: err}
		}
		return planFileMsg{seq: seq, f: f, lines: planFileLines(th, f, w)}
	}
}

// planFileLines draws a plan file: a task file's title and header lines (Status, Blocked by, PR…)
// as a block of their own, then its body as markdown; a file without header lines is all markdown.
func planFileLines(th kit.Theme, f api.PlanFile, w int) []string {
	if len(f.Fields) == 0 {
		out, _ := planMarkdown(th, f.Text, w)
		return strings.Split(strings.TrimRight(out, "\n"), "\n")
	}
	var lines []string
	if f.Title != "" {
		lines = append(lines, " "+th.Fg(th.Strong).Bold(true).Render(ansi.Truncate(kit.Clean(f.Title), w-1, "…")), "")
	}
	kw := 0
	for _, kv := range f.Fields {
		kw = max(kw, ansi.StringWidth(kv[0]))
	}
	for _, kv := range f.Fields {
		v := th.Fg(th.Text).Render(ansi.Truncate(kit.Clean(kv[1]), max(w-kw-3, 8), "…"))
		if strings.EqualFold(kv[0], "status") {
			_, tone := planStatus(api.TaskCard{Status: strings.ToLower(kv[1])})
			v = th.Fg(toneOf(th, tone)).Render(kit.Clean(kv[1]))
		}
		lines = append(lines, " "+th.Fg(th.Muted).Render(padCell(kv[0], kw))+"  "+v)
	}
	if strings.TrimSpace(f.Body) != "" {
		out, _ := planMarkdown(th, f.Body, w)
		lines = append(append(lines, ""), strings.Split(strings.TrimRight(out, "\n"), "\n")...)
	}
	return lines
}

// toneOf is a row tone's colour in th, the way toneColor colours /stats rows.
func toneOf(th kit.Theme, tone string) color.Color {
	return chatView{th: th}.toneColor(tone)
}

func (m chatView) plansUpdate(msg tea.Msg) (chatView, tea.Cmd) {
	if m.overlay != overlayPlans {
		return m, nil
	}
	switch msg := msg.(type) {
	case plansMsg:
		if msg.seq != m.plans.seq {
			return m, nil
		}
		m.plans.err = errText(msg.err)
		if msg.err == nil {
			m.plans.list = &msg.l
			m.plans.sel = min(m.plans.sel, max(len(msg.l.Plans)-1, 0))
		}
	case planMsg:
		if msg.seq != m.plans.seq {
			return m, nil
		}
		m.plans.err = errText(msg.err)
		if msg.err == nil {
			m.plans.plan = &msg.p
			m.plans.row = min(m.plans.row, len(msg.p.Tasks))
		}
	case planFileMsg:
		if msg.seq != m.plans.seq {
			return m, nil
		}
		m.plans.err = errText(msg.err)
		if msg.err == nil {
			m.plans.file, m.plans.lines, m.plans.scroll = &msg.f, msg.lines, 0
		}
	}
	return m, nil
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (m chatView) plansKey(msg tea.KeyPressMsg) (chatView, tea.Cmd) {
	k := msg.String()
	p := &m.plans
	switch {
	case p.file != nil:
		page := max(m.plansBody()-2, 1)
		switch k {
		case "esc", "q", "left", "backspace":
			p.file, p.lines, p.err = nil, nil, ""
		case "up", "k":
			p.scroll = max(p.scroll-1, 0)
		case "down", "j":
			p.scroll = min(p.scroll+1, max(len(p.lines)-page, 0))
		case "pgup", "b":
			p.scroll = max(p.scroll-page, 0)
		case "pgdown", "space", "f":
			p.scroll = min(p.scroll+page, max(len(p.lines)-page, 0))
		case "home", "g":
			p.scroll = 0
		case "end", "G":
			p.scroll = max(len(p.lines)-page, 0)
		case "o":
			n, c := m.planOpenPR()
			return n.(chatView), c
		}
	case p.plan != nil:
		n := len(p.plan.Tasks) + 1
		switch k {
		case "esc", "q", "left", "backspace":
			p.plan, p.err = nil, ""
			p.seq++
		case "up", "k":
			p.row = wrapStep(p.row, -1, n)
		case "down", "j":
			p.row = wrapStep(p.row, 1, n)
		case "enter", "right":
			file := "spec.md"
			if p.row > 0 {
				file = path.Base(p.plan.Tasks[p.row-1].File)
			} else if p.plan.Spec == "" {
				return m, nil
			}
			p.seq++
			return m, m.loadPlanFile(p.plan.Info.Repo, p.plan.Info.Name, file)
		case "o":
			n, c := m.planOpenPR()
			return n.(chatView), c
		case "r":
			p.seq++
			return m, m.loadPlan(p.plan.Info.Repo, p.plan.Info.Name)
		}
	default:
		var n int
		if p.list != nil {
			n = len(p.list.Plans)
		}
		switch k {
		case "esc", "q":
			m.overlay = overlayNone
			p.seq++
		case "up", "k":
			p.sel = wrapStep(p.sel, -1, max(n, 1))
		case "down", "j":
			p.sel = wrapStep(p.sel, 1, max(n, 1))
		case "enter", "right":
			if p.sel < n {
				it := p.list.Plans[p.sel]
				p.seq++
				p.row, p.err = 0, ""
				return m, m.loadPlan(it.Repo, it.Name)
			}
		case "r":
			p.seq++
			return m, m.loadPlans()
		}
	}
	return m, nil
}

// planOpenPR opens the PR of the selected task, or of the open task file: in /pr when a session
// works on it (esc comes back here), else in the browser.
func (m chatView) planOpenPR() (tea.Model, tea.Cmd) {
	p := m.plans
	if p.plan == nil {
		return m, nil
	}
	u := ""
	for i, t := range p.plan.Tasks {
		if (p.file != nil && path.Base(t.File) == p.file.Name) || (p.file == nil && p.row == i+1) {
			u = t.PRURL
		}
	}
	if u == "" {
		return m, nil
	}
	return m.openPRByURL(u, overlayPlans)
}

var prPull = regexp.MustCompile(`/pull/(\d+)/?$`)

// prLabel is how a task's PR shows: #N for a GitHub pull request link, else as written.
func prLabel(pr string) string {
	if m := prPull.FindStringSubmatch(pr); m != nil {
		return "#" + m[1]
	}
	return pr
}

// planStatus is a task's status word and tone: a todo task waiting on a blocker shows blocked.
func planStatus(t api.TaskCard) (string, string) {
	switch {
	case t.Blocked:
		return "blocked", "err"
	case t.Status == "done":
		return "done", "ok"
	case t.Status == "doing":
		return "doing", "warn"
	case t.Status == "dropped":
		return "dropped", "muted"
	}
	return t.Status, ""
}

func (m chatView) plansWidth() int { return max(min(150, m.width-6), min(m.width, 40)) }

// plansBody is how many rows the box has for its table or file.
func (m chatView) plansBody() int { return max(max(m.height-2, 12)-8, 3) }

// plansBox draws /plans: the list, the open plan, or the open file.
func (m chatView) plansBox(screen []string, w int) []string {
	return m.overBox(screen, m.plansRows(), w)
}

// plansRows is the /plans box, row by row.
func (m chatView) plansRows() []string {
	t := m.th
	p := m.plans
	bw := m.plansWidth()
	bg, focus := on(t.Raised), on(t.Focus)
	row := func(s string) string { return fill(bg, bw, s) }
	top := t.Fg(t.Accent).Inherit(bg).Render(strings.Repeat("▄", bw))
	if t.Plain || !t.G.Unicode {
		top = row("")
	}
	crumb, sub := "Plans", m.scopeTag()
	if p.list != nil {
		sub = layout.Tilde(p.list.Home)
	}
	switch {
	case p.file != nil:
		crumb = "Plans / " + p.plan.Info.Repo + "/" + p.plan.Info.Name + " / " + p.file.Name
		sub = ""
	case p.plan != nil:
		crumb = "Plans / " + p.plan.Info.Repo + "/" + p.plan.Info.Name
		sub = p.plan.Info.Title
	}
	title := "  " + t.Fg(t.Strong).Bold(true).Render(kit.Clean(crumb)) + t.Fg(t.Muted).Render("   "+kit.Clean(sub))
	out := []string{top, fill(focus, bw, ansi.Truncate(spread(title, t.Fg(t.Dim).Render("esc")+"  ", bw), bw, "…")), row("")}
	body := m.plansBody()
	var foot string
	switch {
	case p.err != "":
		out = append(out, row("  "+t.Fg(t.Err).Render(kit.Short(kit.Clean("could not read: "+p.err), bw-4))))
		foot = keyHints(t, "r", "reload", "esc", "back")
	case p.file != nil:
		end := min(p.scroll+body, len(p.lines))
		for _, l := range p.lines[p.scroll:end] {
			out = append(out, row("  "+ansi.Truncate(l, bw-4, "…")))
		}
		if len(p.lines) > body {
			out = append(out, row("  "+t.Fg(t.Dim).Render(fmt.Sprintf("lines %d–%d of %d", p.scroll+1, end, len(p.lines)))))
		}
		foot = keyHints(t, "↑↓", "scroll", "space", "page", "o", "open PR", "esc", "back")
	case p.plan != nil:
		out = append(out, m.planRows(bw, body)...)
		foot = keyHints(t, "↑↓", "row", "enter", "open file", "o", "open PR", "r", "reload", "esc", "back")
	case p.list == nil:
		out = append(out, row("  "+t.Fg(t.Muted).Render("reading the plans…")))
		foot = keyHints(t, "esc", "close")
	case len(p.list.Plans) == 0:
		out = append(out, row("  "+t.Fg(t.Muted).Italic(true).Render("No plans yet. smelt writes them to "+layout.Tilde(p.list.Home)+"/<repo>/<plan>.")))
		foot = keyHints(t, "r", "reload", "esc", "close")
	default:
		out = append(out, m.planListRows(bw, body)...)
		foot = keyHints(t, "↑↓", "plan", "enter", "open", "r", "reload", "esc", "close")
	}
	return append(out, row(""), fill(on(t.Overlay), bw, "  "+foot))
}

// planTable lays rows of cells out in columns fitted to bw, the selected one on the focus rail.
func (m chatView) planTable(bw, body, sel int, cols []string, rows [][]string, tones [][]string) []string {
	t := m.th
	bg, focus := on(t.Raised), on(t.Focus)
	ws := make([]int, len(cols))
	for i, c := range cols {
		ws[i] = ansi.StringWidth(c)
	}
	for _, r := range rows {
		for i, c := range r {
			ws[i] = max(ws[i], min(ansi.StringWidth(c), 60))
		}
	}
	room := bw - 6 - 2*(len(cols)-1)
	for total := sum(ws); total > room; total = sum(ws) {
		big := 0
		for i, x := range ws {
			if x > ws[big] {
				big = i
			}
		}
		if ws[big] <= 4 {
			break
		}
		ws[big] = max(ws[big]-(total-room), 4)
	}
	var hs []string
	for i, c := range cols {
		hs = append(hs, padCell(c, ws[i]))
	}
	out := []string{fill(bg, bw, "    "+t.Fg(t.Dim).Render(strings.Join(hs, "  ")))}
	body--
	start := 0
	if sel >= body {
		start = sel - body + 1
	}
	rail := t.Fg(t.Accent).Render(railGlyph(t.G.Unicode))
	for i := start; i < len(rows) && i < start+body; i++ {
		var cs []string
		for j, c := range rows[i] {
			cs = append(cs, t.Fg(m.toneColor(tones[i][j])).Render(padCell(c, ws[j])))
		}
		line := strings.Join(cs, "  ")
		if i == sel {
			out = append(out, fill(focus, bw, "  "+rail+" "+line))
		} else {
			out = append(out, fill(bg, bw, "    "+line))
		}
	}
	if len(rows) > body {
		out = append(out, fill(bg, bw, "    "+t.Fg(t.Dim).Render(fmt.Sprintf("%d of %d", sel+1, len(rows)))))
	}
	return out
}

func sum(xs []int) int {
	n := 0
	for _, x := range xs {
		n += x
	}
	return n
}

func (m chatView) planListRows(bw, body int) []string {
	var rows, tones [][]string
	for _, p := range m.plans.list.Plans {
		tone := ""
		switch {
		case p.Counts["doing"] > 0:
			tone = "warn"
		case p.Total > 0 && p.Counts["done"] == p.Total:
			tone = "ok"
		}
		when := "-"
		if !p.Updated.IsZero() {
			when = ago(time.Since(p.Updated))
		}
		rows = append(rows, []string{p.Repo + "/" + p.Name, p.Title, fmt.Sprintf("%d/%d", p.Counts["done"], p.Total),
			fmt.Sprint(p.Counts["doing"]), fmt.Sprint(p.Counts["todo"] - p.Blocked), fmt.Sprint(p.Blocked), when})
		tones = append(tones, []string{tone, "", tone, "muted", "muted", map[bool]string{true: "err", false: "muted"}[p.Blocked > 0], "muted"})
	}
	return m.planTable(bw, body, m.plans.sel, []string{"plan", "title", "done", "doing", "todo", "blocked", "changed"}, rows, tones)
}

func (m chatView) planRows(bw, body int) []string {
	p := m.plans.plan
	spec, tone := "spec.md", "accent"
	if p.Spec == "" {
		spec, tone = "no spec.md", "muted"
	}
	rows := [][]string{{"", spec, "spec", "", ""}}
	tones := [][]string{{"", tone, "muted", "", ""}}
	for _, tk := range p.Tasks {
		st, tone := planStatus(tk)
		rows = append(rows, []string{tk.NN, tk.Title, st, prLabel(tk.PR), strings.Join(tk.Blockers, ", ")})
		tones = append(tones, []string{"muted", "", tone, "accent", "muted"})
	}
	return m.planTable(bw, body, m.plans.row, []string{"#", "task", "status", "PR", "blocked by"}, rows, tones)
}

// plansClick opens the plan or task row under a left click, as enter does.
func (m chatView) plansClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	p := &m.plans
	if p.file != nil || p.err != "" {
		return m, nil
	}
	_, y := boxOrigin(m.height, len(m.plansRows()), m.plansWidth(), m.width)
	sel, n := p.sel, 0
	if p.list != nil {
		n = len(p.list.Plans)
	}
	if p.plan != nil {
		sel, n = p.row, len(p.plan.Tasks)+1
	}
	body := m.plansBody() - 1
	start := 0
	if sel >= body {
		start = sel - body + 1
	}
	j := start + msg.Y - y - 4
	if msg.Y-y-4 < 0 || msg.Y-y-4 >= body || j >= n {
		return m, nil
	}
	if p.plan != nil {
		p.row = j
	} else {
		p.sel = j
	}
	return m.plansKey(enterKey)
}

// plansWheel moves the selection, or scrolls an open file, three rows a notch.
func (m chatView) plansWheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	k, ok := map[tea.MouseButton]tea.KeyPressMsg{tea.MouseWheelUp: upKey, tea.MouseWheelDown: downKey}[msg.Button]
	if !ok {
		return m, nil
	}
	var cmds []tea.Cmd
	for range 3 {
		var c tea.Cmd
		m, c = m.plansKey(k)
		cmds = append(cmds, c)
	}
	return m, tea.Batch(cmds...)
}
