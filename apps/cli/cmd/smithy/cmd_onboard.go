package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/catalog"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/roster"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/mcp"
)

const onboardUsage = `usage: smithy onboard [--detect]
Sets up your roster: finds the agent harnesses on this machine, asks which model you want for each
tier (cheap, mid, strong, and top for decisions), proposes a roster, shows what changes, and saves on your yes. One harness
gets the classic preset: its own models, so nothing changes for you. Run it again after adding a
harness: it starts from your roster and shows a diff, never touching entries you edited.
  --detect   print what was found, the proposal and its diff; saves nothing, asks nothing
Only you start it: it needs a terminal, and a launched worker or agent session is refused.`

func registerOnboard() {
	register("onboard", "set up your roster: detect harnesses and models, propose, save on yes", onboardUsage, "--detect", onboardMain)
}

func found() []roster.Found {
	var out []roster.Found
	for _, a := range catalog.Known {
		if _, ok := agents.FindCLI(a.Name, exec.LookPath, os.Getenv); !ok {
			continue
		}
		f := roster.Found{Harness: a.Name, Tiers: map[roster.Tier]string{}}
		for _, t := range roster.Tiers {
			if m, err := config.ModelFor(a.Tier, string(t)); err == nil && m != "" {
				f.Tiers[t] = m
			}
		}
		f.Models = listModels(a.Models)
		out = append(out, f)
	}
	return out
}

func listModels(cmd []string) []string {
	if len(cmd) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, cmd[0], cmd[1:]...).Output()
	if err != nil {
		return nil
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.ContainsAny(l, " \t") {
			out = append(out, l)
		}
	}
	return out
}

func startedByPerson() bool {
	return terminal(os.Stdin) && terminal(os.Stdout) && os.Getenv(agents.WorkerEnv) == "" && os.Getenv("SMITHY_SESSION_KEY") == ""
}

func onboardMain(args []string) int {
	detect := len(args) == 1 && args[0] == "--detect"
	if len(args) > 0 && !detect {
		fmt.Fprintln(os.Stderr, onboardUsage)
		return 2
	}
	cur, notes, err := roster.Current()
	if err != nil {
		fmt.Fprintln(os.Stderr, "smithy onboard:", err)
		return 1
	}
	for _, n := range notes {
		fmt.Fprintln(os.Stderr, "smithy onboard:", n)
	}
	f := found()
	if detect {
		if len(f) == 0 {
			fmt.Println("no agent harness found on this machine")
			return 3
		}
		for _, h := range f {
			fmt.Printf("harness %s: tiers %s; %d listed models\n", h.Harness, roster.TierList(h.Tiers), len(h.Models))
		}
		fmt.Println()
		roster.Propose(f, cur).Report(os.Stdout, cur)
		return 0
	}
	if !startedByPerson() {
		fmt.Fprintln(os.Stderr, "smithy onboard: only you start it, from a terminal; an agent can suggest it (or use --detect to look)")
		return 2
	}
	return roster.Onboard(os.Stdin, os.Stdout, f, cur, roster.Save)
}

const onboardPrompt = `Set up my smithy roster, as a short conversation. I started this; you never start it yourself.

1. Run ` + "`smithy onboard --detect`" + ` and read what it found: the harnesses, the model I use for each tier, the models each lists, the roster I have now.
2. Ask me which models I want to use, and anything I already know (good at X, too pricey, not for review). Name only models the output listed or I name. If I have one harness, offer its classic preset (top: decide; strong: orchestrate, plan, decide; mid: build, test, review; cheap: explore, docs, watch).
3. Propose a roster: a tier and roles for each model. Flag every role no model has. Show it as a diff against my current roster, entries I edited stay as they are.
4. Only after I say yes, save it: smithy roster model add <id> --tier <t> --roles <a,b> (or model set for an existing one). Then run smithy roster to show the result.
If I say no or stop, save nothing.`

func onboardPrompts() []mcp.Prompt {
	return []mcp.Prompt{{
		Name:        "onboard",
		Description: "Set up or update your smithy roster: detect harnesses and models, ask, propose, save on your yes",
		Text:        onboardPrompt,
	}}
}
