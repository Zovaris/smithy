package agents

import (
	"bufio"
	"cmp"
	"fmt"
	"os"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/roster"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/roles"
	"github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

// configSource reads settings for roles: repo, then user, then default.
func configSource(key string) (string, bool) {
	v, _, err := config.Effective(key)
	return v, err == nil && v != ""
}

// RunRole runs o on its role's chain: each entry in turn until one finishes without a usage
// limit, quota or auth error. A fallback is said on stderr and recorded as a role_fallback event;
// when every entry fails it stops with ExitLimited and names them all. A write run moves on only
// while it has changed nothing (the pool's own rule). An empty chain is a plain Run.
func RunRole(o Options) int {
	chain := roles.Chain(o.Role, configSource)
	var runnable []roles.Entry
	for _, e := range chain {
		if e.Agent != roles.Session {
			runnable = append(runnable, e)
		}
	}
	if len(runnable) == 0 {
		return Run(o)
	}
	if o.Bg {
		return runEntry(o, runnable[0], nil)
	}
	var tried []roles.Tried
	for i, e := range runnable {
		why := ""
		rc := 0
		if roles.Faked(e) {
			why = "usage limit (fake)"
		} else {
			rc = runEntry(o, e, &why)
			if why == "" {
				return rc
			}
		}
		tried = append(tried, roles.Tried{Entry: e, Reason: why})
		if i+1 < len(runnable) {
			note := roles.Note(o.Role, e, runnable[i+1], why)
			fmt.Fprintln(os.Stderr, "smithy agent:", note)
			_ = events.Append(events.Event{Kind: "role_fallback", Agent: e.Agent, Model: e.Model, Detail: note})
		}
	}
	err := roles.Exhausted(o.Role, tried)
	fmt.Fprintln(os.Stderr, "smithy agent:", err)
	_ = events.Append(events.Event{Kind: "limited", Detail: err.Error()})
	return ExitLimited
}

// runEntry runs o on one entry; why gets the failover reason when the run should move on.
func runEntry(o Options, e roles.Entry, why *string) int {
	cli, prov := roles.Resolve(e, configSource)
	if strings.HasPrefix(cli, "acp:") {
		os.Setenv("AGENT_PROTOCOL", "acp")
		cli = strings.TrimPrefix(cli, "acp:")
	}
	os.Setenv("AGENT_CLI", cli)
	os.Unsetenv("AGENT_CMD")
	o.Model, o.Provider, o.fail = e.Model, prov, why
	if prov != "" && why != nil {
		if _, err := ProviderEnv(prov); err != nil {
			fmt.Fprintln(os.Stderr, "smithy agent:", err)
			*why = "auth"
			return 1
		}
	}
	return Run(o)
}

// ProviderEnv is the env that points the run's CLI at provider name, with its key from smithy's
// auth store (never a setting, an env var a repo could name, or an argument).
func ProviderEnv(name string) ([]string, error) {
	p, ok := roles.LookupProvider(name, configSource)
	if !ok {
		return nil, fmt.Errorf("provider %s: no provider.%s.url setting", name, name)
	}
	return p.Env(auth.Stored(roles.KeyService(name)))
}

// rosterRole maps a --role value to a roster role and its minimum tier: the old role names keep
// their meaning (cheap and strong build, decisions decide at top, main orchestrate); tier, when it is a
// tier name (from --model), sets the minimum.
func rosterRole(role, tier string) (string, string) {
	min := "cheap"
	switch role {
	case "cheap":
		role = roster.Build
	case "strong":
		role, min = roster.Build, "strong"
	case "decisions":
		role, min = roster.Decide, "top"
	case "main":
		role, min = roster.Orchestrate, "strong"
	}
	if roster.Tier(tier).Rank() >= 0 {
		min = tier
	}
	return role, min
}

// rosterPlan is the entries a run of role at tier min tries in turn: the resolved model, then its
// fallbacks. With none, ask (nil: nobody to ask) is asked once for a model id, which is saved
// with the role; no answer means the session model, said in note. note is what gets logged.
func rosterPlan(role, min string, ask func(question string) string) ([]roster.Entry, string, error) {
	r, notes, err := roster.Current()
	if err != nil {
		return nil, "", err
	}
	for _, n := range notes {
		fmt.Fprintln(os.Stderr, "smithy:", n)
	}
	e, why, err := roster.Resolve(r, role, roster.Tier(min), harnessInstalled)
	if err == nil {
		return r.Chain(e), strings.Join(why, "; "), nil
	}
	if ask != nil {
		id := strings.TrimSpace(ask(fmt.Sprintf("No roster model has role %s at tier %s or above. Model id to add (<harness>:<provider>/<model>), empty for the session model: ", role, min)))
		if id != "" {
			n, perr := roster.ParseID(id)
			if perr != nil {
				return nil, "", perr
			}
			n.Tier, n.Roles = roster.Tier(min), []string{role}
			if old, ok := r.Find(id); ok {
				n = old
				n.Roles = append(n.Roles, role)
				for i := range r.Models {
					if r.Models[i].ID == id {
						r.Models[i] = n
					}
				}
			} else {
				r.Models = append(r.Models, n)
			}
			if err := roster.Save(r); err != nil {
				return nil, "", err
			}
			return []roster.Entry{n}, strings.Join(append(why, "added "+id+" for role "+role), "; "), nil
		}
	}
	return nil, strings.Join(append(why, "using the session model"), "; "), nil
}

// nobodyToAsk is an autonomous or launched worker, or a run with no terminal on stdin.
func nobodyToAsk(o Options) bool {
	if os.Getenv(WorkerEnv) != "" || o.Profile == "auto" || o.Bg {
		return true
	}
	fi, err := os.Stdin.Stat()
	return err != nil || fi.Mode()&os.ModeCharDevice == 0
}

func askLine(q string) string {
	fmt.Fprint(os.Stderr, q)
	l, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	return l
}

// RunRoster runs o for role at tier min on the roster: the resolved model, then each fallback on
// a usage limit, quota or auth error. The pick and its reasons are logged (roster_resolve event),
// and every try is recorded as an attempt event. label is the role as the caller named it (an old
// role name such as cheap), for the fallback lines.
func RunRoster(o Options, role, min, label string) int {
	var ask func(string) string
	if !nobodyToAsk(o) {
		ask = askLine
	}
	plan, note, err := rosterPlan(role, min, ask)
	if err != nil {
		fmt.Fprintln(os.Stderr, "smithy agent:", err)
		return 2
	}
	fmt.Fprintln(os.Stderr, "smithy agent: roster:", note)
	model := "session"
	if len(plan) > 0 {
		model = plan[0].ID
	}
	_ = events.Append(events.Event{Kind: "roster_resolve", Model: model, Detail: note})
	if len(plan) == 0 {
		o.Model = ""
		return Run(o)
	}
	return runPlan(o, plan, role, label, nil)
}

// RunModelChain runs o on the roster model id, then on each of its roster fallbacks after a usage
// limit, quota or auth error, all in this run; record, when set, is told each try ("<id>: <result>").
// An id that is not in the roster runs alone; "" is the harness default.
func RunModelChain(o Options, id string, record func(string)) int {
	if id == "" {
		return Run(o)
	}
	e, err := roster.ParseID(id)
	if err != nil {
		fmt.Fprintln(os.Stderr, "smithy agent:", err)
		return 2
	}
	plan := []roster.Entry{e}
	if r, _, err := roster.Current(); err == nil {
		if f, ok := r.Find(id); ok {
			plan = r.Chain(f)
		}
	}
	return runPlan(o, plan, o.Role, cmp.Or(o.Role, "spawned task"), record)
}

// runPlan runs o on each entry of plan in turn until one finishes without a usage limit, quota or
// auth error; every try is an attempt event and is told to record.
func runPlan(o Options, plan []roster.Entry, role, label string, record func(string)) int {
	var tried []roles.Tried
	entry := func(e roster.Entry) roles.Entry { return roles.Entry{Agent: e.Harness, Model: e.CLIModel()} }
	for i, e := range plan {
		oe := o
		if e.Effort != "" {
			oe.Effort, _ = ClampEffort(e.Effort)
		}
		re := entry(e)
		if o.Bg {
			return runEntry(oe, re, nil)
		}
		why := ""
		rc := 0
		if roles.Faked(re) {
			why = "usage limit (fake)"
		} else {
			rc = runEntry(oe, re, &why)
		}
		res := why
		if res == "" {
			res = fmt.Sprintf("finished, exit %d", rc)
		}
		_ = events.Append(events.Event{Kind: "attempt", Agent: e.Harness, Model: e.ID, Detail: fmt.Sprintf("role %s try %d: %s", role, i+1, res)})
		if record != nil {
			record(e.ID + ": " + res)
		}
		if why == "" {
			return rc
		}
		tried = append(tried, roles.Tried{Entry: re, Reason: why})
		if i+1 < len(plan) {
			note := roles.Note(label, re, entry(plan[i+1]), why)
			fmt.Fprintln(os.Stderr, "smithy agent:", note)
			_ = events.Append(events.Event{Kind: "role_fallback", Agent: e.Harness, Model: e.ID, Detail: note})
		}
	}
	err := roles.Exhausted(label, tried)
	fmt.Fprintln(os.Stderr, "smithy agent:", err)
	_ = events.Append(events.Event{Kind: "limited", Detail: err.Error()})
	return ExitLimited
}
