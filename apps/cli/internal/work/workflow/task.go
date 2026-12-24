package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// TaskPrefix starts the name of a scheduled task's workflow.
const TaskPrefix = "task-"

// taskMinutes caps one task run: the session's turn included.
const taskMinutes = 60

var (
	prURLRe   = regexp.MustCompile(`^https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+/pull/[0-9]+$`)
	itemURLRe = regexp.MustCompile(`^https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+/(pull|issues|security/dependabot)/[0-9]+$`)
	clockRe   = regexp.MustCompile(`^([01]?[0-9]|2[0-3]):([0-5][0-9])$`)
)

// Task is a scheduled task's one agent step: Prompt sent to a new session with Agent, Model and
// Effort ("": the daemon's defaults) in the schedule's Dir. Template names the gallery entry it
// came from.
type Task struct {
	Prompt   string `json:"prompt"`
	Agent    string `json:"agent,omitempty"`
	Model    string `json:"model,omitempty"`
	Effort   string `json:"effort,omitempty"`
	Template string `json:"template,omitempty"`
	// Channel makes it a routine of a bot: it runs as Bot ("": the channel's own) and what it says is
	// posted in this chat channel, by its key (<app>/<id>).
	Channel string `json:"channel,omitempty"`
	Bot     string `json:"bot,omitempty"`
}

func (t Task) validate(name, workflow string) error {
	if strings.TrimSpace(t.Prompt) == "" {
		return fmt.Errorf("task %s: needs a prompt", name)
	}
	if t.Bot != "" && t.Channel == "" {
		return fmt.Errorf("task %s: a bot needs the channel it posts in", name)
	}
	if workflow != TaskPrefix+name || !nameRe.MatchString(workflow) {
		return fmt.Errorf("task %s: name: use a-z, 0-9 and -, at most %d characters", name, 48-len(TaskPrefix))
	}
	return nil
}

// TaskInfo is one scheduled task as listed: Every says its trigger in plain words.
type TaskInfo struct {
	SchedInfo
	Every string `json:"every"`
}

// TaskWorkflow is the workflow behind a cron entry s that holds a prompt.
func TaskWorkflow(s Schedule) Workflow {
	w := PromptWorkflow(TaskPrefix+s.Name, s.Dir, *s.Task)
	w.Description = "cron " + s.Name
	return w
}

// PromptWorkflow is a plain prompt saved as a workflow: one session step that waits for the
// session's turn, so a run's status and cost are the session's.
func PromptWorkflow(name, dir string, t Task) Workflow {
	return Workflow{Name: name, Description: "prompt: " + clipText(strings.TrimSpace(t.Prompt), 60), Dir: dir, AllowWrite: true,
		MaxMinutes: taskMinutes, MaxAgents: 1,
		Steps: []Step{{ID: "session", Kind: KindSession, Prompt: t.Prompt, Agent: t.Agent, Model: t.Model, Effort: t.Effort,
			Wait: true, Timeout: strconv.Itoa(taskMinutes) + "m"}}}
}

// TemplateByID is the gallery entry id.
func TemplateByID(id string) (Template, bool) {
	for _, t := range Templates {
		if t.ID == id {
			return t, true
		}
	}
	return Template{}, false
}

var (
	plainAtRe    = regexp.MustCompile(`^(daily|weekdays|mon|tue|wed|thu|fri|sat|sun)[a-z]*\s+(?:at\s+)?(\d{1,2}:\d{2})$`)
	plainEveryRe = regexp.MustCompile(`^every\s+(\d+\s+)?(hours?|minutes?)$`)
)

// ParseWhen reads a schedule in plain words: "daily at 9:00", "weekdays at 7:30", "mon at 9:00"
// (or "mondays 9:00"), "every 4 hours", "every minute".
func ParseWhen(s string) (When, error) {
	s = strings.ToLower(strings.Join(strings.Fields(s), " "))
	s = strings.TrimPrefix(strings.TrimPrefix(s, "weekly on "), "on ")
	if m := plainAtRe.FindStringSubmatch(s); m != nil {
		at := m[2]
		if len(at) == 4 {
			at = "0" + at
		}
		switch m[1] {
		case "daily", "weekdays":
			return When{Kind: m[1], At: at}, nil
		}
		return When{Kind: "weekly", Day: m[1], At: at}, nil
	}
	if m := plainEveryRe.FindStringSubmatch(s); m != nil {
		n := 1
		if m[1] != "" {
			n, _ = strconv.Atoi(strings.TrimSpace(m[1]))
		}
		if strings.HasPrefix(m[2], "hour") {
			return When{Kind: "hours", Hours: n}, nil
		}
		return When{Kind: "minutes", Minutes: n}, nil
	}
	return When{}, fmt.Errorf("when %q: try \"daily at 9:00\", \"weekdays at 7:30\", \"mon at 9:00\", \"every 4 hours\" or a cron line with --cron", s)
}

// SaveTask writes task schedule sc and its workflow. A new task, or one that was on, is on from
// now; a paused one stays paused.
func (s Store) SaveTask(sc Schedule, now time.Time) error {
	if sc.Task == nil {
		return fmt.Errorf("task %s: needs a prompt", sc.Name)
	}
	sc.Workflow = TaskPrefix + sc.Name
	if err := sc.Validate(); err != nil {
		return err
	}
	if strings.Contains(sc.Task.Prompt, "{{") {
		return fmt.Errorf("task %s: the prompt takes no {{templates}}", sc.Name)
	}
	_, _, gone := s.GetSchedule(sc.Name)
	_, on := s.state().Enabled[sc.Name]
	if err := s.Save(TaskWorkflow(sc)); err != nil {
		return err
	}
	if err := s.SaveSchedule(sc); err != nil {
		return err
	}
	if gone != nil || on {
		return s.EnableSchedule(sc.Name, now)
	}
	return nil
}

// Tasks lists every cron entry (a prompt or a workflow on a trigger), by name, with its
// trigger in plain words.
func (s Store) Tasks() ([]TaskInfo, error) {
	l, err := s.Schedules()
	out := []TaskInfo{}
	for _, in := range l {
		out = append(out, TaskInfo{SchedInfo: in, Every: in.Words()})
	}
	return out, err
}

func (s Store) grace() time.Duration {
	if s.Grace > 0 {
		return s.Grace
	}
	return CatchUp
}

// RunTask starts schedule name's workflow now, in the background, kept in its history.
func (sc *Scheduler) RunTask(ctx context.Context, name string) error {
	s, _, err := sc.Store.GetSchedule(name)
	if err != nil {
		return err
	}
	w, _, err := sc.Store.Get(s.Workflow)
	if err != nil {
		return err
	}
	if !sc.claim(w.Name) {
		return fmt.Errorf("%s is already running", name)
	}
	sc.wg.Add(1)
	go func() {
		defer sc.wg.Done()
		sc.run(ctx, w, Invocation{Trigger: TriggerManual, Schedule: s.Name, Inputs: s.Inputs})
	}()
	return nil
}

// Missed looks at every enabled cron schedule once, as the daemon starts: when its last missed
// run is within the grace window Tick starts it (once); an older one is kept as skipped.
func (sc *Scheduler) Missed(now time.Time) {
	st := sc.Store.state()
	for _, s := range sc.Store.Enabled() {
		if s.Cron == "" {
			continue
		}
		var last time.Time
		for n, i := s.NextRun(st.Since[s.Name]), 0; !n.IsZero() && !n.After(now) && i < 100000; n, i = s.NextRun(n), i+1 {
			last = n
		}
		if last.IsZero() || now.Sub(last) <= sc.Store.grace() {
			continue
		}
		_ = sc.Store.Record(Record{Workflow: s.Workflow, Trigger: TriggerSchedule, Schedule: s.Name, Started: last, Ended: last,
			Status: StatusSkipped, Error: "missed while the daemon was down, past the grace window", Steps: []StepResult{}})
		_ = sc.Store.Fired(s.Name, now)
		sc.changed(s.Workflow)
	}
}

// Hook starts the enabled schedules waiting for GitHub event in repo (a merged PR from the
// daemon's webhooks). A task's session gets the PR's URL, never its title.
func (sc *Scheduler) Hook(ctx context.Context, ev Event, repo, event string) {
	b, _ := json.Marshal([]Event{ev})
	note := ""
	if prURLRe.MatchString(ev.URL) {
		note = "Merged PR: " + ev.URL
	}
	for _, s := range sc.Store.Enabled() {
		if g := s.GitHub; g != nil && g.Event == event && strings.EqualFold(g.Repo, repo) {
			sc.fire(ctx, s, TriggerGitHub, map[string]string{"event": string(b)}, note, time.Now())
		}
	}
}

// Cost is a run's cost in a few characters: "<$0.01" under a cent.
func Cost(usd float64) string {
	if usd < 0.01 {
		return "<$0.01"
	}
	return fmt.Sprintf("$%.2f", usd)
}

// When is a schedule in plain terms: daily, weekdays or weekly (Day: sun-sat) At HH:MM, every
// Hours hours, every Minutes minutes, or a Cron line.
type When struct {
	Kind    string `json:"kind"`
	At      string `json:"at,omitempty"`
	Day     string `json:"day,omitempty"`
	Hours   int    `json:"hours,omitempty"`
	Minutes int    `json:"minutes,omitempty"`
	Cron    string `json:"cron,omitempty"`
}

var dayNames = []string{"Sundays", "Mondays", "Tuesdays", "Wednesdays", "Thursdays", "Fridays", "Saturdays"}

// Line is w as a cron line.
func (w When) Line() (string, error) {
	var out string
	at := func() (string, error) {
		m := clockRe.FindStringSubmatch(w.At)
		if m == nil {
			return "", fmt.Errorf("time %q: use HH:MM", w.At)
		}
		h, _ := strconv.Atoi(m[1])
		mi, _ := strconv.Atoi(m[2])
		return fmt.Sprintf("%d %d", mi, h), nil
	}
	switch w.Kind {
	case "daily", "weekdays", "weekly":
		hm, err := at()
		if err != nil {
			return "", err
		}
		day := map[string]string{"daily": "*", "weekdays": "1-5"}[w.Kind]
		if w.Kind == "weekly" {
			d, ok := names[strings.ToLower(w.Day)]
			if !ok || d > 6 {
				return "", fmt.Errorf("day %q: use sun-sat", w.Day)
			}
			day = strconv.Itoa(d)
		}
		out = hm + " * * " + day
	case "hours":
		if w.Hours < 1 || w.Hours > 23 {
			return "", fmt.Errorf("every 1-23 hours")
		}
		out = "0 */" + strconv.Itoa(w.Hours) + " * * *"
		if w.Hours == 1 {
			out = "0 * * * *"
		}
	case "minutes":
		if w.Minutes < 1 || w.Minutes > 59 {
			return "", fmt.Errorf("every 1-59 minutes")
		}
		out = "*/" + strconv.Itoa(w.Minutes) + " * * * *"
		if w.Minutes == 1 {
			out = "* * * * *"
		}
	case "cron":
		out = strings.TrimSpace(w.Cron)
	default:
		return "", fmt.Errorf("when is daily, weekdays, weekly, hours, minutes or cron")
	}
	_, err := ParseCron(out)
	return out, err
}

// Words says cron line spec in plain words when it is one When makes, else "cron <spec>".
func Words(spec string) string {
	f := strings.Fields(spec)
	num := func(s string, hi int) (int, bool) {
		n, err := strconv.Atoi(s)
		return n, err == nil && n >= 0 && n <= hi
	}
	if len(f) == 5 && f[2] == "*" && f[3] == "*" {
		mi, okm := num(f[0], 59)
		h, okh := num(f[1], 23)
		at := fmt.Sprintf("%02d:%02d", h, mi)
		switch {
		case okm && okh && f[4] == "*":
			return "daily at " + at
		case okm && okh && f[4] == "1-5":
			return "weekdays at " + at
		case okm && okh:
			if d, ok := num(f[4], 6); ok {
				return dayNames[d] + " at " + at
			}
		case f[0] == "0" && f[1] == "*" && f[4] == "*":
			return "every hour"
		case f[0] == "0" && strings.HasPrefix(f[1], "*/") && f[4] == "*":
			return "every " + f[1][2:] + " hours"
		case f[0] == "*" && f[1] == "*" && f[4] == "*":
			return "every minute"
		case strings.HasPrefix(f[0], "*/") && f[1] == "*" && f[4] == "*":
			return "every " + f[0][2:] + " minutes"
		}
	}
	return "cron " + spec
}

// Words says s's trigger in plain words.
func (s Schedule) Words() string {
	switch {
	case s.Cron != "" && s.TZ != "":
		return Words(s.Cron) + " (" + s.TZ + ")"
	case s.Cron != "":
		return Words(s.Cron)
	case s.GitHub != nil && s.GitHub.Event == EventPRMerged:
		return "when a PR merges in " + s.GitHub.Repo
	case s.GitHub != nil && s.GitHub.Event == EventPROpened:
		return "when a pull request is opened"
	case s.GitHub != nil && s.GitHub.Event == EventPRRed:
		return "when the checks of a pull request fail"
	case s.GitHub != nil && s.GitHub.Event == EventIssue:
		return "when an issue gets the label " + s.GitHub.Label
	case s.GitHub != nil && s.GitHub.Event == EventDependabot:
		return "when Dependabot reports a vulnerability"
	case s.Watch != "":
		return "when " + s.Watch + " changes"
	}
	return "on " + s.Trigger()
}

// Template is a gallery entry: a prompt and a suggested schedule (When, or Event: pr_merged),
// edited before it is saved as a task.
type Template struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Prompt      string `json:"prompt"`
	When        When   `json:"when"`
	Event       string `json:"event,omitempty"`
}

// Schedule is t as a task named name, not saved (a pr_merged one still needs its repo).
func (t Template) Schedule(name string) Schedule {
	s := Schedule{Name: name, Workflow: TaskPrefix + name, Task: &Task{Prompt: t.Prompt, Template: t.ID}}
	if t.Event != "" {
		s.GitHub = &GitHubTrigger{Event: t.Event}
		return s
	}
	s.Cron, _ = t.When.Line()
	return s
}

const readOnly = " Read only: change nothing, open nothing, comment nowhere. Reply in short Markdown with links."

// Templates is the gallery.
var Templates = []Template{
	{ID: "briefing", Title: "Briefing", Description: "Open PRs, issues, notifications and failing CI across your repos.",
		When:   When{Kind: "weekdays", At: "08:30"},
		Prompt: "Give me a morning briefing of my GitHub work. With gh: my open PRs and their checks and reviews (gh search prs --author @me --state open), PRs waiting for my review (--review-requested @me), issues assigned to me, unread notifications (gh api notifications), and failing CI on the default branch of the repos I pushed to this week. Group by repo, the most urgent first." + readOnly},
	{ID: "pr-review-digest", Title: "PR review digest", Description: "The PRs waiting on your review, oldest first, each in a line.",
		When:   When{Kind: "weekdays", At: "10:00"},
		Prompt: "List the open PRs waiting for my review (gh search prs --review-requested @me --state open), oldest first: for each, the repo, title, author, age, size (additions and deletions) and the one thing to look at first." + readOnly},
	{ID: "issue-triage", Title: "Issue triage", Description: "New issues in this project, each with a suggested label, priority and owner.",
		When:   When{Kind: "weekdays", At: "09:00"},
		Prompt: "Triage the issues opened in this repo in the last day without a label (gh issue list --search \"no:label\" --json number,title,body,createdAt, keeping those created in the last 24 hours): for each, a suggested label, priority (P0-P3) and why, and whether it looks like a duplicate of an open issue." + readOnly},
	{ID: "dependency-check", Title: "Dependency update check", Description: "Outdated dependencies and open security alerts in this project.",
		When:   When{Kind: "weekly", At: "09:00", Day: "mon"},
		Prompt: "Check this project's dependencies: list the outdated ones with the package manager's own outdated command, the open Dependabot alerts (gh api repos/{owner}/{repo}/dependabot/alerts?state=open) and which updates are major. Suggest the order to update them in." + readOnly},
	{ID: "flaky-tests", Title: "Flaky test tracker", Description: "Tests that failed and then passed on rerun in this week's CI.",
		When:   When{Kind: "weekly", At: "16:00", Day: "fri"},
		Prompt: "Find flaky tests in this repo's CI over the last 7 days: with gh run list and gh run view --log-failed, list the tests that failed in one run and passed on the same commit in another, how often, and the likely cause of each." + readOnly},
	{ID: "release-notes", Title: "Release notes drafter", Description: "Drafts the release-note line for each PR as it merges.",
		Event:  EventPRMerged,
		Prompt: "A PR was just merged. Read it (gh pr view <url> --json title,body,files,labels) and draft its release-note entry: one line in the CHANGELOG style of this repo, under Added, Changed or Fixed, plus a one-paragraph summary for users." + readOnly},
	{ID: "health-check", Title: "System health check", Description: "Disk, memory, load and the smithy daemon itself.",
		When:   When{Kind: "hours", Hours: 6},
		Prompt: "Check this machine's health: disk space (df -h), memory and load (vm_stat or free, uptime), the largest folders under ~/.smithy, and smithy doctor. Flag anything over 85% or failing." + readOnly},
}

func removeIfTask(s Store, sc Schedule) {
	if sc.Task != nil && sc.Workflow == TaskPrefix+sc.Name {
		if f, err := s.file(sc.Workflow); err == nil {
			_ = os.Remove(f)
		}
	}
}
