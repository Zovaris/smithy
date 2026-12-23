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

// Held reports an issue planned from a chat idea that no person approved yet: it has IntakeLabel, is in
// none of auto.statuses and lacks auto.label. It counts over auto.mode all. Moving the issue to an
// auto.statuses status or adding auto.label approves it with IntakeLabel still on; so does removing
// IntakeLabel, after which the usual rules decide.
func (s Settings) Held(labels []string, status string) bool {
	if !HasIntake(labels) || s.Approved(status) {
		return false
	}
	return strings.EqualFold(s.Label, IntakeLabel) || !hasFold(labels, s.Label)
}
