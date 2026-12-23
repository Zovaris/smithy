package auto

import (
	"slices"
	"time"
)

// maxReportTries is how often the loop tries a kept report before it drops it: about an hour at the
// default auto.every.
const maxReportTries = 60

// WaitingReport is a report from an agent that has no key for its source. The key may be only in the
// environment of the daemon, which keeps it from agents; the loop has it and sends the report.
type WaitingReport struct {
	Source string    `json:"source"`
	ID     string    `json:"id"`
	State  string    `json:"state"`
	PR     string    `json:"pr,omitempty"`
	At     time.Time `json:"at"`
	Tries  int       `json:"tries,omitempty"`
	Merged bool      `json:"merged,omitempty"` // from the loop itself, which saw the pull request merged
}

func (r WaitingReport) same(o WaitingReport) bool {
	return r.Source == o.Source && r.ID == o.ID && r.State == o.State && r.PR == o.PR && r.Merged == o.Merged
}

// canKeep reports whether a running loop can send the report of ref: its source is one this process
// can't open, and the loop launched the issue from it, so the loop can.
func canKeep(srcs []Source, ref, state string) bool {
	name, id, err := reportTo(srcs, ref, state)
	if err != nil || slices.ContainsFunc(srcs, func(s Source) bool { return s.Name() == name }) {
		return false
	}
	if hb, err := ReadServe(); err != nil || hb == nil || !AliveAs(hb.PID, hb.PIDStart) {
		return false
	}
	st, err := Load()
	return err == nil && st.launch(name, id) != nil
}

// keepMerged has the loop report issue id completed, now that pr is merged.
func (st *State) keepMerged(source, id, pr string) {
	w := WaitingReport{Source: source, ID: id, State: "completed", PR: pr, At: now(), Merged: true}
	if !slices.ContainsFunc(st.Reports, w.same) {
		st.Reports = append(st.Reports, w)
	}
}

func keepReport(srcs []Source, ref, state, pr string) error {
	name, id, err := reportTo(srcs, ref, state)
	if err != nil {
		return err
	}
	w := WaitingReport{Source: name, ID: id, State: state, PR: pr, At: now()}
	return update(func(st *State) error {
		if !slices.ContainsFunc(st.Reports, w.same) {
			st.Reports = append(st.Reports, w)
		}
		return nil
	})
}

// sendReports sends the kept reports in order. One that fails is tried again next cycle, and the
// later ones of its issue wait for it.
func (sv *Server) sendReports(srcs []Source) {
	st, err := Load()
	if err != nil {
		return // Poll reports it
	}
	held := map[string]bool{}
	for _, w := range st.Reports {
		ref := w.Source + ":" + w.ID
		if held[ref] || !slices.ContainsFunc(srcs, func(s Source) bool { return s.Name() == w.Source }) {
			continue
		}
		send := Report
		if w.Merged {
			send = report
		}
		err := send(srcs, ref, w.State, w.PR)
		drop := err == nil || w.Tries+1 >= maxReportTries
		switch {
		case err == nil:
			sv.logf("report %s %s: sent", ref, w.State)
		case drop:
			sv.logf("serve: report %s %s: given up: %v", ref, w.State, err)
		default:
			held[ref] = true
			sv.logf("serve: report %s %s: %v; it is tried again", ref, w.State, err)
		}
		if err := update(func(st *State) error {
			i := slices.IndexFunc(st.Reports, w.same)
			if i < 0 {
				return nil
			}
			if st.Reports[i].Tries++; drop {
				st.Reports = slices.Delete(st.Reports, i, i+1)
			}
			return nil
		}); err != nil {
			sv.logf("serve: report %s: state: %v", ref, err)
			return
		}
	}
}
