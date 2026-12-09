package agents

import (
	"fmt"
	"os"
	"strings"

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
