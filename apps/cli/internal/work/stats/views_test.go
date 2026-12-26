package stats

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/tasks"
)

var fixedNow = time.Date(2026, 11, 23, 15, 0, 0, 0, time.UTC)

func TestBuildDemoFillsEveryView(t *testing.T) {
	r := Build(Demo(fixedNow))
	if len(r.Views) != len(Names) {
		t.Fatalf("%d views, want %d", len(r.Views), len(Names))
	}
	for i, v := range r.Views {
		if v.Name != Names[i] || v.Meaning == "" || len(v.Cols) == 0 {
			t.Errorf("view %d: %+v", i, v.Name)
		}
		if len(v.Rows) == 0 {
			t.Errorf("%s: no rows in the demo", v.Name)
		}
		for _, row := range v.Rows {
			if len(row.Cells) != len(v.Cols) {
				t.Fatalf("%s: row %q has %d cells, want %d", v.Name, row.Cells, len(row.Cells), len(v.Cols))
			}
		}
	}
	if !r.Demo || r.Repo != "smithy" {
		t.Errorf("report head: %+v", r)
	}
}

func TestDecisionsListWaitingFirst(t *testing.T) {
	s := Demo(fixedNow)
	s.Waiting = []Waiting{{ID: "q1", Question: "Ship it?", Session: "s1"}}
	rows := needRows(s)
	if len(rows) < 4 || rows[0].Cells[1] != "Answer: Ship it?" || rows[0].Tone != "warn" {
		t.Fatalf("first row %+v", rows[0])
	}
	if !strings.HasPrefix(rows[1].Cells[1], "Keep this decision? ") || rows[1].Cells[3] != "smithy decisions confirm 1" {
		t.Fatalf("decision row %+v", rows[1])
	}
}

func TestReviewHintUsesTheGatedMerge(t *testing.T) {
	s := Demo(fixedNow)
	found := false
	for _, r := range needRows(s) {
		if r.Cells[0] == "review" {
			found = true
			if !strings.HasPrefix(r.Cells[3], "smithy pr merge ") {
				t.Fatalf("review hint %q bypasses smithy pr merge's green gate", r.Cells[3])
			}
		}
	}
	if !found {
		t.Fatal("demo has no review row")
	}
}

func TestHistoryGroupsPastDays(t *testing.T) {
	cost := 1.25
	day := func(d, h int) time.Time {
		return fixedNow.AddDate(0, 0, -d).Truncate(24 * time.Hour).Add(time.Duration(h) * time.Hour)
	}
	es := []events.Event{
		{T: day(12, 9), Kind: "launched", Source: "linear", ID: "TES-1", Batch: "a", Item: "01", Detail: "Old fix"},
		{T: day(12, 10), Kind: "usage", Batch: "a", Item: "01", Usage: &usage.Usage{CostUSD: &cost}},
		{T: day(12, 11), Kind: "merged", Batch: "a", Item: "01", PR: "https://github.com/o/r/pull/3"},
		{T: day(2, 9), Kind: "launched", Source: "github", ID: "#7", Batch: "b", Item: "02", Detail: "Blocked thing"},
		{T: day(2, 12), Kind: "stage", Batch: "b", Item: "02", Detail: "blocked"},
		{T: day(0, 9), Kind: "launched", Source: "github", ID: "#8", Batch: "c", Item: "03", Detail: "Today"},
		{T: day(0, 10), Kind: "merged", Batch: "c", Item: "03", PR: "https://github.com/o/r/pull/4"},
	}
	var got []string
	for _, r := range historyRows(Snapshot{At: fixedNow, Events: es}) {
		got = append(got, strings.Join(r.Cells, "|"))
	}
	want := []string{
		"2026-11-21|1 finished||||Sat",
		"#7|Blocked thing|-|blocked|-|12:00",
		"2026-11-11|1 finished · $1.25||||Wed",
		"TES-1|Old fix|#3|merged|$1.25|11:00",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("history:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestCountsByStage(t *testing.T) {
	s := Snapshot{Batches: []Batch{{Items: []Item{{}, {}, {}, {}, {}, {}}}}}
	s.Batches[0].Items[0].Stage = "working"
	s.Batches[0].Items[1].Stage, s.Batches[0].Items[1].State = "verify", "ready"
	s.Batches[0].Items[2].Stage, s.Batches[0].Items[2].CI = "verify", "pending"
	s.Batches[0].Items[3].Stage, s.Batches[0].Items[3].State, s.Batches[0].Items[3].CI = "verify", "pr_open", "-"
	s.Batches[0].Items[4].Stage, s.Batches[0].Items[4].State, s.Batches[0].Items[4].CI = "verify", "pr_open", "green"
	s.Batches[0].Items[5].Stage, s.Batches[0].Items[5].CI = "verify", "red"
	if w, _, _, r, ci := Counts(s); w != 1 || r != 2 || ci != 2 {
		t.Fatalf("counts %d %d %d: a PR with no CI yet is not ready", w, r, ci)
	}
}

func TestPlanRowsCountTodoTasksWaitingOnABlocker(t *testing.T) {
	ts := []tasks.Task{{File: "a/01-a.md", NN: "01", Status: "doing"}, {File: "a/02-b.md", NN: "02", Status: "todo", Blockers: []string{"01"}},
		{File: "a/03-c.md", NN: "03", Status: "todo"}}
	rs := planRows(Snapshot{Tasks: []TaskList{{Dir: "/p/smithy/v2", Total: 3, Counts: map[string]int{"doing": 1, "todo": 2}, Tasks: ts}}})
	if got := strings.Join(rs[0].Cells, "|"); got != "v2|0/3|1|2|1" {
		t.Fatalf("row %s", got)
	}
}

func TestEmptyViewsSendRowsAsAnEmptyList(t *testing.T) {
	b, err := json.Marshal(Build(Snapshot{At: fixedNow}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `"rows":null`) {
		t.Fatalf("a view sent null rows: %s", b)
	}
}

func TestOverviewCountsCarryThePreviousDay(t *testing.T) {
	h := func(n int) time.Time { return fixedNow.Add(-time.Duration(n) * time.Hour) }
	s := Snapshot{At: fixedNow, First: h(60), Events: []events.Event{
		{T: h(60), Kind: "launched"}, {T: h(40), Kind: "launched"}, {T: h(30), Kind: "launched"}, {T: h(30), Kind: "merged"},
		{T: h(2), Kind: "launched"},
	}}
	got := map[string][2]string{}
	for _, r := range overviewRows(s) {
		got[r.Cells[0]] = [2]string{r.Cells[1], r.Prev}
	}
	if g := got["launched, last 24 hours"]; g != [2]string{"1", "2"} {
		t.Errorf("launched: %q, want 1 now and 2 the day before", g)
	}
	if g := got["done, last 24 hours"]; g != [2]string{"0", "1"} {
		t.Errorf("done: %q, want 0 now and 1 the day before", g)
	}
	if g := got["working"]; g[1] != "" {
		t.Errorf("working has no earlier period, got prev %q", g[1])
	}
}

// A spec run is in Incoming under its own heading and in the day's cap, never among the builds.
func TestSpecsAreNotShownAsBuilds(t *testing.T) {
	base := Snapshot{At: fixedNow, Watcher: Watcher{Today: 1, Cap: 2}}
	text := func(s Snapshot) string {
		b, _ := json.Marshal(Build(s).Views)
		return string(b)
	}
	if got := text(base); strings.Contains(strings.ToLower(got), "spec") {
		t.Errorf("no specs, yet it names them: %s", got)
	}
	s := base
	s.Watcher.Specs = 1
	s.Watcher.Serve.State = "running"
	s.Specs = []auto.SpecIssue{{Source: "linear", ID: "TK-7", Title: "Fix login", Stage: "running", Since: fixedNow.Add(-time.Minute)}, {Source: "linear", ID: "TK-8", Title: "Next", Stage: "waiting", Since: fixedNow}}
	s.Events = []events.Event{{T: fixedNow, Kind: "spec_started", Source: "linear", ID: "TK-7", Detail: "Fix login"}}
	rows := incomingRows(s)
	if len(rows) != 3 || !rows[0].Head || rows[1].Cells[1] != "writing the spec: Fix login" || rows[2].Cells[1] != "waiting for its spec: Next" {
		t.Errorf("incoming = %+v", rows)
	}
	if n := len(agentRows(s)); n != 0 {
		t.Errorf("%d agents", n)
	}
	got := map[string]Row{}
	for _, r := range overviewRows(s) {
		got[r.Cells[0]] = r
	}
	if got["launched today"].Cells[1] != "1 / 2" || got["launched today"].Tone != "warn" || got["specs today"].Cells[1] != "1, in the same daily cap" || got["launched, last 24 hours"].Cells[1] != "0" {
		t.Errorf("overview = %+v", got)
	}
	if r := activityRows(s); r[0].Cells[2] != "TK-7 Fix login" {
		t.Errorf("activity = %+v", r)
	}
}

func TestActivityKeepsLaunchesAmongManyPolls(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	es := []events.Event{{T: now.Add(-20 * time.Hour), Kind: "launched", ID: "TK-1"}}
	for i := 600; i > 0; i-- {
		es = append(es, events.Event{T: now.Add(-time.Duration(i) * time.Minute), Kind: "poll"})
	}
	rows := activityRows(Snapshot{At: now, Events: es})
	last := rows[len(rows)-1]
	if last.Cells[1] != "launched" || len(rows) != maxPolls+1 {
		t.Fatalf("%d rows, the last one %v", len(rows), last.Cells)
	}
	if last.Detail[0] != [2]string{"time", "2026-11-26T16:00:00Z"} {
		t.Errorf("time: %v", last.Detail[0])
	}
}
