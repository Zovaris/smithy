package agents

import (
	"fmt"
	"os"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/catalog"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/pty"
)

// runPTY runs s in a terminal. The hook comes from $SMITHY_HOOK_URL and $SMITHY_HOOK_TOKEN (the
// daemon sets both for the task); a harness with a hook installer gets its hooks through a settings
// file, any other has permission prompts read off its output.
func runPTY(s Spec, o Options, prompt string, env []string, out *os.File) int {
	opt := pty.Options{Dir: o.Cwd, Env: env, Prompt: prompt, Out: out, Timeout: o.Timeout}
	argv := s.Argv
	hooked := false
	if c, ok := catalog.Lookup(s.Harness); ok && c.Hooks != "" {
		if body, err := pty.Settings(c.Hooks); err == nil {
			if f, err := os.CreateTemp("", "smithy-hooks-*.json"); err == nil {
				defer os.Remove(f.Name())
				_, werr := f.WriteString(body)
				if f.Close() == nil && werr == nil {
					argv = append(append([]string{}, argv...), "--settings", f.Name())
					hooked = true
				}
			}
		}
	}
	opt.Heuristic = !hooked
	getenv := func(k string) string {
		for i := len(env) - 1; i >= 0; i-- {
			if len(env[i]) > len(k) && env[i][:len(k)] == k && env[i][len(k)] == '=' {
				return env[i][len(k)+1:]
			}
		}
		return os.Getenv(k)
	}
	if h, ok := pty.HookFromEnv(getenv); ok {
		opt.Notify = func(state string) { _ = h.Post(state) }
	}
	rc, err := pty.Run(argv, opt)
	if err != nil {
		fmt.Fprintf(out, "smithy agent: pty: %v\n", err)
		if rc == 0 {
			rc = 1
		}
	}
	return rc
}
