package roster

import (
	"errors"
	"fmt"
	"slices"
	"sort"
)

// ErrNoMatch means no installed roster model has the role at the tier asked: the run asks the
// user once, or with nobody to ask uses the session model and logs it.
var ErrNoMatch = errors.New("no roster model")

// Resolve picks the model for role at tier min or above: the cheapest tier first, then roster
// order, skipping harnesses installed reports missing. The decide role resolves at top and, with
// no top model, falls back to strong; a top model serves no other role. The reasons say what was
// picked and why.
func Resolve(r Roster, role string, min Tier, installed func(harness string) bool) (Entry, []string, error) {
	if role != Decide {
		return resolve(r, role, min, installed)
	}
	e, why, err := resolve(r, role, Top, installed)
	if err == nil {
		return e, why, nil
	}
	e, more, err := resolve(r, role, Strong, installed)
	return e, append(append(why, "no top model: fell back to strong"), more...), err
}

func resolve(r Roster, role string, min Tier, installed func(harness string) bool) (Entry, []string, error) {
	if min.Rank() < 0 {
		min = Cheap
	}
	reasons := []string{fmt.Sprintf("role %s, tier ≥ %s", role, min)}
	var cand []Entry
	for _, e := range r.Models {
		if e.Tier == Top && role != Decide {
			continue
		}
		if slices.Contains(e.Roles, role) && e.Tier.Rank() >= min.Rank() {
			cand = append(cand, e)
		}
	}
	sort.SliceStable(cand, func(i, j int) bool { return cand[i].Tier.Rank() < cand[j].Tier.Rank() })
	for _, e := range cand {
		if installed != nil && !installed(e.Harness) {
			reasons = append(reasons, "skipped "+e.ID+": "+e.Harness+" not installed")
			continue
		}
		return e, append(reasons, fmt.Sprintf("picked %s (%s, cheapest tier first, then roster order)", e.ID, e.Tier)), nil
	}
	return Entry{}, append(reasons, "no installed model has it"), fmt.Errorf("%w for role %s at tier ≥ %s", ErrNoMatch, role, min)
}

// ResolveDecide is the model smithy consult uses: the decide role (top, else strong), else the
// first top model, else the first strong model.
func ResolveDecide(r Roster, installed func(string) bool) (Entry, []string, error) {
	e, why, err := Resolve(r, Decide, Top, installed)
	if err == nil {
		return e, why, nil
	}
	for _, t := range []Tier{Top, Strong} {
		for _, m := range r.Models {
			if m.Tier == t && (installed == nil || installed(m.Harness)) {
				return m, append(why, "fallback: first "+string(t)+" model "+m.ID), nil
			}
		}
	}
	return Entry{}, append(why, "no strong model either"), err
}
