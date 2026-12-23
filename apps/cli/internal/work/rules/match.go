package rules

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// Rule is one rule of the repo's agent instructions and what smithy can do with it.
type Rule struct {
	ID          string  `json:"id"` // file:line, with .2, .3 for more rules on the same line
	File        string  `json:"file"`
	Line        int     `json:"line"`
	Text        string  `json:"text"`
	Enforceable bool    `json:"enforceable"`
	Checks      []Check `json:"checks,omitempty"`
	Reason      string  `json:"reason,omitempty"` // why it is not enforceable
}

// Check is one command that decides a rule. Its shell text reads $commits (the commits a push or
// pull request adds) and $heads (the commits they end at).
type Check struct {
	Kind    string `json:"kind"`
	Command string `json:"command"`
	NoCI    string `json:"no_ci,omitempty"` // why only the hook can run it
	Note    string `json:"note,omitempty"`

	need string
	from []string // files the check was read from: the PR's base must have them as they are here
}

func (c Check) perCommit() bool { return c.Kind == Forbidden || c.Kind == Deps || c.Kind == Signed }

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// The words a rule may use around its command, path or subject. One word outside them (after, on
// Windows, when, unless, for, …) and the rule is not enforceable: it says more than the check would.
var (
	leads    = words("please always also and then you agents must should need needs to have make sure ensure that & just")
	runs     = words("run execute rerun re-run")
	passes   = words("pass passes passing green clean succeed succeeds")
	musts    = words("must should need needs ensure sure keep")
	subjects = words("the all our your full whole entire complete unit test tests suite lint linter linters linting type types typecheck type-check typechecks type-checks typechecker typechecking check checks checker checking with using via by is are be running keep")
	moments  = words("before prior to every each any the a an your you and or commit commits committing push pushing pushes pr prs pull request requests merge merging merges open opening opens create creating submit submitting send sending finish finishing done handing off review")
	nots     = words("never not don't dont mustn't shouldn't")
	byHand   = words("hand manually directly")
	labels   = words("important note must rule rules always required testing tests linting lint commits ci")
)

// token is a word outside code, lower-cased, or a code span with its text as written.
type token struct {
	text  string // as written
	low   string
	code  bool
	comma bool // a comma or colon follows
}

var linkRe = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)

func tokens(s string) []token {
	var out []token
	s = strings.ReplaceAll(s, "’", "'")
	for i, part := range strings.Split(s, "`") {
		if i%2 == 1 {
			out = append(out, token{text: strings.TrimSpace(part), code: true})
			continue
		}
		part = strings.NewReplacer("**", "", "__", "").Replace(linkRe.ReplaceAllString(part, "$1"))
		for _, w := range strings.Fields(part) {
			t := strings.Trim(w, `,:;()"!`)
			t = strings.TrimSuffix(t, ".")
			comma := strings.HasSuffix(w, ",") || strings.HasSuffix(w, ":")
			if t == "" {
				if comma && len(out) > 0 {
					out[len(out)-1].comma = true
				}
				continue
			}
			out = append(out, token{text: t, low: strings.ToLower(t), comma: comma})
		}
	}
	if len(out) > 1 && !out[0].code && out[0].comma && labels[out[0].low] {
		out = out[1:]
	}
	return out
}

func only(ts []token, sets ...map[string]bool) bool {
	return !slices.ContainsFunc(ts, func(t token) bool {
		return !t.code && !slices.ContainsFunc(sets, func(s map[string]bool) bool { return s[t.low] })
	})
}

func count(ts []token, set map[string]bool) (n int) {
	for _, t := range ts {
		if !t.code && set[t.low] {
			n++
		}
	}
	return n
}

const (
	notPlain  = "it has a condition, an exception or words smithy doesn't read, so a check could be wrong"
	judgement = "needs judgement: not a test, lint, type check, forbidden edit, dependency list or signed commit rule"
)

// match finds the checks for a clause, or the reason there are none.
func (r *repo) match(c clause) ([]Check, string) {
	ts := tokens(c.Text)
	checks, why := r.commands(ts)
	for _, m := range []func([]token) ([]Check, string){r.forbidden, r.dependencies, r.signed} {
		if len(checks) > 0 {
			break
		}
		var w string
		if checks, w = m(ts); w != "" {
			why = w
		}
	}
	if strings.Contains(c.Text, "~~") || strings.Count(c.Text, "`")%2 == 1 {
		checks, why = nil, notPlain
	}
	if len(checks) > 0 && c.limit != "" {
		return nil, "the text around it limits it: “" + cut(text.Clean(c.limit)) + "”"
	}
	if len(checks) == 0 && why == "" {
		why = judgement
	}
	return checks, why
}

func cut(s string) string {
	if r := []rune(s); len(r) > 80 {
		return string(r[:80]) + "…"
	}
	return s
}

// commands matches "run X before pushing" and "X must pass", X being commands in code spans or the
// words tests, lint and type check.
func (r *repo) commands(ts []token) ([]Check, string) {
	head, tail := ts, []token(nil)
	if len(ts) > 0 && ts[0].low == "before" {
		if i := slices.IndexFunc(ts, func(t token) bool { return t.comma }); i > 0 {
			head, tail = ts[i+1:], ts[:i+1]
		}
	} else if i := slices.IndexFunc(ts, func(t token) bool { return t.low == "before" || t.low == "prior" || t.low == "on" }); i > 0 {
		head, tail = ts[:i], ts[i:]
		if tail[0].low == "on" {
			tail = tail[1:]
		}
	}
	var spans []string
	named := map[string]bool{}
	for i, t := range head {
		next := ""
		if i+1 < len(head) {
			next = head[i+1].low
		}
		switch {
		case t.code:
			spans = append(spans, t.text)
		case t.low == "test" || t.low == "tests":
			named[Tests] = true
		case strings.HasPrefix(t.low, "lint"):
			named[Lint] = true
		case strings.HasPrefix(t.low, "typecheck"), strings.HasPrefix(t.low, "type-check"),
			(t.low == "type" || t.low == "types") && strings.HasPrefix(next, "check"):
			named[Typecheck] = true
		}
	}
	first := slices.IndexFunc(head, func(t token) bool { return t.code || !leads[t.low] })
	run := first >= 0 && runs[head[first].low]
	must := count(head, passes) > 0 && count(head, musts) > 0
	looks := len(spans) > 0 || len(named) > 0
	if !looks || (count(head, runs) == 0 && count(head, passes) == 0) {
		return nil, ""
	}
	okTail := only(tail, moments) && !slices.ContainsFunc(tail, func(t token) bool { return t.code && t.text != "git push" && t.text != "git commit" })
	if (!run && !must) || !only(head, leads, runs, passes, subjects) || !okTail {
		return nil, notPlain
	}
	var found []command
	why := ""
	for _, s := range spans {
		var c command
		if c, why = r.parse(s); why != "" {
			return nil, why
		}
		found = append(found, c)
	}
	if len(spans) == 0 {
		for _, k := range []string{Lint, Typecheck, Tests} {
			if !named[k] {
				continue
			}
			cs, why := r.fromStack(k)
			if why != "" {
				return nil, why
			}
			found = append(found, cs...)
		}
	}
	var out []Check
	for _, c := range found {
		if len(spans) > 0 {
			delete(named, c.kind)
		}
		chk := Check{Kind: c.kind, Command: c.run, need: c.need, from: c.from}
		_, from, noCI := r.setup(c.need)
		chk.NoCI, chk.from = noCI, append(chk.from, from...)
		out = append(out, chk)
	}
	if len(spans) > 0 && len(named) > 0 {
		return nil, "it also names a check without its command"
	}
	return out, ""
}

var (
	pathRe  = regexp.MustCompile(`^[A-Za-z0-9_.@+*][A-Za-z0-9_.@+/*-]*$`)
	not     = `(?:never|(?:must |should |do )not|don't|dont|mustn't|shouldn't) (?:ever )?`
	files   = `(?:(?:any|the|all|of|file|files|anything|contents?|in|inside|under|folder|directory) )*`
	paths   = files + `§(?:(?: and| or)?(?: the)? §)*(?: files?| folders?| director(?:y|ies))?`
	verbs   = `(?:edit|modify|change|touch|alter|update|delete|make (?:any )?changes to)`
	done    = `(?:edited|modified|changed|touched|altered|updated|deleted)`
	noEdit  = regexp.MustCompile(`^(?:please |always |also |you |agents )*` + not + verbs + `(?: (?:or |and )?` + verbs + `)* ` + paths + `$`)
	noEdit2 = regexp.MustCompile(`^` + paths + ` ` + not + `be ` + done + `(?: (?:or |and )?` + done + `)*$`)
	edits   = regexp.MustCompile(` (?:edit|modify|change|touch|alter|update|make (?:any )?changes|be ` + done + `)\b`)
	lockRe  = regexp.MustCompile(`(^|/)(package-lock\.json|npm-shrinkwrap\.json|pnpm-lock\.yaml|bun\.lockb?|go\.sum|[A-Za-z]+\.lock)$`)
)

const byTool = "a tool changes these files too, and a diff doesn't show who made a change"

// forbidden matches "never edit X" and "X must not be edited": files that exist must not change or
// go; new ones may come.
func (r *repo) forbidden(ts []token) ([]Check, string) {
	if count(ts, nots) == 0 {
		return nil, ""
	}
	var names, w []string
	for _, t := range ts {
		switch {
		case t.code, strings.ContainsAny(t.text, "./") && len(t.text) > 2:
			names, w = append(names, t.text), append(w, "§")
		default:
			w = append(w, t.low)
		}
	}
	s := strings.Join(w, " ")
	switch {
	case !edits.MatchString(s):
		return nil, ""
	case count(ts, byHand) > 0:
		return nil, byTool
	case len(names) == 0:
		return nil, "it names no file or folder"
	case !noEdit.MatchString(s) && !noEdit2.MatchString(s):
		return nil, notPlain
	}
	var specs, raw []string
	for _, n := range names {
		spec, why := r.pathspec(n)
		if why != "" {
			return nil, why
		}
		if lockRe.MatchString(n) {
			return nil, byTool
		}
		specs, raw = append(specs, "'"+spec+"'"), append(raw, spec)
	}
	if ghx.GitOK(ghx.Exec{}, r.root, append([]string{"grep", "-qiE", `(code |auto(matically)?[ -]?)generated|@generated`, "--"}, raw...)...) {
		return nil, byTool
	}
	sh := `bad=$(for c in $commits; do git diff-tree --no-commit-id --name-only -r --no-renames --diff-filter=MDT "$c" -- ` +
		strings.Join(specs, " ") + ` || exit 1; done); test -z "$bad" || { echo "must not be edited: $bad" >&2; exit 1; }`
	return []Check{{Kind: Forbidden, Command: sh, Note: "changed or deleted files fail; new files pass"}}, ""
}

// pathspec is a git pathspec, safe in single quotes, for a path or glob that matches files git tracks.
func (r *repo) pathspec(p string) (string, string) {
	bad := "`" + p + "` matches no file git tracks here"
	p = strings.TrimPrefix(p, "./")
	if !pathRe.MatchString(p) || slices.Contains(strings.Split(p, "/"), "..") {
		return "", bad
	}
	spec := ":(top,literal)" + strings.TrimSuffix(p, "/")
	if strings.Contains(p, "*") {
		if !strings.Contains(p, "/") {
			p = "**/" + p
		}
		spec = ":(top,glob)" + p
	}
	if !r.tracked(spec) {
		return "", bad
	}
	return spec, ""
}

var (
	depNoun = `(?:direct |runtime |third-party |external )*(?:dependencies|packages|modules|libraries)`
	depList = `§(?:,? ?(?:and |or )?§)*`
	depsRe  = regexp.MustCompile(`^(?:use |we |you |may |only |the )*(?:only (?:use |add |import )?(?:these |the following )?` + depNoun + `|(?:allowed|approved) ` + depNoun + `(?: only)?|only depend on)(?: are)?(?: allowed| approved)? ` + depList + `(?: are)?(?: allowed| approved)?$`)
	onlyAre = regexp.MustCompile(`^only ` + depList + ` (?:is|are) allowed as ` + depNoun + `$`)
	noDeps  = regexp.MustCompile(`^(?:use |we |have |allow )*(?:no|zero) (?:runtime |third-party |external )+(?:dependencies|packages|modules|libraries)(?: allowed| are allowed)?$`)
	stdlib  = regexp.MustCompile(`^(?:use |the |please |always )*(?:only (?:use )?(?:the )?(?:go )?standard library|(?:go )?standard library only|(?:go )?stdlib only)$`)
	depName = regexp.MustCompile(`^@?[A-Za-z0-9][A-Za-z0-9_.~/@-]*$`)
	signRe  = regexp.MustCompile(`^(?:please |always |you |must |should )*(?:(?:gpg[ -]|ssh[ -])?sign (?:all |every |each |your |the |of )*commits?|(?:use |only |make )*(?:gpg[ -]|ssh[ -])?signed commits(?: only| are required| required)?|(?:all |every |each |your |the )*commits? (?:must|should|need to|needs to|have to|has to) (?:all |always )?be (?:cryptographically |gpg[ -]|ssh[ -])*signed)$`)
)

// flat is the clause as one lower-case line with § for each code span.
func flat(ts []token) (string, []string) {
	var w, spans []string
	for _, t := range ts {
		if t.code {
			w, spans = append(w, "§"), append(spans, t.text)
			continue
		}
		w = append(w, t.low)
	}
	return strings.Join(w, " "), spans
}

// dependencies matches an allowlist of direct dependencies, or "standard library only".
func (r *repo) dependencies(ts []token) ([]Check, string) {
	s, allow := flat(ts)
	std := stdlib.MatchString(s)
	if !std && !noDeps.MatchString(s) && !depsRe.MatchString(s) && !onlyAre.MatchString(s) {
		if strings.Contains(s, "standard library") || strings.Contains(s, "dependenc") {
			return nil, "it is not a plain list of the dependencies allowed"
		}
		return nil, ""
	}
	for _, a := range allow {
		if !depName.MatchString(a) {
			return nil, "`" + a + "` is not a dependency name"
		}
	}
	goMod, pkg := r.has("go.mod"), r.has("package.json")
	switch {
	case goMod != "" && pkg != "" && !std:
		return nil, "the repo has go.mod and package.json, and it doesn't say which one it is about"
	case goMod != "":
		b, err := os.ReadFile(filepath.Join(r.root, goMod))
		if err != nil {
			return nil, err.Error()
		}
		return listCheck(allow, goRequires(string(b)), goMod, goDeps(allow))
	case pkg != "" && !std:
		var have []string
		for d := range r.pkg.Deps {
			have = append(have, d)
		}
		slices.Sort(have)
		return listCheck(allow, have, pkg, npmDeps(allow))
	}
	return nil, "no go.mod or package.json at the root to check it against"
}

func listCheck(allow, have []string, file, sh string) ([]Check, string) {
	for _, h := range have {
		if !slices.Contains(allow, h) {
			return nil, fmt.Sprintf("%s already has %s, which the list does not allow, so the check would fail today", file, h)
		}
	}
	note := "direct requires of go.mod"
	if file == "package.json" {
		note = "dependencies of package.json; devDependencies are not checked"
	}
	return []Check{{Kind: Deps, Command: sh, Note: note, from: []string{file}}}, ""
}

// goRequires lists the direct requires of a go.mod, as the awk program in goDeps does.
func goRequires(mod string) (out []string) {
	block := false
	for _, l := range strings.Split(mod, "\n") {
		f := strings.Fields(l)
		switch {
		case len(f) == 0 || strings.HasPrefix(f[0], "//") || strings.Contains(l, "// indirect"):
		case len(f) > 1 && f[0] == "require" && f[1] == "(":
			block = true
		case f[0] == ")":
			block = false
		case block:
			out = append(out, f[0])
		case f[0] == "require" && len(f) > 1:
			out = append(out, f[1])
		}
	}
	return out
}

const eachHead = `for h in $heads; do `

func goDeps(allow []string) string {
	keep := " -e ''"
	for _, a := range allow {
		keep += " -e '" + a + "'"
	}
	return eachHead + `mod=$(git show "$h:go.mod") || exit 1; extra=$(printf '%s\n' "$mod" | ` +
		`awk '!NF || $1 ~ /^\/\// || /\/\/ indirect/ {next} $1=="require" && $2=="(" {b=1; next} $1==")" {b=0; next} b {print $1; next} $1=="require" {print $2}' | ` +
		`grep -vxF` + keep + ` || true); test -z "$extra" || { echo "not on the allowlist: $extra" >&2; exit 1; }; done`
}

func npmDeps(allow []string) string {
	args := ""
	for _, a := range allow {
		args += " '" + a + "'"
	}
	return eachHead + `pkg=$(git show "$h:package.json") || exit 1; printf '%s\n' "$pkg" | node -e '` +
		`let s="";process.stdin.on("data",d=>s+=d).on("end",()=>{const bad=Object.keys(JSON.parse(s).dependencies||{}).filter(d=>!process.argv.includes(d));` +
		`if(bad.length){console.error("not on the allowlist: "+bad);process.exit(1)}})' --` + args + ` || exit 1; done`
}

const signedSh = `for c in $commits; do git cat-file commit "$c" | sed '/^$/q' | grep -Eq '^gpgsig(-sha256)? ' || { echo "not signed: $c" >&2; exit 1; }; done`

// signed matches "commits must be signed". The check looks for a signature, not whose key made it:
// a CI runner has nobody's keys.
func (r *repo) signed(ts []token) ([]Check, string) {
	s, _ := flat(ts)
	if signRe.MatchString(s) {
		return []Check{{Kind: Signed, Command: signedSh, Note: "a signature must be there; whose key made it is not checked"}}, ""
	}
	if strings.Contains(s, "sign") && strings.Contains(s, "commit") {
		return nil, notPlain
	}
	return nil, ""
}

// Report is what `smithy rules` found.
type Report struct {
	Files   []string `json:"files"`
	Outside []string `json:"outside,omitempty"` // imports that leave the repo, not read
	Rules   []Rule   `json:"rules"`
	Other   int      `json:"other"` // sentences that read as descriptions, not listed
}

var isRule = regexp.MustCompile(`(?i)^\W*(run|use|never|always|do not|don['’]?t|no|avoid|keep|make sure|ensure|sign|only|prefer|follow|add|edit|write|stop|ask|commit|before|after|when|if)\b|\b(must|mustn['’]t|never|always|do not|don['’]t|should|shouldn['’]t|only|required|forbidden|not allowed)\b`)

// Scan reads the repo's agent instructions and decides every rule in them.
func Scan(root string) Report {
	files, body, outside := sources(root)
	rep := Report{Files: files, Outside: outside, Rules: []Rule{}}
	r := open(root)
	seen := map[string]int{}
	for _, f := range files {
		for _, c := range clauses(f, body[f]) {
			checks, why := r.match(c)
			if len(checks) == 0 && !isRule.MatchString(c.Text) {
				if !r.hasCommand(c.Text) {
					rep.Other++
					continue
				}
				why = "it names a check but doesn't plainly say to run it before every push or pull request"
			}
			id := fmt.Sprintf("%s:%d", c.File, c.Line)
			if seen[id]++; seen[id] > 1 {
				id = fmt.Sprintf("%s.%d", id, seen[id])
			}
			for i := range checks {
				checks[i].from = append(checks[i].from, f)
			}
			rep.Rules = append(rep.Rules, Rule{ID: id, File: c.File, Line: c.Line, Text: text.Clean(c.Text), Enforceable: len(checks) > 0, Checks: checks, Reason: why})
		}
	}
	return rep
}

// hasCommand says whether a code span of s is a check smithy knows: "`make lint` after a change".
func (r *repo) hasCommand(s string) bool {
	return slices.ContainsFunc(tokens(s), func(t token) bool {
		if !t.code {
			return false
		}
		_, why := r.parse(t.text)
		return why == ""
	})
}

// jsonText is v for --json.
func jsonText(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ") // strings and slices only: cannot fail
	return string(b)
}
