package agents

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/catalog"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/data/auth"
)

// Ready is one agent smithy can drive: an installed CLI or an API provider with a stored key.
type Ready struct {
	Name    string `json:"name"`    // the session agent: a CLI name or api:<provider>
	Display string `json:"display"` // how the UIs name it: the catalog's name, or "<Provider> API"
	Kind    string `json:"kind"`    // cli or api
	Ready   bool   `json:"ready"`
	Detail  string `json:"detail"` // where it was found, or why it is missing
	Fix     string `json:"fix,omitempty"`
	// Installable says the app may run Fix for this agent (POST /v1/setup/agents/install).
	Installable bool `json:"installable,omitempty"`
}

// ReadyDeps is what DetectReady looks at; DefaultReadyDeps reads this machine.
type ReadyDeps struct {
	LookPath func(string) (string, error)
	Getenv   func(string) string
	Stored   func(string) string
	PathOnly bool // look for CLIs on PATH only, not in the usual install folders (the demo)
}

// DefaultReadyDeps reads PATH, the environment and smithy auth.
func DefaultReadyDeps() ReadyDeps {
	return ReadyDeps{LookPath: exec.LookPath, Getenv: os.Getenv, Stored: auth.Stored}
}

// InstallHint is the one command that installs each CLI.
var InstallHint = func() map[string]string {
	m := map[string]string{}
	for _, a := range KnownCLIs {
		m[a.Name] = a.Install
	}
	return m
}()

// apiName is how each API provider is written, for its "<Provider> API" display name.
var apiName = map[string]string{"anthropic": "Anthropic", "openai": "OpenAI", "gemini": "Gemini", "openrouter": "OpenRouter", "deepseek": "DeepSeek", "ollama": "Ollama"}

// DisplayName is how the TUI and the web name an agent: the catalog's name for a CLI,
// "<Provider> API" for api:<provider>[/model], else the name itself.
func DisplayName(name string) string {
	name = strings.TrimPrefix(name, "acp:")
	if p, ok := strings.CutPrefix(name, "api:"); ok {
		p, _, _ = strings.Cut(p, "/")
		if n := apiName[p]; n != "" {
			return n + " API"
		}
		if p != "" {
			return strings.ToUpper(p[:1]) + p[1:] + " API"
		}
	}
	if a, ok := catalog.Lookup(name); ok && a.Display != "" {
		return a.Display
	}
	return name
}

var apiKeyEnv = map[string]string{
	"anthropic":  "ANTHROPIC_API_KEY",
	"openai":     "OPENAI_API_KEY",
	"gemini":     "GEMINI_API_KEY",
	"openrouter": "OPENROUTER_API_KEY",
	"deepseek":   "DEEPSEEK_API_KEY",
}

// cliFolders are the install folders a daemon started outside a login shell may not have on PATH.
func cliFolders(cli, home string) []string {
	d := []string{
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, ".npm-global", "bin"),
		filepath.Join(home, ".bun", "bin"),
		"/opt/homebrew/bin",
		"/usr/local/bin",
	}
	if cli == "claude" {
		d = append([]string{filepath.Join(home, ".claude", "local")}, d...)
	}
	return d
}

// FindCLI is the path of cli's binary: PATH first, then the usual install folders.
func FindCLI(cli string, look func(string) (string, error), getenv func(string) string) (string, bool) {
	bin := Bin(cli)
	if p, err := look(bin); err == nil {
		return p, true
	}
	home := getenv("HOME")
	if home == "" {
		return "", false
	}
	for _, d := range cliFolders(cli, home) {
		p := filepath.Join(d, bin)
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
			return p, true
		}
	}
	return "", false
}

// DetectReady lists every CLI in CLIs order (Claude Code first), then every API provider, each
// ready or missing with the one action that fixes it.
func DetectReady(d ReadyDeps) []Ready {
	var out []Ready
	for _, c := range CLIs {
		var p string
		var ok bool
		if d.PathOnly {
			var err error
			p, err = d.LookPath(Bin(c))
			ok = err == nil
		} else {
			p, ok = FindCLI(c, d.LookPath, d.Getenv)
		}
		if ok {
			out = append(out, Ready{Name: c, Display: DisplayName(c), Kind: "cli", Ready: true, Detail: p})
			continue
		}
		_, runnable := InstallCommand(c)
		out = append(out, Ready{Name: c, Display: DisplayName(c), Kind: "cli", Detail: Bin(c) + " not found", Fix: InstallHint[c], Installable: runnable})
	}
	for _, p := range apiloop.Names() {
		r := Ready{Name: "api:" + p, Display: DisplayName("api:" + p), Kind: "api"}
		info, _ := apiloop.Lookup(p)
		svc := info.Service
		switch {
		case info.Custom && strings.TrimSpace(d.Stored(svc)) != "":
			r.Ready, r.Detail = true, info.BaseURL
		case svc == "":
			if path, err := d.LookPath("ollama"); err == nil {
				r.Ready, r.Detail = true, path
			} else {
				r.Detail, r.Fix = "ollama not found", "see ollama.com/download"
			}
		case strings.TrimSpace(d.Stored(svc)) != "":
			r.Ready, r.Detail = true, "smithy auth"
		default:
			r.Detail, r.Fix = "no key", "smithy auth set "+svc
			if env := apiKeyEnv[p]; env != "" && d.Getenv(env) != "" {
				r.Detail = env + " is set; smithy's API loop reads only smithy auth"
			}
		}
		out = append(out, r)
	}
	return out
}

// CLIPath is path with the folder of every CLI found off it appended, so a daemon started
// without the login shell's PATH still runs a CLI installed in a usual folder.
func CLIPath(path string, getenv func(string) string) string {
	look := func(bin string) (string, error) { return lookIn(path, bin) }
	parts := filepath.SplitList(path)
	for _, c := range CLIs {
		if _, err := look(Bin(c)); err == nil {
			continue
		}
		if p, ok := FindCLI(c, look, getenv); ok && !slices.Contains(parts, filepath.Dir(p)) {
			parts = append(parts, filepath.Dir(p))
		}
	}
	return strings.Join(parts, string(os.PathListSeparator))
}

// DefaultCLI is the agent CLI smithy agent runs when none is named, "" when that is no CLI of the
// catalog: AGENT_CMD, a pool, a path, or nothing installed.
func DefaultCLI(getenv func(string) string) string {
	path := CLIPath(getenv("PATH"), getenv)
	c := ResolveCLI(getenv, func(bin string) bool { _, err := lookIn(path, bin); return err == nil })
	if !slices.Contains(CLIs, c) {
		return ""
	}
	return c
}

func lookIn(path, bin string) (string, error) {
	for _, d := range filepath.SplitList(path) {
		p := filepath.Join(d, bin)
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
			return p, nil
		}
	}
	return "", exec.ErrNotFound
}
