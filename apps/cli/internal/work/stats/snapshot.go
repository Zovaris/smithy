// Package stats reads the forge's state (the auto watcher, warden batches, task lists, events and
// pending decisions) and shapes it into the read-only views the harness shows under /stats and the
// web's Stats screen. The daemon serves them at GET /v1/stats and adds the questions it holds.
package stats

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/cards"
	"github.com/Zovaris/smithy/apps/cli/internal/work/decisions"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
	"github.com/Zovaris/smithy/apps/cli/internal/work/tasks"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// Snapshot is everything the dashboard shows, read at one moment.
type Snapshot struct {
	At        time.Time // its zone is the one days are counted in
	Period    Period    // what the counts cover; the caller sets it
	Watcher   Watcher
	Queue     []auto.Queued
	Specs     []auto.SpecIssue // issues waiting for a spec or getting one
	Batches   []Batch
	Tasks     []TaskList
	Decisions []string
	Waiting   []Waiting // questions waiting on you in the running daemon, as smithy chat shows them
	Worktrees []Worktree
	Activity  []Event
	Events    []events.Event // the last 60 days of ~/.smithy/events.jsonl, oldest first
	First     time.Time      // when the oldest event that log still has happened
	Sessions  []Session      // the daemon's sessions, set by the caller
	Rates     map[string]int // API requests left per source, when the source reports it
	Repo      string
	Demo      bool
	System    System
	Errors    []string

	byItem map[string][]events.Event // Events of a batch item, and of an issue while it was queued
}

// Waiting is one question an agent waits on you to answer, as the daemon holds it.
type Waiting struct {
	ID, Question, Session string
	Options               []string
	Asked                 time.Time
}

// Worktree is one git worktree of a repo that has batch items.
type Worktree struct {
	Path, Branch, Item string
	Age                time.Duration
	Dirty, Orphan      bool
	Ahead, Behind      int
	Status             []string // git status --short, first lines
}

// Event is one Activity line.
type Event struct {
	At         time.Time
	Kind, Text string
	URL        string
}

// Watcher is the auto watcher's health and limits.
type Watcher struct {
	Alive    bool
	Polled   bool
	Sources  []string
	LastPoll time.Time
	Today    int // issues launched
	Specs    int // spec runs, counted in Cap too
	Cap      int
	Hours    string
	OpenNow  bool
	Every    int
	Daily    []int // launches per local day, the last 14 days, oldest first
	Hourly   []int // launches per hour today, 0..23
	Paused   bool
	Team     string
	Serve    auto.ServeStatus
	Spend    []float64 // reported agent cost per local day, the last 7 days, today last; nil when none reported
	SpendCap *float64  // auto.max_cost_per_day; nil when unset
}

// Batch is one warden batch and its items.
type Batch struct {
	Name  string
	Items []Item
}

// Item is one batch item: the card row plus the item's title and model tier.
type Item struct {
	cards.Row
	Batch, Title, Model      string
	Repo, Speed              string
	LogTail                  []string // demo only: the log lines, when there is no log file
	Source, Branch, Worktree string
	LastBeat, Log            string
	Card                     [][2]string // every card field, sorted by name
}

// TaskList is one task dir with its count per status.
type TaskList struct {
	Dir    string
	Total  int
	Counts map[string]int
	Tasks  []tasks.Task
	Text   map[string]string // demo only: task file text by file name
}

var (
	taskDirs      = tasks.Dirs
	readEvents    = events.Read
	scanWorktrees = worktrees
	repoName      = sync.OnceValue(func() string {
		out, err := ghx.Git(ghx.Exec{}, "", "rev-parse", "--show-toplevel")
		if err != nil {
			return "-"
		}
		return filepath.Base(out)
	})
	decisionsFile    = sync.OnceValue(decisions.File)
	pendingDecisions = func() ([]string, error) { return decisions.PendingIn(decisionsFile()) }
)

// maxEvents is how many events a snapshot holds, the newest.
const maxEvents = 60000

// Load reads the snapshot from local files, days counted in now's zone; a part that fails to read is left empty and named in
// Errors. Waiting is left to the caller, the daemon that holds the questions.
func Load(now time.Time) Snapshot {
	snap := Snapshot{At: now}
	s, err := auto.LoadSettings()
	if err != nil {
		snap.Errors = append(snap.Errors, "settings: "+err.Error())
	}
	st, err := auto.Load()
	if err != nil {
		snap.Errors = append(snap.Errors, "auto state: "+err.Error())
		st = &auto.State{}
	}
	// The daily cap and the hours follow the machine's own day, whatever zone the reader is in.
	today := now.Local()
	w := Watcher{Sources: s.Sources, Cap: s.MaxPerDay, Hours: s.Hours, Every: s.Every, Paused: s.Paused,
		Team:  config.Get("linear.team", ""),
		Today: len(st.Launched[today.Format("2006-01-02")]), Specs: st.SpecRuns[today.Format("2006-01-02")]}
	w.OpenNow, _ = auto.InHours(s.Hours, today)
	for d := 13; d >= 0; d-- {
		w.Daily = append(w.Daily, len(st.Launched[today.AddDate(0, 0, -d).Format("2006-01-02")]))
	}
	w.Hourly = make([]int, 24)
	for _, l := range st.Launched[today.Format("2006-01-02")] {
		if !l.At.IsZero() {
			w.Hourly[l.At.Local().Hour()]++
		}
	}
	for _, p := range st.LastPoll {
		if p.After(w.LastPoll) {
			w.LastPoll, w.Polled = p, true
		}
	}
	w.Alive = w.Polled && now.Sub(w.LastPoll) <= time.Duration(3*s.Every)*time.Second
	w.Serve = auto.ServeOf(now)
	w.Serve.Agent, w.Serve.SessionLog, w.Serve.Loop, w.Serve.SessionDir = text.Clean(w.Serve.Agent), text.Clean(w.Serve.SessionLog), text.Clean(w.Serve.Loop), text.Clean(w.Serve.SessionDir)
	snap.Watcher = w
	snap.Queue, snap.Specs = st.Queue, st.ActiveSpecs()

	for _, name := range cards.Batches() {
		rows, err := cards.Rows(name)
		if err != nil {
			continue
		}
		meta, repo := itemMeta(name)
		b := Batch{Name: name}
		dir := filepath.Join(layout.WardenHome(), name)
		for _, r := range rows {
			m := meta[r.ID]
			model := m.Model
			if model == "" {
				model = m.Route
			}
			it := Item{Row: r, Batch: name, Title: m.Title, Model: or(model), Speed: or(m.Speed), Repo: or(repo), Source: m.Source, Branch: m.Branch,
				Worktree: m.Worktree, Log: filepath.Join(dir, r.ID+".log")}
			card := readCard(filepath.Join(dir, r.ID+".json"))
			for k, v := range card {
				it.Card = append(it.Card, [2]string{k, fmt.Sprint(v)})
			}
			sort.Slice(it.Card, func(i, j int) bool { return it.Card[i][0] < it.Card[j][0] })
			if v, ok := card["last_beat"].(string); ok {
				it.LastBeat = v
			}
			if v, ok := card["branch"].(string); ok && it.Branch == "" {
				it.Branch = v
			}
			if v, ok := card["worktree"].(string); ok && it.Worktree == "" {
				it.Worktree = v
			}
			b.Items = append(b.Items, it)
		}
		snap.Batches = append(snap.Batches, b)
	}

	for _, dir := range taskDirs() {
		ts := tasks.Load(dir)
		tl := TaskList{Dir: dir, Total: len(ts), Counts: map[string]int{}, Tasks: ts}
		for _, t := range ts {
			tl.Counts[t.Status]++
		}
		snap.Tasks = append(snap.Tasks, tl)
	}

	snap.Worktrees = scanWorktrees(snap.Batches, now)
	snap.Activity = activity(st, snap.Batches)
	snap.Rates = st.Rate
	if es, err := readEvents(midnight(now, kept-1), maxEvents); err != nil {
		snap.Errors = append(snap.Errors, "events: "+err.Error())
	} else {
		snap.Events, snap.First = es, events.First()
		if len(es) == maxEvents {
			snap.First = es[0].T
		}
		snap.Watcher.Spend = spendOf(es, today)
	}
	snap.Watcher.SpendCap = s.MaxCostPerDay
	snap.Repo = repoName()
	snap.System = LoadSystem(now)

	if d, err := pendingDecisions(); err != nil {
		snap.Errors = append(snap.Errors, "decisions: "+err.Error())
	} else {
		snap.Decisions = d
	}
	return Sanitize(snap)
}

func cleanAll(l []string) []string {
	for i := range l {
		l[i] = text.Clean(l[i])
	}
	return l
}

// Sanitize cleans every string in the snapshot.
func Sanitize(s Snapshot) Snapshot {
	s.Watcher.Sources = cleanAll(s.Watcher.Sources)
	s.Watcher.Hours = text.Clean(s.Watcher.Hours)
	for i := range s.Queue {
		q := &s.Queue[i]
		q.Source, q.Key, q.ID, q.Title, q.URL, q.Body, q.Model, q.Speed =
			text.Clean(q.Source), text.Clean(q.Key), text.Clean(q.ID), text.Clean(q.Title), text.Clean(q.URL), text.Clean(q.Body), text.Clean(q.Model), text.Clean(q.Speed)
	}
	for i := range s.Batches {
		b := &s.Batches[i]
		b.Name = text.Clean(b.Name)
		for j := range b.Items {
			it := &b.Items[j]
			it.ID, it.Stage, it.State, it.Phase, it.Progress, it.PR, it.CI, it.Age, it.Text, it.Title, it.Model =
				text.Clean(it.ID), text.Clean(it.Stage), text.Clean(it.State), text.Clean(it.Phase), text.Clean(it.Progress), text.Clean(it.PR),
				text.Clean(it.CI), text.Clean(it.Age), text.Clean(it.Text), text.Clean(it.Title), text.Clean(it.Model)
			it.Batch, it.Source, it.Branch, it.Worktree, it.LastBeat, it.Log =
				text.Clean(it.Batch), text.Clean(it.Source), text.Clean(it.Branch), text.Clean(it.Worktree), text.Clean(it.LastBeat), text.Clean(it.Log)
			it.Repo, it.Speed = text.Clean(it.Repo), text.Clean(it.Speed)
			it.LogTail = cleanAll(it.LogTail)
			for k := range it.Card {
				it.Card[k] = [2]string{text.Clean(it.Card[k][0]), text.Clean(it.Card[k][1])}
			}
			if it.Updated != nil {
				u := text.Clean(*it.Updated)
				it.Updated = &u
			}
		}
	}
	for i := range s.Tasks {
		tl := &s.Tasks[i]
		tl.Dir = text.Clean(tl.Dir)
		counts := map[string]int{}
		for k, v := range tl.Counts {
			counts[text.Clean(k)] += v
		}
		tl.Counts = counts
		for j := range tl.Tasks {
			t := &tl.Tasks[j]
			t.File, t.NN, t.Title, t.Status, t.PR = text.Clean(t.File), text.Clean(t.NN), text.Clean(t.Title), text.Clean(t.Status), text.Clean(t.PR)
			t.Blockers = cleanAll(t.Blockers)
		}
		for k, v := range tl.Text {
			tl.Text[k] = strings.Join(cleanAll(strings.Split(v, "\n")), "\n")
		}
	}
	for i := range s.Worktrees {
		w := &s.Worktrees[i]
		w.Path, w.Branch, w.Item = text.Clean(w.Path), text.Clean(w.Branch), text.Clean(w.Item)
		w.Status = cleanAll(w.Status)
	}
	for i := range s.Events {
		e := &s.Events[i]
		e.Kind, e.Batch, e.Item, e.Source, e.ID, e.PR, e.Detail = text.Clean(e.Kind), text.Clean(e.Batch), text.Clean(e.Item), text.Clean(e.Source), text.Clean(e.ID), text.Clean(e.PR), text.Clean(e.Detail)
	}
	for i := range s.Sessions {
		s.Sessions[i].Title = text.Clean(s.Sessions[i].Title)
	}
	for i := range s.Activity {
		e := &s.Activity[i]
		e.Kind, e.Text, e.URL = text.Clean(e.Kind), text.Clean(e.Text), text.Clean(e.URL)
	}
	s.Watcher.Team = text.Clean(s.Watcher.Team)
	s.Repo = text.Clean(s.Repo)
	s.Decisions = cleanAll(s.Decisions)
	for i := range s.Waiting {
		d := &s.Waiting[i]
		d.ID, d.Question, d.Session = text.Clean(d.ID), text.Clean(d.Question), text.Clean(d.Session)
		d.Options = cleanAll(append([]string(nil), d.Options...))
	}
	s.Errors = cleanAll(s.Errors)
	return s
}

type meta struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Route    string `json:"route"`
	Model    string `json:"model"`
	Speed    string `json:"speed"`
	Source   string `json:"source"`
	Branch   string `json:"branch"`
	Worktree string `json:"worktree"`
}

func readCard(file string) map[string]any {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(b, &m) != nil {
		return nil
	}
	return m
}

// activity derives the feed from polls, the queue, launches and card updates, newest first.
func activity(st *auto.State, batches []Batch) []Event {
	var ev []Event
	for src, t := range st.LastPoll {
		ev = append(ev, Event{At: t, Kind: "poll", Text: "polled " + src})
	}
	for _, q := range st.Queue {
		if !q.QueuedAt.IsZero() {
			ev = append(ev, Event{At: q.QueuedAt, Kind: "queued", Text: "queued " + q.ID + " " + q.Title, URL: q.URL})
		}
	}
	for _, ls := range st.Launched {
		for _, l := range ls {
			if !l.At.IsZero() {
				to := ""
				if l.Batch != "" {
					to = " → " + l.Batch + "/" + l.Item
				}
				ev = append(ev, Event{At: l.At, Kind: "launched", Text: "launched worker for " + l.ID + to, URL: l.URL})
			}
		}
	}
	for _, b := range batches {
		for _, it := range b.Items {
			if it.Updated == nil {
				continue
			}
			t, err := time.Parse(time.RFC3339, *it.Updated)
			if err != nil {
				continue
			}
			text := b.Name + "/" + it.ID + " " + it.State
			url := ""
			if it.PR != "-" {
				text += " · PR " + ShortPR(it.PR)
				url = it.PR
			}
			if it.CI != "-" {
				text += " · CI " + it.CI
			}
			ev = append(ev, Event{At: t, Kind: it.Stage, Text: text, URL: url})
		}
	}
	sort.SliceStable(ev, func(i, j int) bool { return ev[i].At.After(ev[j].At) })
	if len(ev) > 50 {
		ev = ev[:50]
	}
	return ev
}

var wtCache struct {
	sync.Mutex
	at  time.Time
	key string
	out []Worktree
}

// worktrees lists the git worktrees of every repo that holds a batch item's worktree, cached 10 s.
func worktrees(batches []Batch, now time.Time) []Worktree {
	items := map[string]Item{}
	var paths []string
	for _, b := range batches {
		for _, it := range b.Items {
			if it.Worktree != "" {
				p := filepath.Clean(it.Worktree)
				items[p] = it
				paths = append(paths, p)
			}
		}
	}
	key := strings.Join(paths, "\n")
	wtCache.Lock()
	defer wtCache.Unlock()
	if key == wtCache.key && now.Sub(wtCache.at) < 10*time.Second {
		return wtCache.out
	}
	roots := map[string]bool{}
	for _, p := range paths {
		out, err := ghx.Git(ghx.Exec{}, p, "rev-parse", "--path-format=absolute", "--git-common-dir")
		if err == nil {
			roots[filepath.Dir(out)] = true
		}
	}
	var res []Worktree
	seen := map[string]bool{}
	for root := range roots {
		out, err := (ghx.Exec{}).Output(root, "git", "worktree", "list", "--porcelain")
		if err != nil {
			continue
		}
		var cur *Worktree
		flush := func() {
			if cur != nil && filepath.Clean(cur.Path) != filepath.Clean(root) {
				res = append(res, *cur)
			}
			cur = nil
		}
		for _, l := range strings.Split(string(out), "\n") {
			switch {
			case strings.HasPrefix(l, "worktree "):
				flush()
				cur = &Worktree{Path: strings.TrimPrefix(l, "worktree ")}
			case strings.HasPrefix(l, "branch ") && cur != nil:
				cur.Branch = strings.TrimPrefix(strings.TrimPrefix(l, "branch "), "refs/heads/")
			}
		}
		flush()
	}
	for _, p := range paths {
		if !containsPath(res, p) {
			res = append(res, Worktree{Path: p, Branch: items[p].Branch})
		}
	}
	for i := range res {
		w := &res[i]
		if seen[w.Path] {
			continue
		}
		seen[w.Path] = true
		if it, ok := items[filepath.Clean(w.Path)]; ok {
			w.Item = it.Batch + "/" + it.ID
			switch it.Stage {
			case "merged", "reported", "dropped":
				w.Orphan = true
			}
		} else {
			w.Orphan = true
		}
		if fi, err := os.Stat(w.Path); err == nil {
			w.Age = now.Sub(fi.ModTime())
			if out, err := (ghx.Exec{}).Output(w.Path, "git", "rev-list", "--left-right", "--count", "@{upstream}...HEAD"); err == nil {
				_, _ = fmt.Sscan(string(out), &w.Behind, &w.Ahead)
			}
			if out, err := (ghx.Exec{}).Output(w.Path, "git", "status", "--short"); err == nil {
				lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
				if lines[0] != "" {
					w.Dirty = true
					w.Status = lines[:min(len(lines), 12)]
				}
			}
		} else {
			w.Status = []string{"missing on disk"}
		}
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Path < res[j].Path })
	wtCache.at, wtCache.key, wtCache.out = now, key, res
	return res
}

func containsPath(ws []Worktree, p string) bool {
	for _, w := range ws {
		if filepath.Clean(w.Path) == p {
			return true
		}
	}
	return false
}

// tail is the last n lines of a file, cleaned, or nil.
func tail(file string, n int) []string {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	if len(b) > 256<<10 {
		b = b[len(b)-256<<10:]
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return cleanAll(lines)
}

func itemMeta(batch string) (map[string]meta, string) {
	out := map[string]meta{}
	b, err := os.ReadFile(filepath.Join(layout.WardenHome(), batch, "batch.json"))
	if err != nil {
		return out, ""
	}
	var plan struct {
		Repo  string `json:"repo"`
		Items []meta `json:"items"`
	}
	if json.Unmarshal(b, &plan) == nil {
		for _, m := range plan.Items {
			out[m.ID] = m
		}
	}
	repo := ""
	if plan.Repo != "" {
		repo = filepath.Base(plan.Repo)
	}
	return out, repo
}

// spendOf is the last 7 days of reported cost, nil when no event reports one.
func spendOf(es []events.Event, now time.Time) []float64 {
	for _, e := range es {
		if e.Kind == "usage" && e.Usage != nil && e.Usage.CostUSD != nil {
			return events.Spend(es, now, 7)
		}
	}
	return nil
}

func or(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// statuses orders a task list's statuses: the common ones first, then the rest by name.
func statuses(c map[string]int) []string {
	rank := map[string]int{"doing": 0, "todo": 1, "blocked": 2, "done": 3}
	var out []string
	for k := range c {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		ri, oki := rank[out[i]]
		rj, okj := rank[out[j]]
		if oki != okj {
			return oki
		}
		if ri != rj {
			return ri < rj
		}
		return out[i] < out[j]
	})
	return out
}
