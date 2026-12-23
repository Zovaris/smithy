// Package deps adds dependencies for an unattended worker: only the ones a person approved with the
// plan of the idea it builds, with the project's own package manager and without install scripts.
package deps

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
)

const Usage = `usage: smithy deps add [--dev] [--with <manager>] <package>...
  For an unattended worker on an issue of a chat idea: adds packages to the project in the current
  folder. Only the packages the approved plan names; any other is refused and noted on the issue, so
  a person can allow it. The manager comes from the project's lockfile or manifest; --with names it in a
  new project: ` + "bun, npm, pnpm, yarn, go, cargo, uv, poetry" + `. Install scripts of packages don't run.
  Exit 3: not approved.`

type manager struct {
	name  string
	files []string // any of these in the project says it is used
	add   []string
	dev   string // flag for a development dependency, "" when it has none
}

// managers in the order they are looked for: a lockfile before a manifest several of them share.
var managers = []manager{
	{"bun", []string{"bun.lock", "bun.lockb"}, []string{"bun", "add", "--ignore-scripts"}, "--dev"},
	{"pnpm", []string{"pnpm-lock.yaml"}, []string{"pnpm", "add", "--ignore-scripts"}, "--save-dev"},
	{"yarn", []string{"yarn.lock"}, []string{"yarn", "add"}, "--dev"},
	{"uv", []string{"uv.lock"}, []string{"uv", "add"}, "--dev"},
	{"poetry", []string{"poetry.lock"}, []string{"poetry", "add"}, "--group=dev"},
	{"go", []string{"go.mod"}, []string{"go", "get"}, ""},
	{"cargo", []string{"Cargo.toml"}, []string{"cargo", "add"}, "--dev"},
	{"npm", []string{"package-lock.json", "package.json"}, []string{"npm", "install", "--ignore-scripts"}, "--save-dev"},
}

func find(dir, name string) (manager, error) {
	for _, m := range managers {
		if name != "" {
			if m.name == name {
				return m, nil
			}
			continue
		}
		for _, f := range m.files {
			if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
				return m, nil
			}
		}
	}
	if name != "" {
		return manager{}, fmt.Errorf("unknown manager %q", auto.Clean(name))
	}
	return manager{}, errors.New("this folder has no lockfile or manifest; name the manager with --with")
}

// Main is `smithy deps`.
func Main(args []string, out, errw io.Writer) int {
	return run(args, os.Getenv(agents.WorkerEnv), out, errw, func(argv []string) error {
		c := exec.Command(argv[0], argv[1:]...)
		c.Env = append(agents.Scrub(os.Environ()), "YARN_ENABLE_SCRIPTS=false", "npm_config_ignore_scripts=true")
		c.Stdout, c.Stderr = out, errw
		return c.Run()
	})
}

func run(args []string, worker string, out, errw io.Writer, do func([]string) error) int {
	fail := func(code int, format string, a ...any) int {
		fmt.Fprintf(errw, "smithy deps: "+format+"\n", a...)
		return code
	}
	if len(args) < 2 || args[0] != "add" {
		fmt.Fprintln(errw, Usage)
		return 2
	}
	with, dev := "", false
	var pkgs []string
	for i := 1; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--dev" || a == "-d" || a == "-D":
			dev = true
		case a == "--with" && i+1 < len(args):
			i++
			with = args[i]
		case !auto.PackageName(a):
			return fail(2, "%q is not a package name (no flags, paths or URLs)", auto.Clean(a))
		default:
			pkgs = append(pkgs, a)
		}
	}
	batch, item, _ := strings.Cut(worker, "/")
	if len(pkgs) == 0 {
		return fail(2, "name a package")
	}
	if item == "" {
		return fail(2, "this is for unattended workers; use your package manager")
	}
	ok, err := auto.Packages(batch, item)
	if err != nil {
		return fail(1, "%v", err)
	}
	var not []string
	for _, p := range pkgs {
		if !slices.Contains(ok, p) {
			not = append(not, p)
		}
	}
	if len(not) > 0 {
		if err := auto.WantPackages(batch, item, not); err != nil {
			return fail(1, "%v", err)
		}
		list := strings.Join(not, ", ")
		return fail(3, "not in the approved plan: %s. Do without, or set your card blocked with the note: needs the package %s", list, list)
	}
	dir, err := os.Getwd()
	if err != nil {
		return fail(1, "%v", err)
	}
	m, err := find(dir, with)
	if err != nil {
		return fail(2, "%v", err)
	}
	argv := slices.Clone(m.add)
	if dev && m.dev != "" {
		argv = append(argv, m.dev)
	}
	if err := do(append(argv, pkgs...)); err != nil {
		return fail(1, "%s: %v", m.name, err)
	}
	fmt.Fprintln(out, "added with "+m.name+":", strings.Join(pkgs, ", "))
	return 0
}
