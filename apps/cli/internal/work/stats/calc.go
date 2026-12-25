package stats

import (
	"sort"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

// doneIn is how many items got ready or merged in es, one that did both counted once.
func doneIn(es []events.Event) int {
	done := map[string]bool{}
	for _, e := range es {
		if e.Kind == "merged" || (e.Kind == "stage" && e.Detail == "ready") {
			done[e.Batch+"/"+e.Item] = true
		}
	}
	return len(done)
}

func launches(es []events.Event) (n int) {
	for _, e := range es {
		if e.Kind == "launched" {
			n++
		}
	}
	return n
}

type ciRun struct {
	green bool
	took  time.Duration
}

// ciRuns is the CI results since from, oldest first, with how long each took since its pending,
// which may be older.
func ciRuns(es []events.Event, from time.Time) []ciRun {
	started := map[string]time.Time{}
	var out []ciRun
	for _, e := range es {
		if e.Kind != "ci" {
			continue
		}
		k := e.Batch + "/" + e.Item
		switch e.Detail {
		case "pending", "running", "queued", "in_progress":
			started[k] = e.T
		case "green", "pass", "success", "red", "fail", "failure":
			r := ciRun{green: e.Detail == "green" || e.Detail == "pass" || e.Detail == "success"}
			if s, ok := started[k]; ok {
				r.took = e.T.Sub(s)
				delete(started, k)
			}
			if !e.T.Before(from) {
				out = append(out, r)
			}
		}
	}
	return out
}

// leadTimes is queued → ready and ready → merged, per item that got there since from.
func leadTimes(es []events.Event, from time.Time) (toReady, toMerge []time.Duration) {
	queued := map[string]time.Time{}
	itemQueued := map[string]time.Time{}
	ready := map[string]time.Time{}
	for _, e := range es {
		k := e.Batch + "/" + e.Item
		switch {
		case e.Kind == "queued":
			queued[e.Source+":"+e.ID] = e.T
		case e.Kind == "launched":
			if q, ok := queued[e.Source+":"+e.ID]; ok {
				itemQueued[k] = q
			} else {
				itemQueued[k] = e.T
			}
		case e.Kind == "stage" && e.Detail == "ready":
			if _, seen := ready[k]; seen {
				continue
			}
			ready[k] = e.T
			if q, ok := itemQueued[k]; ok && !e.T.Before(from) {
				toReady = append(toReady, e.T.Sub(q))
			}
		case e.Kind == "merged":
			if r, ok := ready[k]; ok {
				if !e.T.Before(from) {
					toMerge = append(toMerge, e.T.Sub(r))
				}
				delete(ready, k)
			}
		}
	}
	return
}

func percentile(ds []time.Duration, p float64) time.Duration {
	if len(ds) == 0 {
		return 0
	}
	s := append([]time.Duration(nil), ds...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return s[min(int(p*float64(len(s)-1)+0.5), len(s)-1)]
}
