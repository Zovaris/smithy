package auto

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/work/plan"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// Usage is the text for `smithy auto --help`.
const Usage = `usage: smithy auto on | off | poll [--source <s>] | take [--max <n>] | report <source:id> <state> [--pr <url>] [--needs-person] | status [--json] | serve [--agent <cli>] [--once] [--max-hours <n>]
Autonomous intake (settings auto.*; state in ~/.smithy/auto/state.json).
  on, off turns auto mode on or off (auto.enabled, user settings; default off): the daemon polls and
          launches only while it is on, from its next tick; auto.paused holds launches while on
  poll    polls each source in auto.sources once and queues new qualified issues, one line each:
          auto <source> <id> queued <model|-> <speed|-> <url>
  take    moves the issues the daily cap (auto.max_per_day) and window (auto.hours) allow into a
          new task dir out of git (~/.smithy/plans/<repo>/auto-<date>-<n>); prints "<dir> <count>" or
          "auto none: <why>"
  report  writes back to the issue: started, ready, completed or blocked (GitHub: a comment; Linear: a comment,
          the workflow state and the PR attached); the issue is <source>:<id> (linear:TES-1 or
          linear:<uuid>) or a bare id taken by auto take; blocked --needs-person skips the retry on a
          stronger model, for what no model can solve
  specs   an issue in one of auto.spec_statuses gets a spec below its text instead of a build; the
          serve loop writes them, a person approves one by moving it to one of auto.statuses
  status  queue, specs, today's count and cap, hours, last poll per source, watcher alive or stale, serve
  serve   the unattended loop in the foreground (via smithy daemon), no tokens while idle: polls every auto.every and per
          task dir from take starts one headless orchestrator (smithy agent with the auto profile, running
          tend auto once <dir>, log in ~/.smithy/auto/sessions/), one at a time; --agent <cli> (default
          auto.agent), --once (one cycle), --max-hours <n>; a live view in a terminal (Esc, q or Ctrl+C
          asks first), one line per event otherwise; stopping leaves the orchestrator and workers running
Exit 1 = a source failed to open, 2 = bad usage or settings, 3 = no access to a source.`

// taskDir makes the task dir for take, always out of git (~/.smithy/plans/<repo>/<slug>), so
// intake never leaves files in the target repo; tests replace it.
var taskDir = plan.LocalTaskDir

// Main runs `smithy auto`.
func Main(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, Usage)
		return 2
	}
	if (args[0] == "on" || args[0] == "off") && len(args) == 1 {
		if err := SetEnabled(args[0] == "on"); err != nil {
			fmt.Fprintln(os.Stderr, "smithy auto:", errText(err))
			return 1
		}
		fmt.Println("auto", args[0])
		return 0
	}
	s, err := LoadSettings()
	if err != nil {
		fmt.Fprintln(os.Stderr, "smithy auto:", errText(err))
		return 2
	}
	flags := map[string]string{}
	var pos []string
	for i := 1; i < len(args); i++ {
		a := args[i]
		switch a {
		case "--source", "--max", "--pr":
			if i+1 >= len(args) {
				fmt.Fprintf(os.Stderr, "smithy auto: %s needs a value\n", a)
				return 2
			}
			i++
			flags[a] = args[i]
		case "--json", "--needs-person":
			flags[a] = "1"
		default:
			pos = append(pos, a)
		}
	}
	switch args[0] {
	case "poll":
		if len(pos) > 0 {
			break
		}
		lines, code := PollLines(s, flags["--source"])
		for _, l := range lines {
			fmt.Println(l)
		}
		return code
	case "take":
		max := 0
		if v, ok := flags["--max"]; ok {
			if max, err = strconv.Atoi(v); err != nil || max < 1 {
				fmt.Fprintln(os.Stderr, "smithy auto: --max takes a number >= 1")
				return 2
			}
		}
		if len(pos) > 0 {
			break
		}
		r, err := Take(s, max, taskDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "smithy auto:", errText(err))
			return 1
		}
		if r.Count == 0 {
			fmt.Println("auto none:", r.Why)
		} else {
			fmt.Println(r.Dir, r.Count)
		}
		return 0
	case "report":
		if len(pos) != 2 {
			break
		}
		// workers never report: a worker writing blocked would queue itself on a stronger model
		if item := os.Getenv("SMITHY_WARDEN_ITEM"); item != "" {
			fmt.Fprintln(os.Stderr, "smithy auto: report refused: warden workers ("+Clean(item)+") don't report issues; set your card's state and the orchestrator reports")
			return 2
		}
		srcs, openErr := s.Open("")
		// An agent has no key when it is set in the daemon's environment only (agents.Scrub).
		keep := errors.Is(openErr, ErrNoAccess) && canKeep(srcs, pos[0], pos[1])
		if len(srcs) == 0 && !keep {
			fmt.Fprintln(os.Stderr, "smithy auto:", errText(openErr))
			return openCode(openErr)
		}
		if pos[1] == "blocked" && s.RetryStronger && flags["--needs-person"] == "" {
			if model, ok, err := Retry(pos[0]); err != nil {
				fmt.Fprintln(os.Stderr, "smithy auto: retry:", Clean(err.Error()))
			} else if ok {
				fmt.Println("auto retry", pos[0], "on", model)
				return 0
			}
		}
		if keep {
			if err := keepReport(srcs, pos[0], pos[1], flags["--pr"]); err != nil {
				fmt.Fprintln(os.Stderr, "smithy auto:", Clean(err.Error()))
				return 1
			}
			fmt.Println("auto report kept, smithy serve sends it:", pos[0], pos[1])
			return 0
		}
		if err := Report(srcs, pos[0], pos[1], flags["--pr"]); err != nil {
			fmt.Fprintln(os.Stderr, "smithy auto:", Clean(err.Error()))
			if openErr != nil {
				fmt.Fprintln(os.Stderr, "smithy auto:", Clean(openErr.Error()))
			}
			if errors.Is(err, ghx.ErrNoGitHub) || errors.Is(err, ErrNoAccess) {
				return 3
			}
			if errors.Is(err, ErrAmbiguous) {
				return 2
			}
			return 1
		}
		fmt.Println("auto reported", pos[0], pos[1])
		return 0
	case "status":
		if len(pos) > 0 {
			break
		}
		st, err := StatusOf(s)
		if err != nil {
			fmt.Fprintln(os.Stderr, "smithy auto: state:", errText(err))
			return 1
		}
		if flags["--json"] != "" {
			b, _ := json.MarshalIndent(st, "", "  ")
			fmt.Println(string(b))
			return 0
		}
		printStatus(st)
		return 0
	}
	fmt.Fprintln(os.Stderr, Usage)
	return 2
}

// PollLines polls once (all sources, or only) and returns the queued lines and an exit code.
// smithy wait auto uses it too.
func PollLines(s Settings, only string) ([]string, int) {
	srcs, openErr := s.Open(only)
	if openErr != nil {
		fmt.Fprintln(os.Stderr, "smithy auto:", Clean(openErr.Error()))
	}
	if len(srcs) == 0 {
		return nil, openCode(openErr)
	}
	got, err := Poll(s, srcs, os.Stderr)
	var lines []string
	for _, q := range got {
		lines = append(lines, q.Line())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "smithy auto: poll:", Clean(err.Error()))
		if errors.Is(err, ErrNoAccess) || errors.Is(err, ghx.ErrNoGitHub) || strings.Contains(err.Error(), ghx.ErrNoGitHub.Error()) {
			return lines, 3
		}
		return lines, 1
	}
	return lines, 0
}

func printStatus(st Status) {
	alive := "stale"
	if st.Alive {
		alive = "alive"
	}
	fmt.Printf("watcher: %s (every %ds)\n", alive, st.Every)
	if sv := st.Serve; sv.State == "not running" {
		fmt.Println("serve: not running (start: smithy auto serve)")
	} else {
		fmt.Printf("serve: %s (pid %d, agent %s, last cycle %s, %s)\n", sv.State, sv.PID, sv.Agent, sv.LastCycle.Format(time.RFC3339), sv.Loop)
		if sv.SessionLog != "" {
			fmt.Printf("  orchestrator pid %d, log %s\n", sv.SessionPID, sv.SessionLog)
		}
	}
	for _, src := range st.Sources {
		last := "never"
		if t, ok := st.LastPoll[src]; ok {
			last = t.Format(time.RFC3339)
		}
		fmt.Printf("source %s: last poll %s\n", src, last)
	}
	specs := ""
	if st.SpecsToday > 0 {
		specs = fmt.Sprintf(" (%d launched, %s)", st.Today-st.SpecsToday, text.Plural(st.SpecsToday, "spec run", "spec runs"))
	}
	fmt.Printf("today: %d/%d%s\n", st.Today, st.Cap, specs)
	hours, open := "any time", "open"
	if st.Hours != "" {
		hours = st.Hours
	}
	if !st.OpenNow {
		open = "closed"
	}
	fmt.Printf("hours: %s (%s now)\n", hours, open)
	fmt.Printf("queue: %d\n", st.Queued)
	for _, q := range st.Queue {
		fmt.Printf("  %s %s %s %s %s\n", q.Source, q.ID, dash(q.Model), dash(q.Speed), q.URL)
	}
	if len(st.Specs) > 0 {
		fmt.Printf("specs: %d\n", len(st.Specs))
	}
	for _, sp := range st.Specs {
		fmt.Printf("  %s %s %s %s\n", sp.Source, sp.ID, sp.Doing(st.Serve), Clean(sp.URL))
	}
}

// openCode is the exit code when no source opened: 3 for no access, else 1.
func openCode(err error) int {
	if err == nil || errors.Is(err, ErrNoAccess) {
		return 3
	}
	return 1
}

func errText(err error) string {
	if err == nil {
		return "no source opened"
	}
	return Clean(err.Error())
}
