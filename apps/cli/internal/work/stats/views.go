package stats

import (
	"cmp"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/tasks"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// Report is what GET /v1/stats returns: every view, already shaped into tables, so the TUI and
// the web render the same rows.
type Report struct {
	At    time.Time `json:"at"`
	Repo  string    `json:"repo"`
	Watch string    `json:"watch"` // watching, paused, stale or not running
	Demo  bool      `json:"demo,omitempty"`
	// Period is what the counts cover, 24h, 7d or 30d, and From when it began. Note says when the
	// record starts later than that, so what came before is not counted.
	Period   string    `json:"period"`
	From     time.Time `json:"from"`
	Note     string    `json:"note,omitempty"`
	Launched []Slot    `json:"launched"` // workers started, over the period
	Sessions Sessions  `json:"sessions"`
	Views    []View    `json:"views"`
	Errors   []string  `json:"errors,omitempty"`
}

// View is one stats view: a name, what it holds, and a table.
type View struct {
	Name    string   `json:"name"`
	Meaning string   `json:"meaning"`
	Cols    []string `json:"cols"`
	Rows    []Row    `json:"rows"`
}

// Row is one table line. Tone colors it (ok, warn, err, accent, muted, or "" for plain text);
// Head marks a section heading row; Detail is what opening the row shows.
type Row struct {
	Cells  []string    `json:"cells"`
	Tone   string      `json:"tone,omitempty"`
	Head   bool        `json:"head,omitempty"`
	URL    string      `json:"url,omitempty"`
	Detail [][2]string `json:"detail,omitempty"`
	Prev   string      `json:"prev,omitempty"` // the same count over the period before, when known
}

// Names are the views in order.
var Names = []string{"Overview", "Agents", "Incoming", "Decisions", "Done", "Activity", "Worktrees", "Plans", "System", "History"}

// meaning is what a view holds and what time it covers, in one sentence.
func meaning(view string, p Period) string {
	last := "in the " + p.Words()
	switch view {
	case "Overview":
		return "What works now, what starts by itself, and what started and merged " + last + "."
	case "Agents":
		return "Every worker there is now: its issue, branch, checks, pull request, age and cost."
	case "Incoming":
		return "Issues waiting to start now, and the newest ones skipped " + last + " and why."
	case "Decisions":
		return "What waits for you now: questions, choices agents made alone, pull requests to review and blocked work."
	case "Done":
		return "Work finished " + last + ": its pull request, how long it took and what it cost."
	case "Activity":
		return "What happened " + last + ", newest first."
	case "Worktrees":
		return "The work folders smithy made that are there now, and which ones nothing uses any more."
	case "Plans":
		return "Task lists and how far they are now. /plans opens each plan."
	case "System":
		return "Versions, folders, keys, notices and accounts, as they are now."
	case "History":
		return "Work finished before today, by day. Always the last 30 days."
	}
	return ""
}

// Build shapes a snapshot into the report.
func Build(s Snapshot) Report {
	s.byItem = byItem(s.Events)
	from := s.Period.Start(s.At)
	r := Report{At: s.At, Repo: s.Repo, Watch: watchWord(s.Watcher), Demo: s.Demo, Errors: s.Errors,
		Period: string(cmp.Or(s.Period, Day)), From: from, Launched: launchedIn(s.Period, s.Events, s.At),
		Sessions: sessionsIn(s.Period, s.Sessions, s.Events, s.At)}
	if s.First.After(from) {
		r.Note = "The record starts on " + s.First.In(s.At.Location()).Format("2 January 2006, 15:04") + ". Nothing before that is counted."
	}
	for _, n := range Names {
		v := View{Name: n, Meaning: meaning(n, s.Period)}
		switch n {
		case "Overview":
			v.Cols, v.Rows = []string{"", ""}, overviewRows(s)
		case "Agents":
			v.Cols, v.Rows = []string{"issue", "title", "repo", "branch", "model", "stage", "CI", "PR", "beat", "age", "cost"}, agentRows(s)
		case "Incoming":
			v.Cols, v.Rows = []string{"issue", "title", "source", "model", "speed", "queued"}, incomingRows(s)
		case "Decisions":
			v.Cols, v.Rows = []string{"", "what", "where", "how"}, needRows(s)
		case "Done":
			v.Cols, v.Rows = []string{"issue", "title", "PR", "result", "took", "cost", "when"}, doneRows(s)
		case "Activity":
			v.Cols, v.Rows = []string{"when", "kind", "what", "where"}, activityRows(s)
			if len(v.Rows) >= maxActivity {
				v.Meaning += fmt.Sprintf(" Only the newest %d.", maxActivity)
			}
		case "Worktrees":
			v.Cols, v.Rows = []string{"folder", "state", "branch", "item", "age", "dirty", "ahead/behind"}, worktreeRows(s)
		case "Plans":
			v.Cols, v.Rows = []string{"plan", "done", "doing", "todo", "blocked"}, planRows(s)
		case "System":
			v.Cols, v.Rows = []string{"", ""}, systemRows(s)
		case "History":
			v.Cols, v.Rows = []string{"issue", "title", "PR", "outcome", "cost", "at"}, historyRows(s)
		}
		if v.Rows == nil {
			v.Rows = []Row{}
		}
		r.Views = append(r.Views, v)
	}
	return r
}

func watchWord(w Watcher) string {
	switch {
	case w.Paused:
		return "paused"
	case w.Alive:
		return "watching"
	case w.Polled:
		return "stale"
	}
	return "not running"
}

// Counts is the workers by card stage: working, waiting, stuck, ready and CI running. A PR
// counts ready only when the warden set its card ready or its CI is green: no CI yet is never
// ready, it counts with CI running.
func Counts(s Snapshot) (working, waiting, stuck, ready, ciRunning int) {
	for _, b := range s.Batches {
		for _, it := range b.Items {
			switch it.Stage {
			case "working", "starting":
				working++
			case "waiting":
				waiting++
			case "stuck", "decide":
				stuck++
			case "verify":
				switch {
				case it.CI == "red" || it.CI == "fail" || it.CI == "failure":
				case it.State == "ready" || ciWord(it.CI) == "green":
					ready++
				default:
					ciRunning++
				}
			}
		}
	}
	return
}

func kv(k, v, tone string) Row { return Row{Cells: []string{k, v}, Tone: tone} }

// prev sets a count row's value over the period before it.
func prev(r Row, n int) Row { r.Prev = fmt.Sprint(n); return r }

func head(s string) Row { return Row{Cells: []string{s, ""}, Head: true} }

func overviewRows(s Snapshot) []Row {
	w := s.Watcher
	tone := map[string]string{"watching": "ok", "paused": "warn", "stale": "warn"}[watchWord(w)]
	poll := "never"
	if w.Polled {
		poll = text.Ago(s.At.Sub(w.LastPoll))
	}
	hours := "any time"
	if w.Hours != "" {
		hours = w.Hours
	}
	capTone := ""
	if w.Cap > 0 && w.Today+w.Specs >= w.Cap {
		capTone = "warn"
	}
	out := []Row{head("Watcher"),
		kv("state", watchWord(w), tone),
		kv("sources", or(strings.Join(w.Sources, ", ")), ""),
		kv("last poll", poll, "muted"),
		kv("hours", hours, "muted"),
		kv("launched today", fmt.Sprintf("%d / %d", w.Today, w.Cap), capTone)}
	if w.Specs > 0 {
		out = append(out, kv("specs today", fmt.Sprintf("%d, in the same daily cap", w.Specs), capTone))
	}
	if w.Spend != nil {
		sp := w.Spend[len(w.Spend)-1]
		v := usage.Cost(&sp)
		if w.SpendCap != nil {
			v += " / " + usage.Cost(w.SpendCap)
		}
		out = append(out, kv("spend today", v, ""))
	}
	from, last := s.Period.Start(s.At), s.Period.Words()
	es := within(s.Events, from, s.At)
	launched, done := kv("launched, "+last, fmt.Sprint(launches(es)), ""), kv("done, "+last, fmt.Sprint(doneIn(es)), "")
	if a, b := s.Period.before(s.At); !s.First.IsZero() && !s.First.After(a) { // the record holds the period before too
		es := within(s.Events, a, b)
		launched, done = prev(launched, launches(es)), prev(done, doneIn(es))
	}
	working, waiting, stuck, ready, ci := Counts(s)
	out = append(out, head("Workers"),
		kv("working", fmt.Sprint(working), "accent"),
		kv("waiting", fmt.Sprint(waiting), ""),
		kv("stuck", fmt.Sprint(stuck), map[bool]string{true: "err"}[stuck > 0]),
		kv("ready", fmt.Sprint(ready), map[bool]string{true: "ok"}[ready > 0]),
		kv("CI running", fmt.Sprint(ci), ""),
		launched, done)
	out = append(out, head("CI, "+last))
	runs := ciRuns(s.Events, from)
	if len(runs) == 0 {
		out = append(out, kv("runs", "no CI results", "muted"))
	} else {
		green := 0
		var took []time.Duration
		for _, r := range runs {
			if r.green {
				green++
			}
			if r.took > 0 {
				took = append(took, r.took)
			}
		}
		rate := green * 100 / len(runs)
		t := "ok"
		if rate < 80 {
			t = "warn"
		}
		if rate < 50 {
			t = "err"
		}
		out = append(out, kv("green", fmt.Sprintf("%d%% of %s", rate, text.Plural(len(runs), "run", "runs")), t),
			kv("CI time", fmt.Sprintf("median %s, slowest 10%% %s", Dur(percentile(took, 0.5)), Dur(percentile(took, 0.9))), ""))
	}
	toReady, toMerge := leadTimes(s.Events, from)
	lead := func(ds []time.Duration) string {
		if len(ds) == 0 {
			return "nothing got there"
		}
		return fmt.Sprintf("median %s, slowest 10%% %s, %s", Dur(percentile(ds, 0.5)), Dur(percentile(ds, 0.9)), text.Plural(len(ds), "item", "items"))
	}
	out = append(out, head("Lead time, "+last), kv("issue → PR ready", lead(toReady), ""), kv("PR ready → merged", lead(toMerge), ""))
	n := len(needRows(s))
	out = append(out, head("Needs you"))
	if n == 0 {
		out = append(out, kv("waiting", "nothing needs you", "ok"))
	} else {
		out = append(out, kv("waiting", text.Plural(n, "item waits", "items wait")+" for you, in Decisions", "warn"))
	}
	return out
}

func items(s Snapshot) []Item {
	var out []Item
	for _, b := range s.Batches {
		out = append(out, b.Items...)
	}
	return out
}

func beatAge(s Snapshot, it Item) (time.Duration, bool) {
	b := it.LastBeat
	if b == "" && it.Updated != nil {
		b = *it.Updated
	}
	if tm, err := time.Parse(time.RFC3339, b); err == nil {
		return s.At.Sub(tm), true
	}
	return 1 << 62, false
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

func stageTone(st string) string {
	switch st {
	case "ready", "merged":
		return "ok"
	case "pr_open", "checking", "building":
		return "accent"
	case "blocked":
		return "err"
	}
	return "muted"
}

func ciWord(s string) string {
	switch s {
	case "green", "pass", "success":
		return "green"
	case "red", "fail", "failure":
		return "red"
	case "pending", "running", "queued", "in_progress":
		return "running"
	}
	return "-"
}

// byItem groups what happened by batch item ("batch/item") and by queued issue ("queued:id"), in
// order, so a report over many items reads the events once.
func byItem(es []events.Event) map[string][]events.Event {
	out := map[string][]events.Event{}
	for _, e := range es {
		if e.Kind == "queued" {
			out["queued:"+e.ID] = append(out["queued:"+e.ID], e)
		} else if e.Item != "" {
			out[e.Batch+"/"+e.Item] = append(out[e.Batch+"/"+e.Item], e)
		}
	}
	return out
}

func timeline(s Snapshot, it Item) [][2]string {
	var es []events.Event
	if it.Source != "" {
		es = append(es, s.byItem["queued:"+it.Source]...)
	}
	es = append(es, s.byItem[it.Batch+"/"+it.ID]...)
	sort.SliceStable(es, func(i, j int) bool { return es[i].T.Before(es[j].T) })
	var out [][2]string
	for _, e := range es {
		what := e.Kind
		if e.Detail != "" && e.Kind != "queued" && e.Kind != "launched" {
			what += " " + e.Detail
		}
		out = append(out, [2]string{e.T.In(s.At.Location()).Format("15:04"), what})
	}
	return out
}

func itemDetail(s Snapshot, it Item) [][2]string {
	beat := "-"
	if d, ok := beatAge(s, it); ok {
		beat = text.Ago(d)
	}
	d := [][2]string{{"batch", it.Batch}, {"item", it.ID}, {"title", or(it.Title)}, {"issue", or(it.Source)}, {"repo", or(it.Repo)},
		{"branch", or(it.Branch)}, {"worktree", or(it.Worktree)}, {"stage", stageOf(it)}, {"state", it.State},
		{"phase", it.Phase}, {"model", it.Model}, {"speed", or(it.Speed)}, {"ci", it.CI}, {"pr", it.PR},
		{"last beat", beat}, {"note", or(it.Text)}, {"usage", usageOf(it.Usage)}}
	for i, e := range timeline(s, it) {
		k := ""
		if i == 0 {
			k = "timeline"
		}
		d = append(d, [2]string{k, e[0] + "  " + e[1]})
	}
	lines := it.LogTail
	if it.Log != "" && !s.Demo {
		lines = tail(it.Log, 15)
	}
	for i, l := range lines {
		k := ""
		if i == 0 {
			k = "log"
		}
		d = append(d, [2]string{k, l})
	}
	return d
}

func agentRows(s Snapshot) []Row {
	its := items(s)
	sort.SliceStable(its, func(i, j int) bool {
		return indexOf(stageOrder, stageOf(its[i])) < indexOf(stageOrder, stageOf(its[j]))
	})
	var out []Row
	if sv := s.Watcher.Serve; sv.SessionOn && sv.SessionPID > 0 {
		elapsed := "-"
		if !sv.SessionAt.IsZero() {
			elapsed = Dur(s.At.Sub(sv.SessionAt))
		}
		out = append(out, Row{Cells: []string{"serve", fmt.Sprintf("orchestrator · %s · pid %d", or(sv.Agent), sv.SessionPID), "-", "-", "-", "orchestrator", "-", "-", "-", elapsed, "-"},
			Tone: "accent", Detail: [][2]string{{"kind", "orchestrator"}, {"agent", or(sv.Agent)}, {"pid", fmt.Sprint(sv.SessionPID)}, {"elapsed", elapsed},
				{"task dir", or(layout.Tilde(sv.SessionDir))}, {"session log", or(layout.Tilde(sv.SessionLog))}}})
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
		beat := "-"
		if d, ok := beatAge(s, it); ok {
			beat = text.Ago(d)
		}
		out = append(out, Row{Cells: []string{issue, or(it.Title), or(it.Repo), or(branch), it.Model, st, ciWord(it.CI), ShortPR(it.PR), beat, it.Age, costOf(it.Usage)},
			Tone: stageTone(st), URL: webURL(it.PR), Detail: itemDetail(s, it)})
	}
	return out
}

func indexOf(l []string, s string) int {
	for i, x := range l {
		if x == s {
			return i
		}
	}
	return len(l)
}

func incomingRows(s Snapshot) []Row {
	var out []Row
	for _, q := range s.Queue {
		out = append(out, Row{Cells: []string{q.ID, q.Title, q.Source, or(q.Model), or(q.Speed), text.Ago(s.At.Sub(q.QueuedAt))}, URL: webURL(q.URL),
			Detail: [][2]string{{"source", q.Source}, {"issue", q.ID}, {"title", q.Title}, {"queued", q.QueuedAt.In(s.At.Location()).Format("2006-01-02 15:04")}, {"url", q.URL}, {"text", q.Body}}})
	}
	if len(s.Specs) > 0 {
		out = append(out, Row{Cells: []string{"Specs", "", "", "", "", ""}, Head: true})
	}
	for _, sp := range s.Specs {
		doing := sp.Doing(s.Watcher.Serve)
		out = append(out, Row{Cells: []string{sp.ID, doing + ": " + sp.Title, sp.Source, "-", "-", text.Ago(s.At.Sub(sp.Since))}, URL: webURL(sp.URL),
			Detail: [][2]string{{"source", sp.Source}, {"issue", sp.ID}, {"title", sp.Title}, {"state", doing}, {"status", sp.Status}, {"since", sp.Since.In(s.At.Location()).Format("2006-01-02 15:04")}, {"url", sp.URL}}})
	}
	skipped := false
	es := within(s.Events, s.Period.Start(s.At), s.At)
	for i := len(es) - 1; i >= 0 && len(out) < 60; i-- {
		e := es[i]
		if e.Kind != "skipped" {
			continue
		}
		if !skipped {
			out = append(out, Row{Cells: []string{"Skipped", "", "", "", "", ""}, Head: true})
			skipped = true
		}
		reason, title, _ := strings.Cut(e.Detail, ": ")
		out = append(out, Row{Cells: []string{e.ID, title, e.Source, "-", "-", text.Ago(s.At.Sub(e.T))}, Tone: "muted",
			Detail: [][2]string{{"issue", e.Source + " " + e.ID}, {"title", title}, {"why", reason}, {"seen", e.T.In(s.At.Location()).Format("2006-01-02 15:04")}}})
	}
	return out
}

func needRows(s Snapshot) []Row {
	var out []Row
	for _, d := range s.Waiting {
		from := "a workflow or warden"
		if d.Session != "" {
			from = "session " + d.Session
		}
		det := [][2]string{{"question", d.Question}, {"from", from}}
		if len(d.Options) > 0 {
			det = append(det, [2]string{"options", strings.Join(d.Options, " · ")})
		}
		out = append(out, Row{Cells: []string{"answer", "Answer: " + d.Question, from, "answer it in its session"}, Tone: "warn", Detail: det})
	}
	for n, d := range s.Decisions {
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
		chip, tone, what := "decide", "warn", "Keep this decision? "+q
		if rejected != "" {
			chip, tone, what = "rejected", "err", "Rejected, waiting for the agent: "+q
		}
		det := [][2]string{{"question", question}, {"decided", or(choice)}, {"by", by}, {"why", or(why)}}
		if ref != "" {
			det = append(det, [2]string{"ref", ref})
		}
		if rejected != "" {
			det = append(det, [2]string{"you said", rejected})
		}
		out = append(out, Row{Cells: []string{chip, what, "decided by " + by, fmt.Sprintf("smithy decisions confirm %d", n+1)}, Tone: tone, URL: webURL(ref), Detail: det})
	}
	for _, it := range items(s) {
		switch st := stageOf(it); st {
		case "ready", "pr_open":
			if st == "pr_open" && it.CI != "green" {
				continue
			}
			out = append(out, Row{Cells: []string{"review", "Review PR " + ShortPR(it.PR) + ": " + or(it.Title), it.Batch + "/" + it.ID, "smithy pr merge " + it.PR},
				Tone: "ok", URL: webURL(it.PR), Detail: itemDetail(s, it)})
		case "blocked":
			out = append(out, Row{Cells: []string{"blocked", "Unblock " + it.ID + ": " + or(it.Text), it.Batch + "/" + it.ID, "smithy cards set " + it.Batch + " " + it.ID + " state=working"},
				Tone: "err", URL: webURL(it.PR), Detail: itemDetail(s, it)})
		}
	}
	return out
}

// maxActivity and maxPolls are how many rows Activity keeps.
const maxActivity, maxPolls = 500, 50

func activityRows(s Snapshot) []Row {
	from := s.Period.Start(s.At)
	es := within(s.Events, from, s.At)
	if len(s.Events) == 0 {
		for i := len(s.Activity) - 1; i >= 0; i-- {
			a := s.Activity[i]
			if a.At.Before(from) || a.At.After(s.At) {
				continue
			}
			es = append(es, events.Event{T: a.At, Kind: a.Kind, Detail: a.Text, PR: a.URL})
		}
	}
	var out []Row
	polls, others := 0, 0
	for i := len(es) - 1; i >= 0; i-- {
		e := es[i]
		// The watcher polls every few minutes: only the newest polls show, so they push nothing else
		// out.
		switch e.Kind {
		case "poll":
			if polls++; polls > maxPolls {
				continue
			}
		default:
			if others++; others > maxActivity {
				continue
			}
		}
		what := e.Detail
		switch e.Kind {
		case "queued", "launched", "skipped", "report", "spec_queued", "spec_started", "spec_written", "spec_failed":
			what = strings.TrimSpace(e.ID + " " + e.Detail)
		case "stage", "ci", "merged":
			what = e.Item + " " + e.Detail
			if e.PR != "" {
				what += " " + ShortPR(e.PR)
			}
		}
		where := e.Source
		if e.Batch != "" {
			where = e.Batch
		}
		out = append(out, Row{Cells: []string{text.Ago(s.At.Sub(e.T)), e.Kind, what, where}, Tone: kindTone(e.Kind, e.Detail), URL: webURL(e.PR),
			Detail: [][2]string{{"time", e.T.Format(time.RFC3339)}, {"kind", e.Kind}, {"what", what}, {"source", or(e.Source)},
				{"issue", or(e.ID)}, {"batch", or(e.Batch)}, {"item", or(e.Item)}, {"pr", or(e.PR)}}})
	}
	return out
}

func kindTone(k, detail string) string {
	switch k {
	case "poll", "skipped":
		return "muted"
	case "queued", "launched", "spec_queued", "spec_started":
		return "accent"
	case "spec_failed":
		return "err"
	case "ci":
		return map[string]string{"green": "ok", "red": "err", "running": "accent"}[ciWord(detail)]
	case "merged", "report", "spec_written":
		return "ok"
	case "stage":
		switch detail {
		case "needs_decision":
			return "warn"
		case "blocked", "failed":
			return "err"
		}
		return "accent"
	}
	return ""
}

func worktreeRows(s Snapshot) []Row {
	var out []Row
	for _, w := range s.Worktrees {
		dirty, state, tone := "clean", "live", ""
		if w.Dirty {
			dirty, tone = "dirty", "warn"
		}
		if w.Orphan {
			state, tone = "orphaned", "warn"
		}
		age := "-"
		if w.Age > 0 {
			age = text.Ago(w.Age)
		}
		d := [][2]string{{"path", w.Path}, {"remove", "git worktree remove " + w.Path}}
		for i, l := range w.Status {
			k := ""
			if i == 0 {
				k = "git status"
			}
			d = append(d, [2]string{k, l})
		}
		out = append(out, Row{Cells: []string{filepath.Base(w.Path), state, or(w.Branch), or(w.Item), age, dirty, fmt.Sprintf("%d↑ %d↓", w.Ahead, w.Behind)}, Tone: tone, Detail: d})
	}
	return out
}

func planRows(s Snapshot) []Row {
	var out []Row
	for _, tl := range s.Tasks {
		tone := ""
		if tl.Counts["doing"] > 0 {
			tone = "warn"
		} else if tl.Total > 0 && tl.Counts["done"] == tl.Total {
			tone = "ok"
		}
		d := [][2]string{{"dir", tl.Dir}}
		for _, st := range statuses(tl.Counts) {
			d = append(d, [2]string{st, fmt.Sprint(tl.Counts[st])})
		}
		blocked := tl.Counts["blocked"] + tl.Counts["todo"] - len(tasks.Unblocked(tl.Tasks))
		out = append(out, Row{Cells: []string{filepath.Base(tl.Dir), fmt.Sprintf("%d/%d", tl.Counts["done"], tl.Total),
			fmt.Sprint(tl.Counts["doing"]), fmt.Sprint(tl.Counts["todo"]), fmt.Sprint(blocked)}, Tone: tone, Detail: d})
	}
	return out
}

func systemRows(s Snapshot) []Row {
	sy := s.System
	out := []Row{head("Versions"), kv("binary", or(sy.Binary), ""), kv("skills", or(sy.Skills), map[bool]string{true: "err"}[sy.Skills != "-" && sy.Skills != sy.Binary]),
		head("Serve")}
	sv := s.Watcher.Serve
	state := or(sv.State)
	out = append(out, kv("state", state, map[string]string{"running": "ok", "stale": "warn"}[sv.State]))
	if sv.SessionLog != "" {
		out = append(out, kv("session log", layout.Tilde(sv.SessionLog), "muted"))
	}
	out = append(out, head("Paths"), kv("home", or(sy.Home), ""), kv("events", or(sy.Events), ""), head("Keys"))
	if len(sy.Auth) == 0 {
		out = append(out, kv("keys", "none stored", "muted"))
	}
	for _, a := range sy.Auth {
		k, v, _ := strings.Cut(a, " ")
		out = append(out, kv(k, v, ""))
	}
	out = append(out, head("Notify"))
	for _, l := range sy.Notify {
		k, v, _ := strings.Cut(strings.TrimSpace(l), " ")
		out = append(out, kv(k, strings.TrimSpace(v), ""))
	}
	if len(sy.Pool) > 0 {
		out = append(out, head("Pool"))
	}
	for _, p := range sy.Pool {
		tone := map[string]string{"ok": "ok", "limited": "warn"}[p.Status]
		out = append(out, kv(text.Clean(p.Name), fmt.Sprintf("%s · %s · resets %s · %d runs · %s", p.Harness, p.Status, p.Resets, p.Runs, usage.Cost(p.Cost)), tone))
	}
	if len(sy.Err) > 0 {
		out = append(out, head("Errors"))
		for _, e := range sy.Err {
			out = append(out, kv("error", e, "err"))
		}
	}
	return out
}

// job is one finished run: what started it, how it ended, its PR and its reported usage.
type job struct {
	issue, title, pr, result, batch, item string
	start, end                            time.Time
	use                                   *usage.Usage
}

// doneJobs is the runs that finished since from, newest first; what started them may be older. With
// cards, the finished cards the events lack too.
func doneJobs(s Snapshot, from time.Time, cards bool) []*job {
	used := map[string]*usage.Usage{}
	titles := map[string]string{}
	issues := map[string]string{}
	starts := map[string]time.Time{}
	jobs := map[string]*job{}
	var order []string
	for _, e := range s.Events {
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
			switch e.Kind {
			case "merged":
				res = "merged"
			case "outcome":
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
	known := map[string]Item{}
	for _, it := range items(s) {
		k := it.Batch + "/" + it.ID
		known[k] = it
		if cards {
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
		if j.end.Before(from) || j.end.After(s.At) {
			continue
		}
		j.issue, j.title, j.start, j.use = issues[k], titles[k], starts[k], used[k]
		if j.title == "" {
			j.title = known[k].Title
		}
		if j.use == nil {
			j.use = known[k].Usage
		}
		js = append(js, j)
	}
	sort.SliceStable(js, func(a, b int) bool { return js[a].end.After(js[b].end) })
	return js
}

func resultTone(r string) string {
	return map[string]string{"merged": "ok", "ready": "accent", "closed": "muted", "blocked": "err", "changes requested": "warn"}[r]
}

func jobRow(j *job, loc *time.Location) Row {
	took := "-"
	if !j.start.IsZero() && j.end.After(j.start) {
		took = Dur(j.end.Sub(j.start))
	}
	issue := or(j.issue)
	if issue == "-" {
		issue = j.item
	}
	return Row{Cells: []string{issue, or(j.title), ShortPR(or(j.pr)), j.result, took, costOf(j.use)}, Tone: resultTone(j.result), URL: webURL(j.pr),
		Detail: [][2]string{{"issue", issue}, {"title", or(j.title)}, {"batch", j.batch}, {"item", j.item}, {"pr", or(j.pr)},
			{"result", j.result}, {"started", stampOr(j.start, loc)}, {"finished", stampOr(j.end, loc)}, {"took", took}, {"usage", usageOf(j.use)}}}
}

func doneRows(s Snapshot) []Row {
	var out []Row
	for _, j := range doneJobs(s, s.Period.Start(s.At), true) {
		r := jobRow(j, s.At.Location())
		r.Cells = append(r.Cells, text.Ago(s.At.Sub(j.end)))
		out = append(out, r)
	}
	return out
}

// historyRows is past days' finished work, newest day first, each day under a heading row with its
// count and known cost. Today's work stays in Done.
func historyRows(s Snapshot) []Row {
	loc, today := s.At.Location(), midnight(s.At, 0)
	var out []Row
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
		out[head].Cells[1] = sum
	}
	day := ""
	for _, j := range doneJobs(s, Month.Start(s.At), false) {
		if !j.end.Before(today) {
			continue
		}
		if d := j.end.In(loc).Format("2006-01-02 Mon"); d != day {
			flush()
			day, n, spent, known = d, 0, 0, false
			head = len(out)
			out = append(out, Row{Cells: []string{d[:10], "", "", "", "", d[11:]}, Head: true})
		}
		n++
		if j.use != nil && j.use.CostUSD != nil {
			spent += *j.use.CostUSD
			known = true
		}
		r := jobRow(j, loc)
		r.Cells = append(r.Cells[:4], r.Cells[5], j.end.In(loc).Format("15:04"))
		out = append(out, r)
	}
	flush()
	return out
}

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

func stampOr(t time.Time, loc *time.Location) string {
	if t.IsZero() {
		return "-"
	}
	return t.In(loc).Format("2006-01-02 15:04")
}

func webURL(u string) string {
	if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
		return u
	}
	return ""
}

// Dur is a short duration: 42s, 7m, 3h05m.
func Dur(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}

// ShortPR is a PR URL as #N.
func ShortPR(pr string) string {
	if i := strings.LastIndex(pr, "/pull/"); i >= 0 {
		return "#" + pr[i+len("/pull/"):]
	}
	return pr
}
