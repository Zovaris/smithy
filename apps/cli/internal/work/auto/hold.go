package auto

import (
	"slices"
	"strings"
)

// IntakeLabel marks an issue or board task planned from a chat idea: it never starts by itself.
const IntakeLabel = "intake"

// HasIntake reports whether labels hold IntakeLabel, in any case (a Linear team may spell it Intake).
func HasIntake(labels []string) bool { return hasFold(labels, IntakeLabel) }

func hasFold(l []string, s string) bool {
	return slices.ContainsFunc(l, func(x string) bool { return strings.EqualFold(x, s) })
}

// Wanted reports whether status is one a person moves an issue to for smithy to act on it: to build it
// (auto.statuses) or to write its spec (auto.spec_statuses).
func (s Settings) Wanted(status string) bool { return s.Approved(status) || s.InSpec(status) }

// Held reports an issue planned from a chat idea that no person acted on yet: it has IntakeLabel, is in
// none of auto.statuses or auto.spec_statuses and lacks auto.label. It counts over auto.mode all. Moving
// the issue to one of those statuses or adding auto.label releases it with IntakeLabel still on; so does
// removing IntakeLabel. The usual rules then decide: a status of the spec step never starts a build.
func (s Settings) Held(labels []string, status string) bool {
	if !HasIntake(labels) || s.Wanted(status) {
		return false
	}
	return strings.EqualFold(s.Label, IntakeLabel) || !hasFold(labels, s.Label)
}
