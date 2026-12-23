package warden

import (
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/linear"
)

// statusesDoctor checks that each name in auto.statuses and the auto.spec_* settings is a workflow
// state of the Linear teams: a misspelled one would never do anything, in silence. Nothing is asked
// while they are unset.
func statusesDoctor(r *report) {
	s, _ := auto.LoadSettings() // a bad auto.* value is reported by the commands that need it
	if err := config.StatusClash(s.Statuses, s.SpecStatuses, s.SpecReview); err != nil {
		r.warn("auto mode does not run: "+auto.Clean(err.Error()), "smithy config set the one to change")
		return
	}
	type names struct {
		key  string
		vals []string
	}
	sets := []names{{"auto.statuses", s.Statuses}, {"auto.spec_statuses", s.SpecStatuses}}
	if s.SpecReview != "" {
		sets = append(sets, names{"auto.spec_review_status", []string{s.SpecReview}})
	}
	sets = slices.DeleteFunc(sets, func(n names) bool { return len(n.vals) == 0 })
	if len(sets) == 0 {
		return
	}
	switch {
	case len(s.SpecStatuses) > 0 && len(s.Statuses) == 0:
		r.warn("auto.spec_statuses is set without auto.statuses: nothing approves a spec, so those issues are never built", "smithy config set auto.statuses <the status that approves one>")
	case s.SpecReview != "" && len(s.SpecStatuses) == 0:
		r.warn("auto.spec_review_status does nothing without auto.spec_statuses", "smithy config set auto.spec_statuses <the status that asks for a spec>")
	}
	sync := config.Get("board.linear_sync", "false") == "true"
	if !slices.Contains(s.Sources, "linear") && !(slices.Contains(s.Sources, "board") && sync) {
		// with the spec step on, a local task's status is any name smithy board set --status gives it
		if len(s.SpecStatuses) == 0 || !slices.Contains(s.Sources, "board") {
			r.warn(sets[0].key+" is set but no source in auto.sources has statuses", "add linear to auto.sources, or board with board.linear_sync true")
		}
		return
	}
	var all []string
	for _, n := range sets {
		all = append(all, n.vals...)
	}
	var missing map[string][]string
	lin, err := linear.Open(s)
	if err == nil {
		missing, err = lin.MissingStatuses(all)
	}
	if err != nil {
		r.warn(sets[0].key+" not checked: "+auto.Clean(err.Error()), "fix the Linear access, then run smithy doctor again")
		return
	}
	for _, set := range sets {
		good := true
		for _, n := range set.vals {
			if teams := missing[n]; len(teams) > 0 {
				good = false
				r.warn(set.key+": no status "+auto.Clean(n)+" in Linear team "+strings.Join(teams, ", "),
					"smithy config set "+set.key+" <names as Linear shows them>, or create the status")
			}
		}
		if good {
			r.ok(set.key + ": " + strings.Join(set.vals, ", "))
		}
	}
}
