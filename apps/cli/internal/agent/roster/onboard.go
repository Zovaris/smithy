package roster

import (
	"bufio"
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/roles"
)

// Found is one harness onboarding detected: its roster name, the model it uses for each tier as
// the harness names it (as the user types them), and the models it lists, if it can.
type Found struct {
	Harness string
	Tiers   map[Tier]string
	Models  []string
}

var classicRoles = map[Tier][]string{
	Strong: {Orchestrate, Plan, Decide},
	Mid:    {Build, Test, Review},
	Cheap:  {Explore, Docs, Watch},
	Top:    {Decide},
}

// TierList is a found harness's tier models as one readable line.
func TierList(m map[Tier]string) string {
	var out []string
	for _, t := range Tiers {
		if m[t] != "" {
			out = append(out, string(t)+" "+m[t])
		}
	}
	if len(out) == 0 {
		return "none set"
	}
	return strings.Join(out, ", ")
}

// IDFor is the roster id of a model a harness names: the harness's vendor fills the provider
// when the name has none. false when the pair can't make a valid id.
func IDFor(harness, model string) (string, bool) {
	if harness == "" || harness == "unknown" || model == "" || harness == roles.Session || strings.Contains(harness, ":") {
		return "", false
	}
	if !strings.Contains(model, "/") {
		model = cmp.Or(vendor[harness], harness) + "/" + model
	}
	id := harness + ":" + model
	if _, err := ParseID(id); err != nil {
		return "", false
	}
	return id, true
}

var vendor = map[string]string{"claude": "anthropic", "codex": "openai", "agy": "google", "copilot": "github", "grok": "xai"}

// Proposal is what onboarding suggests: the roster to save, the models it found no tier for, the
// roles no model has, and roster models whose harness is gone. Classic is true for one harness.
type Proposal struct {
	Roster     Roster
	Classic    bool
	Unassigned []string
	NoModel    []string
	Missing    []string
}

// Propose starts from cur and adds each found tier model that is not in it yet, with the
// classic roles of its tier; entries already in cur are the user's and stay as they are.
func Propose(found []Found, cur Roster) Proposal {
	r := Roster{Limits: cur.Limits, Roles: map[string]Role{}, Present: true, Models: slices.Clone(cur.Models)}
	for n, role := range cur.Roles {
		r.Roles[n] = role
	}
	for n, role := range builtIns() {
		if _, ok := r.Roles[n]; !ok {
			r.Roles[n] = role
		}
	}
	p := Proposal{Classic: len(found) == 1}
	have := map[string]bool{}
	harnesses := map[string]bool{}
	for _, e := range r.Models {
		have[e.ID] = true
	}
	for _, f := range found {
		harnesses[f.Harness] = true
		tiered := map[string]bool{}
		for _, t := range Tiers {
			name := strings.TrimSpace(f.Tiers[t])
			id, ok := IDFor(f.Harness, name)
			if !ok {
				continue
			}
			tiered[name] = true
			tiered[id] = true
			if have[id] {
				continue
			}
			e, _ := ParseID(id)
			e.Tier, e.Roles = t, slices.Clone(classicRoles[t])
			r.Models = append(r.Models, e)
			have[id] = true
		}
		for _, m := range f.Models {
			id, ok := IDFor(f.Harness, m)
			if ok && !have[id] && !tiered[m] && !tiered[id] {
				p.Unassigned = append(p.Unassigned, id)
			}
		}
	}
	for _, e := range r.Models {
		if !harnesses[e.Harness] {
			p.Missing = append(p.Missing, e.ID)
		}
	}
	for _, n := range BuiltIns {
		if !slices.ContainsFunc(r.Models, func(e Entry) bool { return slices.Contains(e.Roles, n) }) {
			p.NoModel = append(p.NoModel, n)
		}
	}
	p.Roster = r
	return p
}

// Diff lists what changes from old to new, one line each: + added model, - removed, ~ changed
// tier, roles or fallback, and limits. Nothing means the same roster.
func Diff(old, nu Roster) []string {
	var out []string
	oldBy := map[string]Entry{}
	for _, e := range old.Models {
		oldBy[e.ID] = e
	}
	newBy := map[string]bool{}
	for _, e := range nu.Models {
		newBy[e.ID] = true
		o, ok := oldBy[e.ID]
		switch {
		case !ok:
			out = append(out, fmt.Sprintf("+ %s  %s  %s", e.ID, e.Tier, strings.Join(e.Roles, ",")))
		case o.Tier != e.Tier || !slices.Equal(o.Roles, e.Roles) || !slices.Equal(o.Fallback, e.Fallback):
			out = append(out, fmt.Sprintf("~ %s  %s -> %s  %s -> %s", e.ID, o.Tier, e.Tier, strings.Join(o.Roles, ","), strings.Join(e.Roles, ",")))
		}
	}
	for _, e := range old.Models {
		if !newBy[e.ID] {
			out = append(out, "- "+e.ID)
		}
	}
	if old.Limits != nu.Limits {
		out = append(out, fmt.Sprintf("~ limits  max_depth %d -> %d, max_running %d -> %d", old.Limits.MaxDepth, nu.Limits.MaxDepth, old.Limits.MaxRunning, nu.Limits.MaxRunning))
	}
	return out
}

// Report prints the proposal: its models, the diff against cur, and what is left for the user.
func (p Proposal) Report(w io.Writer, cur Roster) {
	kind := "from your harnesses"
	if p.Classic {
		kind = "classic preset: your one harness's own models"
	}
	fmt.Fprintf(w, "proposed roster (%s):\n", kind)
	for _, e := range p.Roster.Models {
		fmt.Fprintf(w, "  %-44s %-6s %s\n", e.ID, e.Tier, strings.Join(e.Roles, ","))
	}
	if len(p.Roster.Models) == 0 {
		fmt.Fprintln(w, "  (none)\n\nnothing to propose: no tier models found; run smithy onboard to name them, or smithy roster model add")
	} else if d := Diff(cur, p.Roster); len(d) > 0 {
		fmt.Fprintln(w, "\nchanges to your roster:")
		for _, l := range d {
			fmt.Fprintln(w, "  "+l)
		}
	} else {
		fmt.Fprintln(w, "\nno changes: your roster already has these models")
	}
	if len(p.NoModel) > 0 {
		fmt.Fprintf(w, "\nno model for: %s (smithy roster model set <id> --roles ...)\n", strings.Join(p.NoModel, ", "))
	}
	if len(p.Unassigned) > 0 {
		fmt.Fprintf(w, "\nmodels with no tier yet: %s\n  add one with smithy roster model add <id> --tier <t> --roles <a,b>\n", strings.Join(p.Unassigned, ", "))
	}
	if len(p.Missing) > 0 {
		fmt.Fprintf(w, "\nin your roster, harness not found: %s (kept; remove with smithy roster model rm)\n", strings.Join(p.Missing, ", "))
	}
}

// Onboard is the conversation: for each found harness it asks the model of every tier still
// unset (empty skips), shows the proposal and its diff, and saves on a yes. It returns the exit
// code. in and out are the terminal; the caller has already checked a person is on it.
func Onboard(in io.Reader, out io.Writer, found []Found, cur Roster, save func(Roster) error) int {
	if len(found) == 0 {
		fmt.Fprintln(out, "no agent harness found on this machine: install one (smithy setup status), then run smithy onboard again")
		return 3
	}
	rd := bufio.NewReader(in)
	ask := func(q string) string {
		fmt.Fprint(out, q)
		l, _ := rd.ReadString('\n')
		return strings.TrimSpace(l)
	}
	fmt.Fprintf(out, "found %d harness(es):\n", len(found))
	for _, f := range found {
		fmt.Fprintf(out, "  %s\n", f.Harness)
	}
	for i := range found {
		f := &found[i]
		if f.Tiers == nil {
			f.Tiers = map[Tier]string{}
		}
		if len(f.Models) > 0 {
			shown := f.Models
			if len(shown) > 12 {
				shown = shown[:12]
			}
			fmt.Fprintf(out, "\n%s lists %d models: %s\n", f.Harness, len(f.Models), strings.Join(shown, ", "))
		}
		for _, t := range Tiers {
			if f.Tiers[t] != "" {
				continue
			}
			q := fmt.Sprintf("%s model for tier %s (empty to skip): ", f.Harness, t)
			if t == Top {
				q = fmt.Sprintf("%s model for tier top, used only to settle decisions (empty to skip): ", f.Harness)
			}
			if m := ask(q); m != "" {
				f.Tiers[t] = m
			}
		}
	}
	p := Propose(found, cur)
	fmt.Fprintln(out)
	p.Report(out, cur)
	if len(Diff(cur, p.Roster)) == 0 {
		return 0
	}
	if a := strings.ToLower(ask("\nSave this roster? [y/N] ")); a != "y" && a != "yes" {
		fmt.Fprintln(out, "not saved")
		return 0
	}
	if err := save(p.Roster); err != nil {
		fmt.Fprintln(out, "smithy onboard:", err)
		return 1
	}
	fmt.Fprintln(out, "saved roster")
	return 0
}
