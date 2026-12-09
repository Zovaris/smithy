package daemon

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// MigrateUsage is `smithy migrate`'s help.
const MigrateUsage = `usage: smithy migrate from [<session id | transcript path>] [--harness claude|codex|opencode]
                           [--dir <folder>] [--to <harness>[:<model>]] [--limit N] [--json]
Continue a conversation from another harness in smithy. Without a session it lists the newest
sessions of Claude Code, Codex and OpenCode on this machine (their own local stores, read only)
and, in a terminal, asks which one. With a session id or the path of its transcript (it must lie
in that harness's store) it starts a smithy session in the same folder (--dir to change it) on
--to (default: your usual agent). The new session starts from a short quoted summary of the
original, never its full transcript, and says how to resume the original in its own harness. Everything read from the other harness is treated as untrusted text.`

// MigrateEnv is what MigrateCmd talks to; tests pass their own daemon and answers.
type MigrateEnv struct {
	// Client reaches the daemon; nil starts or finds the local one.
	Client   func() (*Client, error)
	In       io.Reader
	TTY      bool
	Out, Err io.Writer
}

// MigrateCmd runs `smithy migrate`.
func MigrateCmd(args []string, env MigrateEnv) int {
	fail := func(err error) int {
		fmt.Fprintln(env.Err, "smithy migrate:", text.FirstLine(err.Error()))
		return 1
	}
	if len(args) == 0 || args[0] != "from" {
		fmt.Fprintln(env.Err, MigrateUsage)
		return 2
	}
	var harness, dir, to, ref string
	limit, asJSON := 20, false
	for i := 1; i < len(args); i++ {
		a := args[i]
		val := func() (string, bool) {
			if k, v, ok := strings.Cut(a, "="); ok && strings.HasPrefix(k, "--") {
				return v, true
			}
			if i+1 < len(args) {
				i++
				return args[i], true
			}
			return "", false
		}
		name, _, _ := strings.Cut(a, "=")
		switch name {
		case "--json":
			asJSON = true
		case "--harness", "--dir", "--to", "--limit":
			v, ok := val()
			if !ok {
				return fail(fmt.Errorf("%s needs a value", name))
			}
			switch name {
			case "--harness":
				harness = v
			case "--dir":
				dir = v
			case "--to":
				to = v
			default:
				n, err := strconv.Atoi(v)
				if err != nil || n < 1 || n > 100 {
					return fail(errors.New("--limit is a number from 1 to 100"))
				}
				limit = n
			}
		default:
			if strings.HasPrefix(a, "-") || ref != "" {
				fmt.Fprintln(env.Err, MigrateUsage)
				return 2
			}
			ref = a
		}
	}
	mk := env.Client
	if mk == nil {
		mk = startedClient
	}
	c, err := mk()
	if err != nil {
		return fail(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if ref == "" {
		list, err := c.ImportableSessions(ctx, limit)
		if err != nil {
			return fail(err)
		}
		if harness != "" {
			kept := list[:0]
			for _, s := range list {
				if s.Harness == harness {
					kept = append(kept, s)
				}
			}
			list = kept
		}
		if asJSON {
			b, _ := json.MarshalIndent(list, "", "  ")
			fmt.Fprintln(env.Out, string(b))
			return 0
		}
		if len(list) == 0 {
			fmt.Fprintln(env.Out, "no sessions found in the Claude Code, Codex or OpenCode stores on this machine")
			return 0
		}
		for i, s := range list {
			fmt.Fprintf(env.Out, "%2d  %-8s %s  %s  %s\n", i+1, s.Harness, text.Ago(time.Since(s.Updated)), s.Title, s.Dir)
		}
		if !env.TTY || env.In == nil {
			fmt.Fprintln(env.Out, "\nimport one: smithy migrate from <id>   (ids: --json)")
			return 0
		}
		fmt.Fprint(env.Out, "\nimport which? [number, empty to cancel] ")
		line, _ := bufio.NewReader(env.In).ReadString('\n')
		line = strings.TrimSpace(line)
		if line == "" {
			return 0
		}
		n, err := strconv.Atoi(line)
		if err != nil || n < 1 || n > len(list) {
			return fail(errors.New("not one of the listed numbers"))
		}
		harness, ref = list[n-1].Harness, list[n-1].ID
	}
	got, err := c.ImportSession(ctx, harness, ref, dir, to)
	if err != nil {
		return fail(err)
	}
	if asJSON {
		b, _ := json.MarshalIndent(got, "", "  ")
		fmt.Fprintln(env.Out, string(b))
		return 0
	}
	fmt.Fprintf(env.Out, "imported %s session %s into smithy session %s (%s)\nresume the original there: %s\n", got.Harness, got.Source, got.Session, got.Dir, got.Resume)
	return 0
}
