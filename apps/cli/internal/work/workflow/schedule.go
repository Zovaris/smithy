package workflow

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata" // Windows and slim images have no zone files
)

var (
	labelRe = regexp.MustCompile(`^[A-Za-z0-9 ._:/-]{1,50}$`)
	repoRe  = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}/[A-Za-z0-9_.-]{1,100}$`)
)

// GitHub events a schedule can start on, polled with gh in the schedule's dir.
const (
	EventDependabot = "dependabot_alert"
	EventPRRed      = "pr_red"
	EventIssue      = "issue_labeled"
	EventPROpened   = "pr_opened"
	// EventPRMerged comes from the daemon's GitHub webhooks (topic gh/<Repo>), never polled.
	EventPRMerged = "pr_merged"
)

// Schedule attaches one trigger to a workflow: a cron line, a webhook, a GitHub event or a file
// change. Inputs are passed to the workflow (a webhook body, the event and the changed paths
// add theirs). Dir is where GitHub events are read (the workflow's dir when empty).
type Schedule struct {
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Workflow    string            `json:"workflow"`
	Cron        string            `json:"cron,omitempty"`
	TZ          string            `json:"tz,omitempty"` // the time zone of Cron, e.g. America/Bogota; "" for the daemon's
	Webhook     bool              `json:"webhook,omitempty"`
	GitHub      *GitHubTrigger    `json:"github,omitempty"`
	Watch       string            `json:"watch,omitempty"`
	Dir         string            `json:"dir,omitempty"`
	Inputs      map[string]string `json:"inputs,omitempty"`
	// Task makes this a scheduled task: its workflow is task-<name>, one session step built
	// from it (SaveTask writes both).
	Task *Task `json:"task,omitempty"`
}

// GitHubTrigger is a GitHub event: a new Dependabot alert, a new PR, one whose checks turned red, or a
// new issue with Label.
type GitHubTrigger struct {
	Event string `json:"event"`
	Label string `json:"label,omitempty"`
	Repo  string `json:"repo,omitempty"`
}

// NextRun is the first time s's cron falls after t, in its own time zone; the zero time without one.
func (s Schedule) NextRun(t time.Time) time.Time {
	c, err := ParseCron(s.Cron)
	if s.Cron == "" || err != nil {
		return time.Time{}
	}
	if s.TZ != "" {
		l, err := time.LoadLocation(s.TZ)
		if err != nil {
			return time.Time{}
		}
		t = t.In(l)
	}
	return c.Next(t)
}

// Trigger names the schedule's trigger in a few words.
func (s Schedule) Trigger() string {
	switch {
	case s.Cron != "":
		return s.Cron
	case s.Webhook:
		return "webhook"
	case s.GitHub != nil:
		t := "github " + s.GitHub.Event
		for _, x := range []string{s.GitHub.Label, s.GitHub.Repo} {
			if x != "" {
				t += " " + x
			}
		}
		return t
	}
	return "watch " + s.Watch
}

// ParseSchedule decodes and validates a schedule file; unknown fields are an error.
func ParseSchedule(b []byte) (Schedule, error) {
	var s Schedule
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.DisallowUnknownFields()
	if err := d.Decode(&s); err != nil {
		return s, fmt.Errorf("schedule: %w", err)
	}
	return s, s.Validate()
}

// Validate checks the names and that exactly one trigger is set.
func (s Schedule) Validate() error {
	if !nameRe.MatchString(s.Name) {
		return fmt.Errorf("schedule: name %q: use a-z, 0-9 and -", s.Name)
	}
	if !nameRe.MatchString(s.Workflow) {
		return fmt.Errorf("schedule %s: workflow %q is not a workflow name", s.Name, s.Workflow)
	}
	n := 0
	for _, set := range []bool{s.Cron != "", s.Webhook, s.GitHub != nil, s.Watch != ""} {
		if set {
			n++
		}
	}
	if n != 1 {
		return fmt.Errorf("schedule %s: needs exactly one of cron, webhook, github, watch", s.Name)
	}
	if s.Cron != "" {
		c, err := ParseCron(s.Cron)
		if err != nil {
			return fmt.Errorf("schedule %s: %w", s.Name, err)
		}
		if s.Task != nil && s.Task.Channel != "" && c.often(MinGap) {
			return fmt.Errorf("schedule %s: a routine that posts in a chat runs at most every %d minutes", s.Name, int(MinGap.Minutes()))
		}
	}
	if s.TZ != "" {
		if _, err := time.LoadLocation(s.TZ); err != nil || s.Cron == "" {
			return fmt.Errorf("schedule %s: tz %q: use a name such as America/Bogota, with cron", s.Name, s.TZ)
		}
	}
	if g := s.GitHub; g != nil {
		switch g.Event {
		case EventDependabot, EventPRRed, EventPROpened:
		case EventIssue:
			if !labelRe.MatchString(g.Label) {
				return fmt.Errorf("schedule %s: %s needs a label of letters, digits, spaces and . _ : / -", s.Name, EventIssue)
			}
		case EventPRMerged:
			if !repoRe.MatchString(g.Repo) {
				return fmt.Errorf("schedule %s: %s needs a repo as owner/name", s.Name, EventPRMerged)
			}
		default:
			return fmt.Errorf("schedule %s: github event is %s, %s, %s, %s or %s", s.Name, EventDependabot, EventPROpened, EventPRRed, EventIssue, EventPRMerged)
		}
	}
	if s.Task != nil {
		if err := s.Task.validate(s.Name, s.Workflow); err != nil {
			return err
		}
	}
	for k := range s.Inputs {
		if !varRe.MatchString(k) {
			return fmt.Errorf("schedule %s: input %q: use letters, digits and _", s.Name, k)
		}
	}
	return nil
}
