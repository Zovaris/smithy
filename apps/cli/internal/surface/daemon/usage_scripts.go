package daemon

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usagescript"
	authstore "github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
)

// scriptRun is a usage script's last answer: the agent it reports for, the report or why there is
// none, and when. busy marks a refresh in flight.
type scriptRun struct {
	name, agent string
	at          time.Time
	report      usagescript.Report
	err         string
	busy        bool
}

// usageSetting reads a usage.* setting from the user's own file only: a repo must not point a
// script at a provider's key.
func usageSetting(key, fallback string) string {
	v, _ := config.UserGet(key, fallback)
	return strings.TrimSpace(v)
}

func usageMinutes(key string, fallback, lo, hi int) int {
	n, err := strconv.Atoi(usageSetting(key, ""))
	if err != nil {
		return fallback
	}
	return min(hi, max(lo, n))
}

// usageBind is the provider script name is bound to (usage.<name>.provider, else the provider of
// its own name) with that provider's stored key, and the agent the report shows as
// (usage.<name>.agent, else api:<provider>, else the script's name).
func usageBind(name string) (b usagescript.Bind, agent, problem string) {
	p := usageSetting("usage."+name+".provider", "")
	info, ok := apiloop.Lookup(cmpOr(p, name))
	switch {
	case ok:
		b = usagescript.Bind{Provider: cmpOr(p, name), BaseURL: info.BaseURL, Key: authstore.Stored(info.Service)}
		agent = "api:" + b.Provider
	case p != "":
		return b, cmpOr(usageSetting("usage."+name+".agent", ""), name), "usage." + name + ".provider names " + p + ", which is not a provider smithy knows"
	default:
		agent = name
	}
	b.Env = agents.Scrub(os.Environ())
	return b, cmpOr(usageSetting("usage."+name+".agent", ""), agent), ""
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// usageScripts is each script of ~/.smithy/usage with its last answer. A script never run is run
// now (all at once, each to its timeout); one whose answer is older than usage.interval is run
// again behind the answer already held, so a read never waits on a script twice.
func (sv *Server) usageScripts(ctx context.Context, now time.Time) []scriptRun {
	dir := filepath.Join(layout.Home(), "usage")
	if _, err := os.Stat(dir); err != nil {
		return nil
	}
	adapter, _ := usagescript.Adapter(filepath.Join(layout.Home(), "cache"))
	scripts := usagescript.List(dir, exec.LookPath, adapter)
	every := time.Duration(usageMinutes("usage.interval", 5, 1, 24*60)) * time.Minute
	timeout := time.Duration(usageMinutes("usage.timeout", 20, 1, 120)) * time.Second

	l := &sv.limits
	var wg sync.WaitGroup
	for _, s := range scripts {
		l.mu.Lock()
		if l.scripts == nil {
			l.scripts = map[string]*scriptRun{}
		}
		run := l.scripts[s.Name]
		first := run == nil
		if first {
			run = &scriptRun{name: s.Name}
			l.scripts[s.Name] = run
		}
		due := !run.busy && (first || now.Sub(run.at) >= every)
		if due {
			run.busy = true
		}
		l.mu.Unlock()
		if !due {
			continue
		}
		work := func() {
			b, agent, problem := usageBind(s.Name)
			got := scriptRun{name: s.Name, agent: agent, at: time.Now(), err: problem}
			if problem == "" {
				// The run outlives the request that started it: it is the daemon's, not the reader's.
				r, err := usagescript.Run(context.WithoutCancel(ctx), s, b, timeout, sv.log)
				if got.report = r; err != nil {
					got.err = err.Error()
				}
			}
			l.mu.Lock()
			*l.scripts[s.Name] = got
			l.mu.Unlock()
		}
		if first {
			wg.Go(work)
		} else {
			go work()
		}
	}
	wg.Wait()

	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]scriptRun, 0, len(scripts))
	for _, s := range scripts {
		if run := l.scripts[s.Name]; run != nil && !run.at.IsZero() {
			out = append(out, *run)
		}
	}
	return out
}
