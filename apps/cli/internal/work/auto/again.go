package auto

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/work/tasks"
)

// Mover is a Source whose Report changes the issue's status. Moved is the status the last Report
// left the issue in, "" when it did not take it out of auto.statuses.
type Mover interface {
	Moved() string
}

// ref is the "<source>:<key>" the per-issue maps of State use.
func (q Queued) ref() string { return q.Source + ":" + q.Key }

func setKey[V any](m *map[string]V, k string, v V) {
	if *m == nil {
		*m = map[string]V{}
	}
	(*m)[k] = v
}

// offered counts the issues that may be queued.
func offered(is []Issue) int {
	n := 0
	for _, i := range is {
		if !i.Watch {
			n++
		}
	}
	return n
}

// again notes the status of i, an issue queued before, and reports whether a person approved it
// again: it is in auto.statuses now and was seen, or put by a report, outside them since it was
// last queued. Being approved alone proves nothing: until the started report moves the card, a
// queued or launched issue still sits there.
func (st *State) again(s Settings, i Issue) bool {
	k := i.Source + ":" + i.Key
	if i.Watch {
		st.unapprove(k)
	}
	if len(s.Statuses) == 0 || i.Status == "" {
		return false
	}
	if !s.Approved(i.Status) {
		setKey(&st.Left, k, i.Status)
		st.unapprove(k)
		return false
	}
	if i.Watch || st.Left[k] == "" {
		return false
	}
	if st.queued(i.Source, i.Key) {
		delete(st.Left, k) // the waiting run serves this approval
		if len(s.SpecStatuses) > 0 {
			st.retext(i.Source, i.Key, i.Title, i.Body)
		}
		return false
	}
	return true
}

// requeue queues an issue approved again: it starts afresh, with its retries back.
func (st *State) requeue(q Queued) {
	k := q.ref()
	delete(st.Left, k)
	delete(st.Pending, k)
	delete(st.Requeued, k)
	delete(st.Retried, k)
	q.Pressed = false
	st.Queue = append(st.Queue, q)
}

// unapprove forgets that issue k waits to start again, as its status no longer asks for it.
func (st *State) unapprove(k string) {
	if !st.Pending[k].Pressed {
		delete(st.Pending, k)
	}
}

// flushPending queues the issues approved again during a run that has ended since. An issue back
// in the queue by itself (a retry) already serves the approval; with a spec step it takes the text
// approved last.
func (st *State) flushPending(s Settings) []Queued {
	var out []Queued
	for k, q := range st.Pending {
		switch {
		case len(s.Statuses) == 0 && !q.Pressed || st.queued(q.Source, q.Key):
			if len(s.SpecStatuses) > 0 && len(s.Statuses) > 0 {
				st.retext(q.Source, q.Key, q.Title, q.Body)
			}
			delete(st.Pending, k)
		case !st.running(q.Source, q.Key):
			out = append(out, q)
		}
	}
	slices.SortFunc(out, func(a, b Queued) int { return a.QueuedAt.Compare(b.QueuedAt) })
	for _, q := range out {
		st.requeue(q)
	}
	return out
}

func (st *State) queued(source, key string) bool {
	return slices.ContainsFunc(st.Queue, func(q Queued) bool { return q.Source == source && q.Key == key })
}

// launch is the latest launch of the issue whose key or display id is id, nil when there is none.
func (st *State) launch(source, id string) *Launch {
	var hit *Launch
	for _, ls := range st.Launched {
		for i := range ls {
			if l := &ls[i]; l.Source == source && (l.Key == id || l.ID == id) && (hit == nil || !l.At.Before(hit.At)) {
				hit = l
			}
		}
	}
	return hit
}

// running reports whether the issue's latest launch may still be at work. A completed or blocked
// report, or a ready one, ends it. Without one (the orchestrator died, or an older smithy ran it) the orchestrator
// lock, the warden card and the task file decide, and what they leave open counts as running.
func (st *State) running(source, key string) bool {
	l := st.launch(source, key)
	if l == nil || !l.Ended.IsZero() {
		return false
	}
	if o := ReadLock(); o != nil && o.Dir != "" && o.Dir == l.Dir {
		return true // also when it just died: the loop may still requeue what it never started
	}
	carded := false
	for _, c := range cardStates(l.Dir) {
		if c.id != l.Item && !strings.HasSuffix(c.id, "-"+l.Item) {
			continue
		}
		carded = true
		if !slices.Contains([]string{"blocked", "failed", "ready", "merged", "dropped", "reported"}, c.state) {
			return true
		}
	}
	if carded {
		return false
	}
	fs, _ := filepath.Glob(filepath.Join(l.Dir, l.Item+"-*.md"))
	if len(fs) == 0 {
		return false
	}
	t, err := tasks.Parse(fs[0])
	if err != nil {
		return !os.IsNotExist(err)
	}
	gaveUp := t.Status == "todo" && st.Requeued[source+":"+key] >= MaxRequeues
	return t.Status != "done" && t.Status != "dropped" && !gaveUp
}

// recordReport keeps what a report says about a launched issue: whether its run ended and the
// status outside auto.statuses it was moved to.
func recordReport(source, id, state, pr, moved string) error {
	if st, err := Load(); err != nil || st.launch(source, id) == nil {
		return err
	}
	return update(func(st *State) error {
		l := st.launch(source, id)
		if l == nil {
			return nil
		}
		if state == "started" {
			l.Ended = time.Time{}
		} else {
			l.Ended = now()
			if pr != "" {
				l.PR = pr
			}
		}
		if moved != "" {
			k := source + ":" + l.Key
			setKey(&st.Left, k, moved)
			st.unapprove(k)
		}
		return nil
	})
}
