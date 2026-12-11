package roster

import (
	"fmt"
	"io"
	"slices"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

// SuggestAfter is how many successful runs of a (model, role) pair outside the roster make smithy
// suggest adding it.
const SuggestAfter = 3

// SuggestTier is the tier a suggested model gets when it is not in the roster yet: the middle
// one, so it is not picked ahead of every cheaper model. The user can change it.
const SuggestTier = Mid

// Suggestion is a pair the user may add to the roster.
type Suggestion struct {
	Model string
	Role  string
	Runs  int
	Tier  Tier
}

func (s Suggestion) String() string {
	return fmt.Sprintf("%s ran %s successfully %d times and is not in your roster for it. Add it as %s/%s?  smithy roster suggest accept %s %s  |  decline %s %s",
		s.Model, s.Role, s.Runs, s.Role, s.Tier, s.Model, s.Role, s.Model, s.Role)
}

func outside(r Roster, model, role string) bool {
	e, ok := r.Find(model)
	return !ok || !slices.Contains(e.Roles, role)
}

func tierFor(r Roster, model string) Tier {
	if e, ok := r.Find(model); ok {
		return e.Tier
	}
	return SuggestTier
}

// Record logs a finished run of model for role. Runs whose pair the roster already has are
// kept too: leaving the roster later makes them count.
func Record(st *store.Store, model, role string, ok bool) error {
	return st.RecordUse(model, role, ok)
}

// Fresh returns the pairs that just earned a suggestion (SuggestAfter successful runs, outside
// r, never suggested or declined) and marks them suggested: each is offered once.
func Fresh(st *store.Store, r Roster) ([]Suggestion, error) {
	pairs, err := st.Uses(SuggestAfter)
	if err != nil {
		return nil, err
	}
	var out []Suggestion
	for _, p := range pairs {
		if !outside(r, p.Model, p.Role) {
			continue
		}
		if err := st.SetSuggestion(p.Model, p.Role, store.Suggested); err != nil {
			return nil, err
		}
		out = append(out, Suggestion{p.Model, p.Role, p.OK, tierFor(r, p.Model)})
	}
	return out, nil
}

// Pending are the suggestions offered and not answered yet.
func Pending(st *store.Store, r Roster) ([]Suggestion, error) {
	pairs, err := st.Suggestions(store.Suggested)
	if err != nil {
		return nil, err
	}
	var out []Suggestion
	for _, p := range pairs {
		if outside(r, p.Model, p.Role) {
			out = append(out, Suggestion{p.Model, p.Role, p.OK, tierFor(r, p.Model)})
		}
	}
	return out, nil
}

// Accept adds role to model in r (the model joins at SuggestTier when new) and marks the pair
// accepted; the caller saves r.
func Accept(st *store.Store, r *Roster, model, role string) error {
	if _, ok := r.Roles[role]; !ok {
		return fmt.Errorf("unknown role %q", role)
	}
	i := slices.IndexFunc(r.Models, func(e Entry) bool { return e.ID == model })
	if i < 0 {
		e, err := ParseID(model)
		if err != nil {
			return err
		}
		e.Tier = SuggestTier
		r.Models = append(r.Models, e)
		i = len(r.Models) - 1
	}
	if !slices.Contains(r.Models[i].Roles, role) {
		r.Models[i].Roles = append(r.Models[i].Roles, role)
	}
	r.Present = true
	if err := r.check(); err != nil {
		return err
	}
	return st.SetSuggestion(model, role, store.Accepted)
}

// Decline marks the pair declined: it is never suggested again.
func Decline(st *store.Store, model, role string) error {
	return st.SetSuggestion(model, role, store.Declined)
}

// Notify records a finished run and, when it earns a suggestion, tells w once.
func Notify(w io.Writer, st *store.Store, r Roster, model, role string, ok bool) {
	if Record(st, model, role, ok) != nil || !ok {
		return
	}
	fresh, err := Fresh(st, r)
	if err != nil {
		return
	}
	for _, s := range fresh {
		fmt.Fprintln(w, "smithy:", s)
	}
}
