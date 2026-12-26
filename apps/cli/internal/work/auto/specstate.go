package auto

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// The stages of a spec run; "" is nothing to do.
const (
	specWaiting = "waiting"
	specRunning = "running" // the agent works
	specWriting = "writing" // Text is ready and may already be in the issue
)

// SpecIssue is one issue in the spec step. Its spec is written once each time a person moves it
// into auto.spec_statuses.
type SpecIssue struct {
	Source string    `json:"source"`
	Key    string    `json:"key"`
	ID     string    `json:"id"`
	Title  string    `json:"title"`
	URL    string    `json:"url"`
	Status string    `json:"status"`          // the status it was last seen in
	Left   string    `json:"left,omitempty"`  // a status outside auto.spec_statuses it was in since its last spec
	Stage  string    `json:"stage,omitempty"` // waiting, running, writing or ""
	Since  time.Time `json:"since,omitzero"`  // when the stage waiting began
	Ended  time.Time `json:"ended,omitzero"`  // when its last spec was written or given up
	Failed time.Time `json:"failed,omitzero"` // when its tracker last failed: the others go first
	Tries  int       `json:"tries,omitempty"` // agent runs for this spec
	Stamp  string    `json:"stamp,omitempty"` // names the section Text goes in, to find it again after a crash
	Text   string    `json:"text,omitempty"`  // stage writing: the section to put in the issue
}

func (sp *SpecIssue) ref() string { return sp.Source + ":" + sp.Key }

// InSpec reports whether status is one of auto.spec_statuses, ignoring case.
func (s Settings) InSpec(status string) bool {
	return status != "" && slices.ContainsFunc(s.SpecStatuses, func(x string) bool { return strings.EqualFold(x, status) })
}

// InSpecStep reports whether status belongs to the spec step (asks for a spec, or holds a written
// one for review): it never starts a build.
func (s Settings) InSpecStep(status string) bool {
	return s.InSpec(status) || status != "" && len(s.SpecStatuses) > 0 && strings.EqualFold(s.SpecReview, status)
}

// ByStatus reports whether a source must follow the status of its issues.
func (s Settings) ByStatus() bool { return len(s.Statuses)+len(s.SpecStatuses) > 0 }

// specStep notes the status of i and reports whether the spec step holds it back from a build: it is
// in auto.spec_statuses, or it was there before and is not in auto.statuses now. asked is true when a
// spec is wanted: a person moved it in. Still sitting there after its spec proves nothing.
func (st *State) specStep(s Settings, i Issue, at time.Time) (held, asked bool) {
	if len(s.SpecStatuses) == 0 || i.Status == "" {
		return false, false
	}
	k := i.Source + ":" + i.Key
	sp := st.Specs[k]
	if !s.InSpec(i.Status) {
		if sp == nil {
			return false, false
		}
		sp.Status, sp.Left = i.Status, i.Status
		if sp.Stage == specWaiting {
			sp.Stage = ""
		}
		return !s.Approved(i.Status), false
	}
	if sp == nil {
		sp = &SpecIssue{Source: i.Source, Key: i.Key}
		setKey(&st.Specs, k, sp)
	}
	sp.ID, sp.Title, sp.URL, sp.Status = i.ID, i.Title, i.URL, i.Status
	if i.Watch || sp.Stage != "" || !sp.Ended.IsZero() && sp.Left == "" {
		return true, false
	}
	sp.Stage, sp.Since, sp.Left, sp.Tries, sp.Failed = specWaiting, at, "", 0, time.Time{}
	return true, true
}

// unqueueSpecs takes the issues now in auto.spec_statuses out of the build queue, however they got
// there (queued by label before, a retry, an orchestrator that started nothing). Left lets their
// approval queue them again.
func (st *State) unqueueSpecs(s Settings) {
	held := func(k string) bool {
		sp := st.Specs[k]
		return sp != nil && s.InSpec(sp.Status)
	}
	st.Queue = slices.DeleteFunc(st.Queue, func(q Queued) bool {
		if !held(q.ref()) {
			return false
		}
		setKey(&st.Left, q.ref(), st.Specs[q.ref()].Status)
		return true
	})
	for k := range st.Pending {
		if held(k) {
			delete(st.Pending, k)
		}
	}
}

// retext gives the queued build of an issue the text of a newer approval.
func (st *State) retext(source, key, title, body string) {
	for i := range st.Queue {
		if q := &st.Queue[i]; q.Source == source && q.Key == key {
			q.Title, q.Body = title, body
		}
	}
}

// Started counts what the daily cap counts on t's day: issues launched and spec runs.
func (st *State) Started(t time.Time) int { return len(st.Launched[day(t)]) + st.SpecRuns[day(t)] }

// ActiveSpecs lists the issues waiting for a spec or getting one, oldest first, without the text.
func (st *State) ActiveSpecs() []SpecIssue {
	var out []SpecIssue
	for _, sp := range st.Specs {
		if sp.Stage != "" {
			c := *sp
			c.Text = ""
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b SpecIssue) int {
		return cmp.Or(a.Since.Compare(b.Since), strings.Compare(a.ref(), b.ref()))
	})
	return out
}

// Doing says what a spec issue waits for, in words. Only a serve loop that is on writes one: a run it
// left when it died is waiting again.
func (sp SpecIssue) Doing(sv ServeStatus) string {
	if sv.State == "running" && sv.Loop != "off" && sp.Stage != specWaiting {
		return "writing the spec"
	}
	return "waiting for its spec"
}
