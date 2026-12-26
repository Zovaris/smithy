package rules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/work/plan"
)

// The kinds of rule smithy can check.
const (
	Tests     = "tests"
	Lint      = "lint"
	Typecheck = "typecheck"
	Forbidden = "forbidden-edit"
	Deps      = "dependencies"
	Signed    = "signed-commits"
)

// repo is what the matchers may read: the files at the root of the checkout.
type repo struct {
	root  string
	pkg   pkgJSON
	stack map[string]string // smithy stack's test, lint and typecheck
}

type pkgJSON struct {
	Scripts        map[string]string `json:"scripts"`
	Deps           map[string]string `json:"dependencies"`
	Dev            map[string]string `json:"devDependencies"`
	PackageManager string            `json:"packageManager"`
	Engines        map[string]string `json:"engines"`
}

func open(root string) *repo {
	r := &repo{root: root, stack: map[string]string{}}
	if b, err := os.ReadFile(filepath.Join(root, "package.json")); err == nil {
		_ = json.Unmarshal(b, &r.pkg) // a broken package.json names no scripts, so nothing matches
	}
	for _, l := range plan.Stack(root) {
		r.stack[l.Key] = l.Value
	}
	return r
}

func (r *repo) has(names ...string) string {
	for _, n := range names {
		if fi, err := os.Stat(filepath.Join(r.root, n)); err == nil && fi.Mode().IsRegular() {
			return n
		}
	}
	return ""
}

func (r *repo) tracked(spec string) bool {
	out, err := ghx.Git(ghx.Exec{}, r.root, "ls-files", "--", spec)
	return err == nil && out != ""
}

// command is one command smithy recognises: what runs, what it proves and what it needs installed.
type command struct {
	kind, run string
	need      string   // go, node, python, rust, any (a script or make target: everything the repo has) or local
	from      []string // the files that say the command exists
}

// A word of a command: no quoting, expansion, redirect, separator or `${{` can be written with these.
var wordRe = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

var (
	nameTypes = regexp.MustCompile(`(?i)(^|[/._:-])(type-?checks?|types|tsc|mypy|pyright)([/._:-]|$)`)
	nameLint  = regexp.MustCompile(`(?i)(^|[/._:-])(lint(er|ing)?|(fmt|format)[:-]check|check[:-](fmt|format))([/._:-]|$)`)
	nameTest  = regexp.MustCompile(`(?i)(^|[/._:-])(tests?|unit|spec)([/._:-]|$)`)
	changes   = regexp.MustCompile(`(?i)(^|[\s/._:-])(-w|-i|-u|fix|write|watch|watchAll|update|updateSnapshot|update-snapshots?)([\s=/._:-]|$)`)

	goFlag  = regexp.MustCompile(`^-(race|short|v|cover|failfast|(count|timeout|p|tags|shuffle|parallel)=[A-Za-z0-9_,.]+)$`)
	pkgPath = regexp.MustCompile(`^\.(/[A-Za-z0-9_.-]+)*$`)
	plain   = regexp.MustCompile(`^[A-Za-z0-9_./][A-Za-z0-9_./-]*$`)
	pmPin   = regexp.MustCompile(`^(npm|pnpm|yarn|bun)@(\d+\.\d+\.\d+)(\+[A-Za-z0-9.]+)?$`)
)

// kindOf reads what a script, make target or file checks from its name: "" when it doesn't say.
func kindOf(name string) string {
	switch {
	case nameTypes.MatchString(name):
		return Typecheck
	case nameLint.MatchString(name):
		return Lint
	case nameTest.MatchString(name):
		return Tests
	}
	return ""
}

// tools are linters, type checkers and test runners with the arguments smithy accepts; pkg is the
// npm package that must be in package.json for npx to run the repo's own copy.
var tools = []struct {
	argv string
	kind string
	need string
	pkg  string
	args *regexp.Regexp // every argument after argv
}{
	{"tsc --noEmit", Typecheck, "node", "typescript", nil},
	{"eslint", Lint, "node", "eslint", plain},
	{"oxlint", Lint, "node", "oxlint", plain},
	{"prettier --check", Lint, "node", "prettier", plain},
	{"biome ci", Lint, "node", "@biomejs/biome", plain},
	{"biome check", Lint, "node", "@biomejs/biome", plain},
	{"biome lint", Lint, "node", "@biomejs/biome", plain},
	{"vitest run", Tests, "node", "vitest", plain},
	{"jest", Tests, "node", "jest", plain},
	{"pytest", Tests, "python", "", regexp.MustCompile(`^(-q|-x|-v|[A-Za-z0-9_./][A-Za-z0-9_./-]*)$`)},
	{"ruff check", Lint, "python", "", plain},
	{"ruff format --check", Lint, "python", "", plain},
	{"black --check", Lint, "python", "", plain},
	{"flake8", Lint, "python", "", plain},
	{"mypy", Typecheck, "python", "", regexp.MustCompile(`^(--strict|[A-Za-z0-9_./][A-Za-z0-9_./-]*)$`)},
	{"pyright", Typecheck, "python", "", plain},
	{"golangci-lint run", Lint, "local", "", plain},
}

var cargoArg = regexp.MustCompile(`^(--(all|workspace|all-targets|all-features|locked|release|check|)|-D|warnings)$`)

// parse recognises one command, or says why not. What it returns is rebuilt from checked words, so
// nothing else of the rule's text reaches a shell.
func (r *repo) parse(s string) (command, string) {
	w := strings.Fields(s)
	if len(w) == 0 {
		return command{}, "empty command"
	}
	for _, t := range w {
		if !wordRe.MatchString(t) {
			return command{}, "`" + s + "` is not one plain command"
		}
		if strings.HasPrefix(t, "/") || strings.Contains(t, "://") || slices.Contains(strings.Split(t, "/"), "..") {
			return command{}, "`" + s + "` reaches outside the repo"
		}
	}
	run := strings.Join(w, " ")
	unknown := "`" + s + "` is not a test, lint or type check command smithy knows"
	if changes.MatchString(run) {
		return command{}, "`" + s + "` can change files or keep running"
	}
	ok := func(kind, need string, from ...string) (command, string) {
		return command{kind, run, need, from}, ""
	}
	all := func(re *regexp.Regexp, args []string) bool {
		return !slices.ContainsFunc(args, func(a string) bool { return re == nil || !re.MatchString(a) })
	}
	switch p := w[0]; p {
	case "go", "gofmt":
		if r.has("go.mod") == "" {
			return command{}, "`" + s + "` needs a go.mod at the root"
		}
		switch {
		case p == "gofmt" && len(w) > 1 && w[1] == "-l":
			// gofmt -l exits 0 whatever it finds
			if len(w) == 2 {
				run += " ."
			} else if !all(plain, w[2:]) {
				return command{}, unknown
			}
			run = `test -z "$(` + run + `)"`
			return ok(Lint, "go", "go.mod")
		case p == "go" && len(w) > 1 && (w[1] == "test" || w[1] == "vet"):
			for _, a := range w[2:] {
				if !pkgPath.MatchString(a) && (w[1] != "test" || !goFlag.MatchString(a)) {
					return command{}, unknown
				}
			}
			return ok(map[string]string{"test": Tests, "vet": Typecheck}[w[1]], "go", "go.mod")
		}
	case "cargo":
		if r.has("Cargo.toml") == "" {
			return command{}, "`" + s + "` needs a Cargo.toml at the root"
		}
		if len(w) > 1 && all(cargoArg, w[2:]) {
			switch {
			case w[1] == "test":
				return ok(Tests, "rust", "Cargo.toml")
			case w[1] == "check":
				return ok(Typecheck, "rust", "Cargo.toml")
			case w[1] == "clippy", w[1] == "fmt" && slices.Contains(w, "--check"):
				return ok(Lint, "rust", "Cargo.toml")
			}
		}
	case "npm", "pnpm", "yarn", "bun":
		name := ""
		switch {
		case len(w) == 2 && (w[1] == "test" || (p != "npm" && w[1] != "run")):
			name = w[1]
		case len(w) == 3 && w[1] == "run":
			name = w[2]
		}
		if name == "" {
			return command{}, unknown
		}
		body, found := r.pkg.Scripts[name]
		switch kind := kindOf(name); {
		case !found || strings.Contains(body, "no test specified"):
			return command{}, "package.json has no `" + name + "` script"
		case changes.MatchString(body):
			return command{}, "the `" + name + "` script can change files or keep running"
		case kind != "":
			return ok(kind, p, "package.json")
		}
	case "make":
		file := r.has("GNUmakefile", "makefile", "Makefile")
		b, _ := os.ReadFile(filepath.Join(r.root, file))
		if len(w) == 2 && plain.MatchString(w[1]) && kindOf(w[1]) != "" {
			if file == "" || !regexp.MustCompile(`(?m)^`+regexp.QuoteMeta(w[1])+`\s*:([^=]|$)`).Match(b) {
				return command{}, "no Makefile target `" + w[1] + "`"
			}
			return ok(kindOf(w[1]), "any", file)
		}
	}
	// a script of the repo: bash tests/run.sh, ./scripts/lint.sh
	script, args := "", []string(nil)
	if (w[0] == "bash" || w[0] == "sh") && len(w) > 1 {
		script, args = w[1], w[2:]
	} else if strings.HasPrefix(w[0], "./") {
		script, args = w[0], w[1:]
	}
	if script != "" {
		f := filepath.ToSlash(filepath.Clean(script))
		if strings.HasPrefix(script, "-") || r.has(f) == "" || !r.tracked(":(top,literal)"+f) {
			return command{}, "`" + script + "` is not a file in this repo"
		}
		if fi, err := os.Stat(filepath.Join(r.root, f)); err == nil && w[0] == script && fi.Mode()&0o111 == 0 {
			return command{}, "`" + script + "` is not executable"
		}
		if kind := kindOf(f); kind != "" && all(wordRe, args) {
			return ok(kind, "any", f)
		}
		return command{}, unknown
	}
	return r.tool(w, run, unknown)
}

// tool matches the tools table, behind npx, uv run, poetry run or python -m.
func (r *repo) tool(w []string, run, unknown string) (command, string) {
	via, rest, from := "", w, []string(nil)
	switch {
	case w[0] == "npx":
		via, rest = "npx", w[1:]
	case len(w) > 1 && (w[0] == "uv" || w[0] == "poetry") && w[1] == "run":
		via, rest = w[0], w[2:]
		if from = []string{via + ".lock"}; r.has(from[0]) == "" {
			return command{}, "`" + run + "` needs a " + from[0]
		}
	}
	if len(rest) > 1 && (rest[0] == "python" || rest[0] == "python3") && rest[1] == "-m" {
		rest = rest[2:]
	}
	for _, t := range tools {
		argv := strings.Fields(t.argv)
		if len(rest) < len(argv) || !slices.Equal(rest[:len(argv)], argv) {
			continue
		}
		if slices.ContainsFunc(rest[len(argv):], func(a string) bool { return t.args == nil || !t.args.MatchString(a) }) {
			return command{}, unknown
		}
		need := t.need
		switch {
		case need == "node" && via != "npx", need != "node" && via == "npx":
			return command{}, unknown // a bare eslint is not on anyone's PATH
		case need == "node":
			if r.pkg.Deps[t.pkg] == "" && r.pkg.Dev[t.pkg] == "" {
				return command{}, "package.json does not list " + t.pkg
			}
			from = []string{"package.json"}
		case need == "python" && via != "":
			need = via
		}
		return command{t.kind, run, need, from}, ""
	}
	return command{}, unknown
}

// fromStack is the command smithy stack found for a kind the rule names without a command.
func (r *repo) fromStack(kind string) ([]command, string) {
	v := r.stack[map[string]string{Tests: "test", Lint: "lint", Typecheck: "typecheck"}[kind]]
	if kind == Lint && r.has("go.mod") != "" && strings.Contains(v, "gofmt") {
		v = "" // formatting is not the linter the rule means
		if r.has(".golangci.yml", ".golangci.yaml", ".golangci.toml", ".golangci.json") != "" {
			v = "golangci-lint run"
		}
	}
	if v == "" {
		return nil, "no " + kind + " command in this repo's manifests"
	}
	var out []command
	for _, s := range strings.Split(v, "; ") {
		c, why := r.parse(s)
		if why != "" {
			return nil, why
		}
		out = append(out, c)
	}
	return out, ""
}

// step is one workflow step: an action with its inputs, or a fixed command.
type step struct {
	uses string
	with [][2]string
	run  string
}

const noSetup = "in CI you would have to install it yourself: "

// setup is the workflow steps that install what need names, or why smithy can't write them.
func (r *repo) setup(need string) (steps []step, from []string, why string) {
	switch need {
	case "", "rust": // GitHub's Linux runners have cargo, clippy and rustfmt
	case "go":
		return []step{{uses: "actions/setup-go@v7", with: [][2]string{{"go-version-file", "go.mod"}}}}, []string{"go.mod"}, ""
	case "local":
		return nil, nil, noSetup + "GitHub's runners don't have this tool"
	case "python":
		return nil, nil, noSetup + "smithy sets up Python for uv or poetry projects only"
	case "uv":
		return []step{{run: "pipx install uv"}}, []string{"uv.lock"}, ""
	case "poetry":
		return []step{{run: "pipx install poetry"}, {run: "poetry install"}}, []string{"poetry.lock"}, ""
	case "any":
		if r.has("go.mod") != "" {
			steps, from, _ = r.setup("go")
		}
		for _, n := range []struct{ manifest, need string }{{"package.json", "node"}, {"pyproject.toml", "python"}, {"setup.py", "python"}, {"requirements.txt", "python"}} {
			if r.has(n.manifest) == "" {
				continue
			}
			if n.need == "python" && r.has("uv.lock") != "" {
				n.need = "uv"
			} else if n.need == "python" && r.has("poetry.lock") != "" {
				n.need = "poetry"
			}
			s, f, why := r.setup(n.need)
			if why != "" {
				return nil, nil, why
			}
			steps, from = append(steps, s...), append(from, f...)
			if n.need != "node" {
				break
			}
		}
	default: // node, or the package manager the command names
		return r.node(need)
	}
	return steps, from, ""
}

func (r *repo) node(pm string) ([]step, []string, string) {
	locks := map[string][]string{"npm": {"package-lock.json", "npm-shrinkwrap.json"}, "pnpm": {"pnpm-lock.yaml"},
		"yarn": {"yarn.lock"}, "bun": {"bun.lock", "bun.lockb"}}
	if pm == "node" {
		for _, p := range []string{"npm", "pnpm", "yarn", "bun"} {
			if r.has(locks[p]...) != "" {
				pm = p
				break
			}
		}
	}
	lock := r.has(locks[pm]...)
	if lock == "" {
		return nil, nil, noSetup + "no lockfile to install the packages from"
	}
	from := []string{"package.json", lock}
	version := [2]string{"node-version", "lts/*"}
	if f := r.has(".nvmrc", ".node-version"); f != "" {
		version, from = [2]string{"node-version-file", f}, append(from, f)
	} else if r.pkg.Engines["node"] != "" {
		version = [2]string{"node-version-file", "package.json"}
	}
	steps := []step{{uses: "actions/setup-node@v7", with: [][2]string{version}}}
	if pm == "npm" {
		return append(steps, step{run: "npm ci"}), from, ""
	}
	m := pmPin.FindStringSubmatch(r.pkg.PackageManager)
	if m == nil || m[1] != pm {
		return nil, nil, noSetup + "package.json has no packageManager version for " + pm
	}
	pkg, install := pm, pm+" install --frozen-lockfile"
	if pm == "yarn" && !strings.HasPrefix(m[2], "1.") {
		pkg, install = "@yarnpkg/cli-dist", "yarn install --immutable"
	}
	return append(steps, step{run: "npm install --global " + pkg + "@" + m[2]}, step{run: install}), from, ""
}
