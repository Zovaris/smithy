package stats

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Zovaris/smithy/internal/events"
	"github.com/Zovaris/smithy/internal/layout"
	"github.com/Zovaris/smithy/internal/text"
	"github.com/Zovaris/smithy/internal/usage"
)

type cell struct {
	s    string
	c    color.Color
	bold bool
}

// col is a table column: a fixed width, or flex (takes the rest); lower prio is dropped last.
type col struct {
	name string
	w    int
	flex bool
	prio int
}

// row is one selectable line of a view, with everything the keys act on.
type row struct {
	cells    []cell
	search   string
	url      string
	copy     string
	cmd      string
	title    string
	detail   [][2]string
	logPath  string
	logTail  []string
	text     []string
	timeline [][2]string
	decision int    // pending decision number (Decisions), 0 otherwise
	md       string // markdown the reader shows on enter
	mdTitle  string
	chip     string // status shown in the modal title
	chipC    color.Color
	explain  []string // what the row means and what the keys do, for the modal
}

func (m Model) cols(v view) []col {
	switch v {
	case vAgents:
		return []col{{"issue", 10, false, 0}, {"title", 0, true, 0}, {"repo", 10, false, 4}, {"branch", 16, false, 5},
			{"model", 6, false, 3}, {"speed", 6, false, 6}, {"stage", 8, false, 0}, {"CI", 9, false, 1}, {"PR", 6, false, 2},
			{"beat", 8, false, 2}, {"age", 5, false, 7}, {"cost", 7, false, 5}}
	case vIncoming:
		return []col{{"issue", 9, false, 0}, {"title", 0, true, 0}, {"source", 7, false, 2}, {"model", 6, false, 1}, {"speed", 6, false, 3}, {"queued", 8, false, 1}}
	case vNeeds:
		return []col{{"", 2, false, 0}, {"what", 0, true, 0}, {"where", 22, false, 1}, {"keys", 22, false, 2}}
	case vDone:
		return []col{{"issue", 10, false, 0}, {"title", 0, true, 0}, {"PR", 7, false, 1}, {"result", 8, false, 0}, {"took", 8, false, 1}, {"cost", 7, false, 3}, {"when", 9, false, 2}}
	case vHistory:
		return []col{{"issue", 10, false, 0}, {"title", 0, true, 0}, {"PR", 7, false, 1}, {"outcome", 8, false, 0}, {"cost", 9, false, 2}, {"at", 5, false, 3}}
	case vActivity:
		return []col{{"when", 8, false, 0}, {"kind", 9, false, 0}, {"what", 0, true, 0}, {"where", 22, false, 1}}
	case vWorktrees:
		return []col{{"path", 0, true, 0}, {"branch", 20, false, 1}, {"item", 16, false, 2}, {"age", 8, false, 3}, {"dirty", 6, false, 1}, {"↑↓", 7, false, 4}, {"state", 9, false, 0}}
	case vPlans:
		return []col{{"plan", 0, true, 0}, {"progress", 12, false, 0}, {"done", 6, false, 1}}
	}
	return nil
}

// rows is a view's main list after its filter (and, for Agents, its sort).
func (m Model) rows(v view) []row {
	var rs []row
	switch v {
	case vAgents:
		rs = m.agentRows()
	case vIncoming:
		rs = m.incomingRows()
	case vNeeds:
		rs = m.needRows()
	case vDone:
		rs = m.doneRows()
	case vHistory:
		rs = m.historyRows()
	case vActivity:
		rs = m.activityRows()
	case vWorktrees:
		rs = m.worktreeRows()
	case vPlans:
		rs = m.planRows()
	}
	f := strings.ToLower(strings.TrimSpace(m.filter[v]))
	if f == "" {
		return rs
	}
	var out []row
	for _, r := range rs {
		hay := r.search
		for _, c := range r.cells {
			hay += " " + c.s
		}
		if strings.Contains(strings.ToLower(hay), f) {
			out = append(out, r)
		}
	}
	return out
}

// rows2 is a view's second pane: Incoming's skipped issues, a plan's tasks.
func (m Model) rows2(v view) []row {
	t := m.th
	switch v {
	case vIncoming:
		var out []row
		es := m.snap.Events
		for i := len(es) - 1; i >= 0 && len(out) < 40; i-- {
			e := es[i]
			if e.Kind != "skipped" {
				continue
			}
			reason, title, _ := strings.Cut(e.Detail, ": ")
			out = append(out, row{cells: []cell{{s: e.ID, c: t.Muted}, {s: title, c: t.Text}, {s: reason, c: t.Warn}, {s: text.Ago(m.snap.At.Sub(e.T)), c: t.Muted}},
				title: "Ignored " + e.ID, chip: "ignored", chipC: t.Muted,
				explain: []string{"Seen by smithy auto but not started: " + reason + ".", "Add the auto label (auto.label) or change the filters to start it."}, detail: [][2]string{{"issue", e.Source + " " + e.ID}, {"title", title}, {"why", reason}, {"seen", e.T.Local().Format("2006-01-02 15:04")}}})
		}
		return out
	case vPlans:
		ps := m.rows(vPlans)
		i := m.sel[vPlans]
		if i >= len(ps) || i >= len(m.snap.Tasks) {
			return nil
		}
		tl := m.planList(ps[i].copy)
		var out []row
		for _, tk := range tl.Tasks {
			c := m.statusColor(tk.Status)
			text := strings.Split(tl.Text[filepath.Base(tk.File)], "\n")
			if tl.Text == nil {
				text = readLines(tk.File, 400)
			}
			out = append(out, row{cells: []cell{{s: tk.NN, c: t.Muted}, {s: "[" + tk.Status + "]", c: c, bold: true}, {s: tk.Title, c: t.Text}},
				title: tk.NN + " · " + tk.Title, text: text, copy: tk.File, md: strings.Join(text, "\n"), mdTitle: layout.Tilde(tk.File)})
		}
		return out
	}
	return nil
}

func (m Model) planList(dir string) TaskList {
	for _, tl := range m.snap.Tasks {
		if tl.Dir == dir {
			return tl
		}
	}
	return TaskList{}
}

func readLines(file string, n int) []string {
	b, err := os.ReadFile(file)
	if err != nil {
		return []string{"cannot read " + file}
	}
	lines := strings.Split(string(b), "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	return cleanAll(lines)
}

func (m Model) statusColor(s string) color.Color {
	t := m.th
	switch s {
	case "done":
		return t.Ok
	case "doing":
		return t.Warn
	case "blocked":
		return t.Err
	}
	return t.Muted
}

func (m Model) beat(it Item) string {
	b := it.LastBeat
	if b == "" && it.Updated != nil {
		b = *it.Updated
	}
	if tm, err := time.Parse(time.RFC3339, b); err == nil {
		return text.Ago(m.snap.At.Sub(tm))
	}
	return "-"
}

func (m Model) beatAge(it Item) time.Duration {
	b := it.LastBeat
	if b == "" && it.Updated != nil {
		b = *it.Updated
	}
	if tm, err := time.Parse(time.RFC3339, b); err == nil {
		return m.snap.At.Sub(tm)
	}
	return 1 << 62
}

// stageOf is the stage a worker shows: queued, building, checking, pr_open, ready, blocked, merged.
func stageOf(it Item) string {
	switch {
	case it.Stage == "queued" || it.Stage == "held" || it.Stage == "starting":
		return "queued"
	case it.Stage == "stuck" || it.Stage == "decide":
		return "blocked"
	case it.Stage == "merged" || it.Stage == "reported" || it.Stage == "dropped":
		return "merged"
	case it.State == "ready":
		return "ready"
	case it.State == "pr_open":
		return "pr_open"
	case strings.Contains(it.Phase, "check") || strings.Contains(it.Phase, "verify") || strings.Contains(it.Phase, "test"):
		return "checking"
	}
	return "building"
}

var stageOrder = []string{"blocked", "ready", "pr_open", "checking", "building", "queued", "merged"}

func (m Model) stageColor(s string) color.Color {
	t := m.th
	switch s {
	case "ready", "merged":
		return t.Ok
	case "pr_open":
		return t.Info
	case "checking", "building":
		return t.Accent
	case "blocked":
		return t.Err
	}
	return t.Muted
}

func (m Model) ciCell(s string) cell {
	t := m.th
	switch s {
	case "green", "pass", "success":
		return cell{s: t.G.Pass + " green", c: t.Ok}
	case "red", "fail", "failure":
		return cell{s: t.G.Fail + " red", c: t.Err}
	case "pending", "running", "queued", "in_progress":
		return cell{s: t.G.On + " running", c: t.Accent}
	}
	return cell{s: "-", c: t.Muted}
}

func (m Model) items() []Item {
	var out []Item
	for _, b := range m.snap.Batches {
		out = append(out, b.Items...)
	}
	return out
}

func (m Model) timeline(it Item) [][2]string {
	var out [][2]string
	for _, e := range m.snap.Events {
		if e.Batch == it.Batch && e.Item == it.ID || (e.Kind == "queued" && it.Source != "" && e.ID == it.Source) {
			what := e.Kind
			if e.Detail != "" && e.Kind != "queued" && e.Kind != "launched" {
				what += " " + e.Detail
			}
			out = append(out, [2]string{e.T.Local().Format("15:04"), what})
		}
	}
	if len(out) == 0 && it.Updated != nil {
		if tm, err := time.Parse(time.RFC3339, *it.Updated); err == nil {
			out = append(out, [2]string{tm.Local().Format("15:04"), it.State})
		}
	}
	return out
}

func (m Model) itemDetail(it Item) [][2]string {
	d := [][2]string{{"batch", it.Batch}, {"item", it.ID}, {"title", or(it.Title)}, {"issue", or(it.Source)}, {"repo", or(it.Repo)},
		{"branch", or(it.Branch)}, {"worktree", or(it.Worktree)}, {"stage", stageOf(it)}, {"state", it.State},
		{"phase", it.Phase}, {"model", it.Model}, {"speed", or(it.Speed)}, {"ci", it.CI}, {"pr", it.PR},
		{"last beat", m.beat(it)}, {"note", or(it.Text)}, {"usage", usageOf(it.Usage)}}
	if !m.snap.Demo {
		d = append(d, [2]string{"card", cardPath(it.Batch, it.ID)})
	}
	if tl := m.timeline(it); len(tl) > 0 {
		d = append(d, [2]string{"", ""}, [2]string{"timeline", ""})
		for _, e := range tl {
			d = append(d, [2]string{"", e[0] + "  " + e[1]})
		}
	}
	lines := it.LogTail
	if it.Log != "" {
		lines = tail(it.Log, 15)
	}
	if len(lines) > 15 {
		lines = lines[len(lines)-15:]
	}
	if len(lines) > 0 {
		d = append(d, [2]string{"", ""}, [2]string{"log", "last lines"})
		for _, l := range lines {
			d = append(d, [2]string{"", l})
		}
	}
	return d
}

func (m Model) agentRows() []row {
	t := m.th
	its := m.items()
	sort.SliceStable(its, func(i, j int) bool {
		a, b := its[i], its[j]
		switch agentSorts[m.agentSort] {
		case "beat":
			return m.beatAge(a) < m.beatAge(b)
		case "age":
			return a.Age > b.Age
		case "issue":
			return a.Source+a.ID < b.Source+b.ID
		}
		return indexOf(stageOrder, stageOf(a)) < indexOf(stageOrder, stageOf(b))
	})
	var out []row
	if r, ok := m.orchestratorRow(); ok {
		out = append(out, r)
	}
	for _, it := range its {
		st := stageOf(it)
		issue := it.Source
		if issue == "" || strings.Contains(issue, "/") {
			issue = it.ID
		}
		branch := it.Branch
		if i := strings.LastIndex(branch, "/"); i >= 0 {
			branch = branch[i+1:]
		}
		beat := m.beat(it)
		bc := t.Muted
		if m.beatAge(it) > 15*time.Minute && st != "merged" && st != "queued" {
			bc = t.Err
		}
		pr := shortPR(it.PR)
		logPath := it.Log
		if m.snap.Demo {
			logPath = ""
		}
		out = append(out, row{
			cells: []cell{{s: issue, c: t.Text, bold: true}, {s: or(it.Title), c: t.Text}, {s: or(it.Repo), c: t.Muted}, {s: or(branch), c: t.Muted},
				{s: it.Model, c: t.Muted}, {s: or(it.Speed), c: t.Muted}, {s: st, c: m.stageColor(st), bold: true}, m.ciCell(it.CI),
				{s: pr, c: t.Accent}, {s: beat, c: bc}, {s: it.Age, c: t.Muted}, {s: costOf(it.Usage), c: t.Muted}},
			chip: st, chipC: m.stageColor(st),
			search: it.Batch + " " + it.Branch, url: it.PR, copy: firstNonDash(it.PR, it.Worktree, it.Branch), title: it.Batch + "/" + it.ID,
			detail: m.itemDetail(it), logPath: logPath, logTail: it.LogTail, timeline: m.timeline(it),
			cmd: "smithy cards get " + sh(it.Batch) + " " + sh(it.ID)})
	}
	return out
}

// orchestratorRow is the running serve orchestrator (kind orchestrator), from serve.json or
// orchestrator.json; ok is false when none runs.
func (m Model) orchestratorRow() (row, bool) {
	t := m.th
	sv := m.snap.Watcher.Serve
	if !sv.SessionOn || sv.SessionPID <= 0 {
		return row{}, false
	}
	elapsed := "-"
	if !sv.SessionAt.IsZero() {
		elapsed = dur(m.snap.At.Sub(sv.SessionAt))
	}
	dir := filepath.Base(sv.SessionDir)
	if sv.SessionDir == "" {
		dir = "-"
	}
	logPath := sv.SessionLog
	if m.snap.Demo {
		logPath = ""
	}
	return row{
		cells: []cell{{s: "serve", c: t.Text, bold: true}, {s: fmt.Sprintf("orchestrator · %s · pid %d · %s", or(sv.Agent), sv.SessionPID, dir), c: t.Text},
			{s: "-", c: t.Muted}, {s: "-", c: t.Muted}, {s: "-", c: t.Muted}, {s: "-", c: t.Muted},
			{s: "orchestr", c: t.Accent, bold: true}, {s: "-", c: t.Muted}, {s: "-", c: t.Muted}, {s: "-", c: t.Muted}, {s: elapsed, c: t.Muted}, {s: "-", c: t.Muted}},
		chip: "orchestrator", chipC: t.Accent, search: "orchestrator serve " + sv.SessionDir, copy: sv.SessionLog,
		title: "orchestrator pid " + fmt.Sprint(sv.SessionPID),
		detail: [][2]string{{"kind", "orchestrator"}, {"agent", or(sv.Agent)}, {"pid", fmt.Sprint(sv.SessionPID)}, {"elapsed", elapsed},
			{"task dir", or(layout.Tilde(sv.SessionDir))}, {"session log", or(layout.Tilde(sv.SessionLog))}},
		logPath: logPath,
		explain: []string{"The headless session smithy auto serve started to run tend auto once on the task dir.",
			"l opens its session log. Stopping serve never stops it."}}, true
}

func firstNonDash(ss ...string) string {
	for _, s := range ss {
		if s != "" && s != "-" {
			return s
		}
	}
	return ""
}

func indexOf(l []string, s string) int {
	for i, x := range l {
		if x == s {
			return i
		}
	}
	return len(l)
}

func (m Model) incomingRows() []row {
	t := m.th
	var out []row
	for _, q := range m.snap.Queue {
		body := strings.Split(strings.TrimSpace(q.Body), "\n")
		if len(body) > 8 {
			body = append(body[:8], "…")
		}
		d := [][2]string{{"source", q.Source}, {"key", or(q.Key)}, {"issue", q.ID}, {"title", q.Title}, {"model", or(q.Model)},
			{"speed", or(q.Speed)}, {"queued", q.QueuedAt.Local().Format("2006-01-02 15:04")}, {"url", q.URL}, {"", ""}}
		for i, l := range body {
			k := ""
			if i == 0 {
				k = "text"
			}
			d = append(d, [2]string{k, l})
		}
		out = append(out, row{cells: []cell{{s: q.ID, c: t.Text, bold: true}, {s: q.Title, c: t.Text}, {s: q.Source, c: t.Muted},
			{s: or(q.Model), c: t.Muted}, {s: or(q.Speed), c: t.Muted}, {s: text.Ago(m.snap.At.Sub(q.QueuedAt)), c: t.Muted}},
			url: q.URL, copy: q.URL, title: q.ID + " · " + q.Title, detail: d, chip: "queued", chipC: t.Accent,
			explain: []string{"Waits for the daily cap and the hours window; smithy auto take starts it."}})
	}
	return out
}

func (m Model) needRows() []row {
	t := m.th
	var out []row
	for _, d := range m.snap.Waiting {
		from := "a workflow or warden"
		if d.Session != "" {
			from = "session " + d.Session
		}
		det := [][2]string{{"question", d.Question}, {"from", from}}
		if len(d.Options) > 0 {
			det = append(det, [2]string{"options", strings.Join(d.Options, " · ")})
		}
		if !d.Asked.IsZero() {
			det = append(det, [2]string{"asked", text.Ago(m.snap.At.Sub(d.Asked))})
		}
		out = append(out, row{cells: []cell{{s: t.G.Wait, c: t.Warn, bold: true}, {s: "Answer: " + d.Question, c: t.Text}, {s: from, c: t.Muted}, {s: "y chat cmd", c: t.Accent}},
			copy: d.Question, cmd: "smithy chat", title: "Waiting: " + d.Question, detail: det, search: "answer question waiting",
			chip: "answer", chipC: t.Warn,
			explain: []string{"An agent waits on this answer. Answer it in smithy chat (enter on an empty composer opens it)."}})
	}
	for n, d := range m.snap.Decisions {
		f := strings.Split(d, " · ")
		q, by, why, ref, rejected := d, "self", "", "", ""
		for j, v := range f {
			switch {
			case j == 1:
				by = strings.TrimPrefix(v, "by ")
			case j == 2:
				q = v
			case strings.HasPrefix(v, "why: "):
				why = strings.TrimPrefix(v, "why: ")
			case strings.HasPrefix(v, "ref: "):
				ref = strings.TrimPrefix(v, "ref: ")
			case strings.HasPrefix(v, "rejected: "):
				rejected = strings.TrimPrefix(v, "rejected: ")
			case j == 3:
				why = v
			}
		}
		question, choice, _ := strings.Cut(q, " → ")
		byWord := map[string]string{"timeout": "the agent, after nobody answered in time", "self": "the agent on its own",
			"consult": "the agent, after asking smithy consult"}[by]
		if byWord == "" {
			byWord = by
		}
		chip, chipC, what := "decide", t.Warn, "Keep this decision? "+q
		if rejected != "" {
			chip, chipC, what = "rejected", t.Err, "Rejected, waiting for the agent: "+q
		}
		cmd := fmt.Sprintf("smithy decisions confirm %d", n+1)
		det := [][2]string{{"question", question}, {"decided", or(choice)}, {"by", byWord}, {"why", or(why)}}
		if ref != "" {
			det = append(det, [2]string{"ref", ref})
		}
		if rejected != "" {
			det = append(det, [2]string{"you said", rejected})
		}
		if len(f) > 0 {
			det = append(det, [2]string{"date", f[0]})
		}
		out = append(out, row{cells: []cell{{s: t.G.Wait, c: chipC, bold: true}, {s: what, c: t.Text}, {s: "decided by " + by, c: t.Muted}, {s: "a accept · x reject", c: t.Accent}},
			url: ref, copy: q, cmd: cmd, title: "Decision " + fmt.Sprint(n+1) + ": " + question, detail: det, search: "decision " + chip,
			decision: n + 1, chip: chip, chipC: chipC,
			explain: []string{
				"An agent had to choose without you and went on with: " + or(choice) + ".",
				"a accepts it (smithy decisions confirm " + fmt.Sprint(n+1) + "): nothing changes, the entry is closed.",
				"x rejects it with one line of why: the entry stays pending with your reason, and the agent",
				"that took it sees it in smithy decisions pending and decides again.",
			}})
	}
	for _, it := range m.items() {
		switch st := stageOf(it); st {
		case "ready", "pr_open":
			if st == "pr_open" && it.CI != "green" {
				continue
			}
			cmd := "gh pr merge " + sh(it.PR)
			out = append(out, row{cells: []cell{{s: t.G.Pass, c: t.Ok, bold: true}, {s: "Review PR " + shortPR(it.PR) + ": " + or(it.Title), c: t.Text},
				{s: it.Batch + "/" + it.ID, c: t.Muted}, {s: "o open · y merge cmd", c: t.Accent}},
				url: it.PR, copy: it.PR, cmd: cmd, title: "PR " + shortPR(it.PR) + " · " + or(it.Title), detail: m.itemDetail(it), logTail: it.LogTail,
				search: "pr review merge", chip: "ready for review", chipC: t.Ok,
				explain: []string{"CI is " + it.CI + ". Review it on GitHub (o), then merge there or with the command y copies:",
					cmd, "smithy never merges from here."}})
		case "blocked":
			cmd := fmt.Sprintf("smithy cards set %s %s state=working %s", sh(it.Batch), sh(it.ID), sh("note=unblocked: <what changed>"))
			logPath := it.Log
			if m.snap.Demo {
				logPath = ""
			}
			out = append(out, row{cells: []cell{{s: t.G.Fail, c: t.Err, bold: true}, {s: "Unblock " + it.ID + ": " + or(it.Text), c: t.Text},
				{s: it.Batch + "/" + it.ID, c: t.Muted}, {s: "l log · y resume cmd", c: t.Accent}},
				url: it.PR, copy: or(it.Worktree), cmd: cmd, title: it.Batch + "/" + it.ID + " · " + or(it.Title), detail: m.itemDetail(it),
				logPath: logPath, logTail: it.LogTail, search: "blocked stuck", chip: it.Stage, chipC: t.Err,
				explain: []string{"The worker stopped: " + or(it.Text) + ".", "Fix the cause (worktree " + or(it.Worktree) + "), then resume it with the command y copies."}})
		}
	}
	return out
}

// feed is the event list for Activity: the event log, else what can be derived from the state.
func (m Model) feed() []events.Event {
	if len(m.snap.Events) > 0 {
		return m.snap.Events
	}
	var out []events.Event
	for i := len(m.snap.Activity) - 1; i >= 0; i-- {
		a := m.snap.Activity[i]
		out = append(out, events.Event{T: a.At, Kind: a.Kind, Detail: a.Text, PR: a.URL})
	}
	return out
}

func (m Model) kindLook(k, detail string) (string, color.Color) {
	t := m.th
	switch k {
	case "poll":
		return t.G.Off, t.Muted
	case "queued":
		return "+", t.Accent
	case "skipped":
		return "-", t.Muted
	case "launched":
		return t.G.On, t.Accent
	case "ci":
		c := m.ciCell(detail)
		return strings.Fields(c.s)[0], c.c
	case "merged", "report":
		return t.G.Pass, t.Ok
	case "stage":
		if detail == "needs_decision" {
			return t.G.Wait, t.Warn
		}
		if detail == "blocked" || detail == "failed" {
			return t.G.Fail, t.Err
		}
		return t.G.On, t.Accent
	}
	return t.G.Dot, t.Muted
}

func (m Model) activityRows() []row {
	t := m.th
	es := m.feed()
	want := activityTypes[m.actType]
	var out []row
	for i := len(es) - 1; i >= 0 && len(out) < 500; i-- {
		e := es[i]
		if want != "all" && e.Kind != want {
			continue
		}
		icon, c := m.kindLook(e.Kind, e.Detail)
		what := e.Detail
		switch e.Kind {
		case "queued", "launched", "skipped", "report":
			what = strings.TrimSpace(e.ID + " " + e.Detail)
		case "stage", "ci", "merged":
			what = e.Item + " " + e.Detail
			if e.PR != "" {
				what += " " + shortPR(e.PR)
			}
		}
		where := e.Source
		if e.Batch != "" {
			where = e.Batch
		}
		out = append(out, row{cells: []cell{{s: text.Ago(m.snap.At.Sub(e.T)), c: t.Muted}, {s: icon + " " + e.Kind, c: c}, {s: what, c: t.Text}, {s: where, c: t.Muted}},
			url: e.PR, copy: e.PR, title: "Event", search: e.Kind,
			detail: [][2]string{{"time", e.T.Local().Format("2006-01-02 15:04:05")}, {"kind", e.Kind}, {"what", what}, {"source", or(e.Source)},
				{"issue", or(e.ID)}, {"batch", or(e.Batch)}, {"item", or(e.Item)}, {"pr", or(e.PR)}}})
	}
	return out
}

func (m Model) worktreeRows() []row {
	t := m.th
	var out []row
	for _, w := range m.snap.Worktrees {
		dirty := cell{s: "clean", c: t.Muted}
		if w.Dirty {
			dirty = cell{s: "dirty", c: t.Warn}
		}
		state := cell{s: "live", c: t.Ok}
		if w.Orphan {
			state = cell{s: "orphaned", c: t.Warn, bold: true}
		}
		age := "-"
		if w.Age > 0 {
			age = text.Ago(w.Age)
		}
		ab := fmt.Sprintf("%d↑ %d↓", w.Ahead, w.Behind)
		d := [][2]string{{"path", w.Path}, {"branch", or(w.Branch)}, {"item", or(w.Item)}, {"age", age}, {"state", state.s + ", " + dirty.s},
			{"ahead/behind", ab}, {"", ""}, {"git status", ""}}
		if len(w.Status) == 0 {
			d = append(d, [2]string{"", "clean"})
		}
		for _, l := range w.Status {
			d = append(d, [2]string{"", l})
		}
		out = append(out, row{cells: []cell{{s: layout.Tilde(w.Path), c: t.Text}, {s: or(w.Branch), c: t.Muted}, {s: or(w.Item), c: t.Muted},
			{s: age, c: t.Muted}, dirty, {s: ab, c: t.Muted}, state},
			copy: w.Path, cmd: "git worktree remove " + sh(w.Path), title: layout.Tilde(w.Path), detail: d, chip: state.s, chipC: state.c})
	}
	return out
}

func (m Model) planRows() []row {
	t := m.th
	var out []row
	for _, tl := range m.snap.Tasks {
		done := tl.Counts["done"]
		bar := ""
		if tl.Total > 0 {
			n := done * 10 / tl.Total
			bar = strings.Repeat(t.G.Shades[3], n) + strings.Repeat(t.G.Shades[0], 10-n)
		}
		c := t.Muted
		if tl.Counts["doing"] > 0 {
			c = t.Warn
		} else if tl.Total > 0 && done == tl.Total {
			c = t.Ok
		}
		d := [][2]string{{"dir", tl.Dir}}
		for _, s := range statuses(tl.Counts) {
			d = append(d, [2]string{s, fmt.Sprint(tl.Counts[s])})
		}
		spec, ok := tl.Text["spec.md"]
		if !ok && tl.Text == nil {
			if b, err := os.ReadFile(filepath.Join(tl.Dir, "spec.md")); err == nil {
				spec = strings.Join(cleanAll(strings.Split(string(b), "\n")), "\n")
			}
		}
		if spec == "" {
			var b strings.Builder
			fmt.Fprintf(&b, "# %s\n\nNo spec.md in %s. Its tasks:\n\n", filepath.Base(tl.Dir), tl.Dir)
			for _, tk := range tl.Tasks {
				fmt.Fprintf(&b, "- **%s** %s · %s\n", tk.NN, tk.Title, tk.Status)
			}
			spec = b.String()
		}
		out = append(out, row{cells: []cell{{s: filepath.Base(tl.Dir), c: t.Text, bold: true}, {s: bar, c: c}, {s: fmt.Sprintf("%d/%d", done, tl.Total), c: t.Muted}},
			copy: tl.Dir, title: "Plan " + filepath.Base(tl.Dir), detail: d, md: spec, mdTitle: layout.Tilde(filepath.Join(tl.Dir, "spec.md"))})
	}
	return out
}

// job is one finished run: what started it, how it ended, its PR and its reported usage.
type job struct {
	issue, title, pr, result, batch, item string
	start, end                            time.Time
	use                                   *usage.Usage
}

// doneJobs is the finished runs in es, newest first; with cards, finished cards es lacks too.
func (m Model) doneJobs(es []events.Event, cards bool) []*job {
	used := map[string]*usage.Usage{}
	titles := map[string]string{}
	issues := map[string]string{}
	starts := map[string]time.Time{}
	jobs := map[string]*job{}
	var order []string
	for _, e := range es {
		k := e.Batch + "/" + e.Item
		if e.Kind == "usage" && e.Usage != nil && e.Item != "" {
			sum := *e.Usage
			if u := used[k]; u != nil {
				sum = u.Add(sum)
			}
			used[k] = &sum
		}
		switch {
		case e.Kind == "queued":
			titles[e.Source+":"+e.ID] = e.Detail
		case e.Kind == "launched":
			starts[k] = e.T
			issues[k] = e.ID
			if tt := titles[e.Source+":"+e.ID]; tt != "" {
				titles[k] = tt
			} else if e.Detail != "" {
				titles[k] = e.Detail
			}
		case e.Kind == "merged" || e.Kind == "outcome" || (e.Kind == "stage" && (e.Detail == "ready" || e.Detail == "blocked" || e.Detail == "dropped" || e.Detail == "failed")):
			res := map[string]string{"merged": "merged", "ready": "ready", "blocked": "blocked", "failed": "blocked", "dropped": "closed"}[e.Detail]
			switch {
			case e.Kind == "merged":
				res = "merged"
			case e.Kind == "outcome":
				res = strings.ReplaceAll(e.Detail, "_", " ")
			}
			j, ok := jobs[k]
			if !ok {
				j = &job{batch: e.Batch, item: e.Item}
				jobs[k] = j
				order = append(order, k)
			}
			j.result, j.end = res, e.T
			if e.PR != "" {
				j.pr = e.PR
			}
		}
	}
	if cards {
		for _, it := range m.items() {
			k := it.Batch + "/" + it.ID
			res := map[string]string{"merged": "merged", "reported": "merged", "dropped": "closed"}[it.Stage]
			if _, ok := jobs[k]; ok || res == "" || it.Updated == nil {
				continue
			}
			end, _ := time.Parse(time.RFC3339, *it.Updated)
			jobs[k] = &job{batch: it.Batch, item: it.ID, result: res, end: end, pr: it.PR}
			order = append(order, k)
		}
	}
	var js []*job
	for _, k := range order {
		j := jobs[k]
		j.issue, j.title, j.start, j.use = issues[k], titles[k], starts[k], used[k]
		for _, it := range m.items() {
			if it.Batch == j.batch && it.ID == j.item && j.title == "" {
				j.title = it.Title
			}
			if it.Batch == j.batch && it.ID == j.item && j.use == nil {
				j.use = it.Usage
			}
		}
		js = append(js, j)
	}
	sort.SliceStable(js, func(a, b int) bool { return js[a].end.After(js[b].end) })
	return js
}

// doneRows is finished work, newest first: from the event log, plus finished cards it lacks.
func (m Model) doneRows() []row {
	var out []row
	for _, j := range m.doneJobs(m.snap.Events, true) {
		r := m.jobRow(j)
		r.cells = append(r.cells, cell{s: text.Ago(m.snap.At.Sub(j.end)), c: m.th.Muted})
		out = append(out, r)
	}
	return out
}

// historyRows is past days' finished work from the event log, newest day first, each day under
// a row with its count and known cost. Today's work stays in Done.
func (m Model) historyRows() []row {
	t := m.th
	now := m.snap.At.Local()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	var out []row
	var day string
	head := -1
	var n int
	var spent float64
	var known bool
	flush := func() {
		if head < 0 {
			return
		}
		sum := fmt.Sprintf("%d finished", n)
		if known {
			sum += " · " + usage.Cost(&spent)
		}
		out[head].cells[1].s = sum
		out[head].detail = [][2]string{{"day", day}, {"finished", fmt.Sprint(n)}, {"cost", or(map[bool]string{true: usage.Cost(&spent)}[known])}}
	}
	for _, j := range m.doneJobs(m.snap.History, false) {
		if !j.end.Before(today) {
			continue
		}
		if d := j.end.Local().Format("2006-01-02 Mon"); d != day {
			flush()
			day, n, spent, known = d, 0, 0, false
			head = len(out)
			out = append(out, row{cells: []cell{{s: d[:10], c: t.Text, bold: true}, {s: "", c: t.Muted}, {}, {}, {}, {s: d[11:], c: t.Muted}},
				title: "History · " + d, explain: []string{"One day of finished work: the rows below it, newest first."}})
		}
		n++
		if j.use != nil && j.use.CostUSD != nil {
			spent += *j.use.CostUSD
			known = true
		}
		r := m.jobRow(j)
		r.cells = append(r.cells[:4], r.cells[5], cell{s: j.end.Local().Format("15:04"), c: t.Muted})
		out = append(out, r)
	}
	flush()
	return out
}

// jobRow is a finished run's cells (issue, title, PR, result, took, cost) and its modal.
func (m Model) jobRow(j *job) row {
	t := m.th
	took := "-"
	if !j.start.IsZero() && j.end.After(j.start) {
		took = dur(j.end.Sub(j.start))
	}
	c := map[string]color.Color{"merged": t.Ok, "ready": t.Accent, "closed": t.Muted, "blocked": t.Err, "changes requested": t.Warn}[j.result]
	issue := or(j.issue)
	if issue == "-" {
		issue = j.item
	}
	pr := shortPR(or(j.pr))
	return row{cells: []cell{{s: issue, c: t.Text, bold: true}, {s: or(j.title), c: t.Text}, {s: pr, c: t.Accent},
		{s: j.result, c: c, bold: true}, {s: took, c: t.Muted}, {s: costOf(j.use), c: t.Muted}},
		url: j.pr, copy: firstNonDash(j.pr, j.batch+"/"+j.item), title: issue + " · " + or(j.title), chip: j.result, chipC: c,
		detail: [][2]string{{"issue", issue}, {"title", or(j.title)}, {"batch", j.batch}, {"item", j.item}, {"pr", or(j.pr)},
			{"result", j.result}, {"started", stampOr(j.start)}, {"finished", stampOr(j.end)}, {"took", took}, {"usage", usageOf(j.use)}}}
}

// costOf is a run's reported cost, "-" when unknown (never estimated).
func costOf(u *usage.Usage) string {
	if u == nil {
		return "-"
	}
	return usage.Cost(u.CostUSD)
}

func usageOf(u *usage.Usage) string {
	if u == nil {
		return "-"
	}
	return u.String()
}

func stampOr(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Local().Format("2006-01-02 15:04")
}
