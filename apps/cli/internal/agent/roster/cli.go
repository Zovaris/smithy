package roster

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

// Usage is smithy roster's help.
const Usage = `The roster: your models, each with one tier (cheap < mid < strong < top) and the roles it may do.
A top model only settles decisions: the decide role resolves at top (else strong), no other role picks it.
  smithy roster [list]                          models, roles and limits
  smithy roster model add <id> --tier <t> [--roles a,b] [--fallback id,id]
  smithy roster model set <id> [--tier <t>] [--roles a,b] [--fallback id,id]
  smithy roster model rm <id>
  smithy roster role add|set <name> [--spawn a,b] [--tools a,b] [--about "<text>"]
  smithy roster role rm <name>                  custom roles only; built-ins can be edited
  smithy roster limits [max_depth=N] [max_running=N]   max_depth 1-5 (default 3)
  smithy roster resolve <role> [--min <tier>]   the model a run of role gets, and why; exit 3 when none
  smithy roster suggest [accept|decline <id> <role>]   models that ran a role 3 times outside the roster; each is offered once
<id> is <harness>:<provider>/<model>[#effort] (claude:anthropic/claude-opus-5, opencode:deepseek/deepseek-chat#low).
Built-in roles: orchestrate, plan, build, test, review, explore, docs, decide, watch. Work resolves
to the first model with the role at the minimum tier or above, cheapest tier first, then roster
order. Saved in config.json under roster (your settings only); smithy config set roster '<json>' is validated the same way.`

func flags(args []string) (map[string]string, []string, error) {
	o, rest := map[string]string{}, []string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "--") {
			rest = append(rest, a)
			continue
		}
		k, v, has := strings.Cut(strings.TrimPrefix(a, "--"), "=")
		if !has {
			if i+1 >= len(args) {
				return nil, nil, fmt.Errorf("--%s needs a value", k)
			}
			v, i = args[i+1], i+1
		}
		o[k] = v
	}
	return o, rest, nil
}

func list(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func only(o map[string]string, keys ...string) error {
	for k := range o {
		if !slices.Contains(keys, k) {
			return fmt.Errorf("unknown flag --%s", k)
		}
	}
	return nil
}

var errUsage = errors.New("unknown command: see smithy roster --help")

// Main runs smithy roster and returns the exit code.
func Main(args []string) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		fmt.Println(Usage)
		return 0
	}
	r, notes, err := Current()
	if err != nil {
		fmt.Fprintln(os.Stderr, "smithy roster:", err)
		return 1
	}
	for _, n := range notes {
		fmt.Fprintln(os.Stderr, "smithy roster:", n)
	}
	if len(args) == 0 || args[0] == "list" {
		show(r)
		return 0
	}
	if args[0] == "suggest" {
		return suggestMain(r, args[1:])
	}
	if args[0] == "resolve" {
		o, rest, err := flags(args[1:])
		if err == nil && len(rest) != 1 {
			err = errors.New("usage: smithy roster resolve <role> [--min <tier>]")
		}
		if err == nil {
			err = only(o, "min")
		}
		min := Cheap
		if err == nil && o["min"] != "" {
			min, err = ParseTier(o["min"])
		}
		if err == nil {
			if _, ok := r.Roles[rest[0]]; !ok {
				err = fmt.Errorf("unknown role %q (%s)", rest[0], strings.Join(r.RoleNames(), ", "))
			}
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "smithy roster:", err)
			return 2
		}
		e, why, err := Resolve(r, rest[0], min, nil)
		if err != nil {
			fmt.Println("-  # " + strings.Join(why, "; "))
			return 3
		}
		fmt.Printf("%s  # %s\n", e.ID, strings.Join(why, "; "))
		return 0
	}
	if err := edit(&r, args); err != nil {
		fmt.Fprintln(os.Stderr, "smithy roster:", err)
		return 1
	}
	if err := Save(r); err != nil {
		fmt.Fprintln(os.Stderr, "smithy roster:", err)
		return 1
	}
	fmt.Println("saved roster")
	return 0
}

func edit(r *Roster, args []string) error {
	if len(args) < 2 && args[0] != "limits" {
		return errUsage
	}
	r.Present = true
	if r.Roles == nil {
		r.Roles = builtIns()
	}
	switch args[0] {
	case "model":
		o, rest, err := flags(args[2:])
		if err != nil {
			return err
		}
		if err := only(o, "tier", "roles", "fallback"); err != nil {
			return err
		}
		if len(rest) != 1 {
			return errors.New("usage: smithy roster model " + args[1] + " <id> …")
		}
		id := rest[0]
		i := slices.IndexFunc(r.Models, func(e Entry) bool { return e.ID == id })
		switch args[1] {
		case "add":
			if i >= 0 {
				return fmt.Errorf("%s is already in the roster (model set)", id)
			}
			e, err := ParseID(id)
			if err != nil {
				return err
			}
			if o["tier"] == "" {
				return errors.New("model add needs --tier cheap|mid|strong")
			}
			r.Models = append(r.Models, e)
			i = len(r.Models) - 1
		case "set":
			if i < 0 {
				return fmt.Errorf("no model %s (model add)", id)
			}
		case "rm":
			if i < 0 {
				return fmt.Errorf("no model %s", id)
			}
			r.Models = slices.Delete(r.Models, i, i+1)
			return r.check()
		default:
			return errUsage
		}
		if v, ok := o["tier"]; ok {
			t, err := ParseTier(v)
			if err != nil {
				return err
			}
			r.Models[i].Tier = t
		}
		if v, ok := o["roles"]; ok {
			r.Models[i].Roles = list(v)
		}
		if v, ok := o["fallback"]; ok {
			r.Models[i].Fallback = list(v)
		}
		return r.check()
	case "role":
		o, rest, err := flags(args[2:])
		if err != nil {
			return err
		}
		if err := only(o, "spawn", "tools", "about"); err != nil {
			return err
		}
		if len(rest) != 1 {
			return errors.New("usage: smithy roster role " + args[1] + " <name> …")
		}
		name := rest[0]
		cur, had := r.Roles[name]
		switch args[1] {
		case "add", "set":
			if args[1] == "add" && had {
				return fmt.Errorf("role %s exists (role set)", name)
			}
			if args[1] == "set" && !had {
				return fmt.Errorf("no role %s (role add)", name)
			}
			if v, ok := o["spawn"]; ok {
				cur.Spawn = list(v)
			}
			if v, ok := o["tools"]; ok {
				cur.Tools = list(v)
			}
			if v, ok := o["about"]; ok {
				cur.About = v
			}
			return r.SetRole(name, cur)
		case "rm":
			return r.RemoveRole(name)
		}
		return errUsage
	case "limits":
		for _, kv := range args[1:] {
			k, v, _ := strings.Cut(kv, "=")
			n, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("%s: want a number", kv)
			}
			switch k {
			case "max_depth":
				r.Limits.MaxDepth = n
			case "max_running":
				r.Limits.MaxRunning = n
			default:
				return fmt.Errorf("unknown limit %s (max_depth, max_running)", k)
			}
		}
		return r.check()
	}
	return errUsage
}

func show(r Roster) {
	if !r.Present {
		fmt.Println("no roster yet: built-in roles only; add models with smithy roster model add")
	}
	fmt.Printf("limits: max_depth %d, max_running %d\n\nmodels:\n", r.Limits.MaxDepth, r.Limits.MaxRunning)
	for _, e := range r.Models {
		fb := ""
		if len(e.Fallback) > 0 {
			fb = "  fallback " + strings.Join(e.Fallback, ",")
		}
		fmt.Printf("  %-44s %-6s %s%s\n", e.ID, e.Tier, strings.Join(e.Roles, ","), fb)
	}
	fmt.Println("\nroles:")
	for _, n := range r.RoleNames() {
		role := r.Roles[n]
		kind := "custom"
		if IsBuiltIn(n) {
			kind = "built-in"
		}
		fmt.Printf("  %-12s %-8s spawn %-40s %s\n", n, kind, strings.Join(role.Spawn, ","), role.About)
	}
}

func suggestMain(r Roster, args []string) int {
	st, err := store.Open(store.DefaultPath())
	if err != nil {
		fmt.Fprintln(os.Stderr, "smithy roster:", err)
		return 1
	}
	defer st.Close()
	if len(args) == 0 {
		if _, err := Fresh(st, r); err != nil {
			fmt.Fprintln(os.Stderr, "smithy roster:", err)
			return 1
		}
		p, err := Pending(st, r)
		if err != nil {
			fmt.Fprintln(os.Stderr, "smithy roster:", err)
			return 1
		}
		if len(p) == 0 {
			fmt.Println("no suggestions")
			return 0
		}
		for _, s := range p {
			fmt.Println(s)
		}
		return 0
	}
	if len(args) != 3 || (args[0] != "accept" && args[0] != "decline") {
		fmt.Fprintln(os.Stderr, "usage: smithy roster suggest [accept|decline <id> <role>]")
		return 2
	}
	if args[0] == "decline" {
		err = Decline(st, args[1], args[2])
	} else if err = Accept(st, &r, args[1], args[2]); err == nil {
		err = Save(r)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "smithy roster:", err)
		return 1
	}
	fmt.Println(map[string]string{"accept": "accepted", "decline": "declined"}[args[0]], args[1], args[2])
	return 0
}
