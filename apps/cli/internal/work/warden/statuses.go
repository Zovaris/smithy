package warden

import (
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/linear"
)

// statusesDoctor checks that each name in auto.statuses is a workflow state of the Linear teams: a
// misspelled one would never queue anything, in silence. Nothing is asked while it is unset.
func statusesDoctor(r *report) {
	s, _ := auto.LoadSettings() // a bad auto.* value is reported by the commands that need it
	if len(s.Statuses) == 0 {
		return
	}
	if !slices.Contains(s.Sources, "linear") && !(slices.Contains(s.Sources, "board") && config.Get("board.linear_sync", "false") == "true") {
		r.warn("auto.statuses is set but no source in auto.sources has statuses", "add linear to auto.sources, or board with board.linear_sync true")
		return
	}
	var missing map[string][]string
	lin, err := linear.Open(s)
	if err == nil {
		missing, err = lin.MissingStatuses()
	}
	if err != nil {
		r.warn("auto.statuses not checked: "+auto.Clean(err.Error()), "fix the Linear access, then run smithy doctor again")
		return
	}
	if len(missing) == 0 {
		r.ok("auto.statuses: " + strings.Join(s.Statuses, ", "))
	}
	for _, n := range s.Statuses {
		if teams := missing[n]; len(teams) > 0 {
			r.warn("auto.statuses: no status "+auto.Clean(n)+" in Linear team "+strings.Join(teams, ", "),
				"smithy config set auto.statuses <names as Linear shows them>, or create the status")
		}
	}
}
