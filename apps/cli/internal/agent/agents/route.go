package agents

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/roles"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/roster"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
)

const routeUsage = `Model router: picks the cheapest model tier that can do a task well, from the task itself.
  smithy route [--role <role>] [--file <task.md>] [--text "<task words>"] [--board <owner/repo#n>] [--batch] [--kind ship|scout|review|fix|tend|test]
               [--agent <agent file or name>] [--speed fast|normal|full] [--domain "<nouns>"] [--json]
--board reads the issue's title and body with gh, so its own words (money, auth) count (without gh:
a warning, then --text/--file only); --batch
is the warden's batch check: never below mid.
--domain is a comma list of the product's own nouns (secret for a secret scanner) that never
count as risk; config key route.domain (smithy config set --repo route.domain "...") is the default.
--agent picks the kind from a smelt agent (adversary and security run on at least mid): reviewer, security and builder are review;
adversary, regression, property, mutation, e2e and hostile are test; implementer is ship (give
the task with --file or --text); tend and scout (or their SKILL.md) are their own kind.
Without --agent it routes the task given by --file, --text or --board (kind ship unless --kind).
--role is the roster role the work needs (default from the kind: ship and fix build, scout explore,
review review, tend watch, test test).
Prints ` + "`<tier> <model>  # role <role>, min tier <tier>; reasons`" + `, or JSON with --json. The tier is the
minimum; <model> is the roster's first model with the role at that tier or above, cheapest tier
first, then roster order (smithy roster). Without a roster it is the tier's model in this harness
(smithy config model <tier>). ` + "`-`" + ` when none: ask the user once and add it (smithy roster model add),
or with nobody to ask use the session model and log it. The caller may move one tier up or down with a stated reason;
a user's explicit model always wins.
Tiers: cheap (mechanical, read-only, small), mid (most feature work), strong (risky, ambiguous,
cross-cutting, or the last fix round), top (only the decide role: it resolves at top, else strong).`

var (
	risky   = []string{"auth", "login", "password", "secret", "access token", "auth token", "api token", "api key", "permission", "security", "payment", "billing", "money", "invoice", "migration", "schema", "database", "concurren", "race condition", "lock contention", "deadlock", "mutex", "crypto", "encrypt", "data loss", "delete user", "production", "public api", "sql injection", "command injection", "prompt injection", "formula injection", "untrusted", "personal data", "pii", "input parsing", "file access", "file upload", "path traversal", "shell access", "shell command", "backfill", "stored data", "stored records", "in place", "in-place"}
	hard    = []string{"architecture", "redesign", "refactor", "performance", "investigate", "root cause", "why does", "ambiguous", "trade-off", "cross-cutting", "rewrite", "remake", "protocol", "parser", "compiler", "algorithm"}
	prose   = []string{"doc", "docs", "documentation", "readme", "contributing", "changelog", "guide", "adr", "wording"}
	trivial = []string{"typo", "copy change", "wording", "rename", "bump", "version", "color", "colour", "style tweak", "readme", "comment", "lint", "format"}

	criteriaRe  = regexp.MustCompile(`(?m)^\s*- \[[ x]\]`)
	filesRe     = regexp.MustCompile(`## Files((?s:.*?))(\n## |$)`)
	interfaceRe = regexp.MustCompile(`## Interfaces((?s:.*?))(\n## |$)`)
	pathRe      = regexp.MustCompile(`[\w./-]+\.\w+`)
	bulletRe    = regexp.MustCompile(`(?m)^\s*- `)
)

// Tiers are the model tiers, cheapest first.
var Tiers = []string{"cheap", "mid", "strong"}

// whole are risky words that must not match longer words (auth, not author).
var whole = map[string]string{"auth": `(?:n|z|entication|enticate|orization|orize)?\b`, "pii": `\b`, "in place": `\b`, "in-place": `\b`}

func suffix(w string) string {
	if t, ok := whole[w]; ok {
		return t
	}
	for _, p := range prose {
		if p == w {
			return `s?\b`
		}
	}
	return ""
}

var negated = regexp.MustCompile(`(?i)\b(no|without|never|zero)\s+(\w+\s+){0,1}$`)

// matches returns the words of the list found in low as they appear there, skipping any that a
// "no", "without", "never" or "zero" just before negates ("no secrets needed").
func matches(low string, words []string) []string {
	var out []string
	for _, w := range words {
		tail := `\w*`
		if _, ok := whole[w]; ok {
			tail = ""
		}
		re := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(w) + suffix(w) + tail)
		for _, loc := range re.FindAllStringIndex(low, -1) {
			if negated.MatchString(low[:loc[0]]) {
				continue
			}
			out = append(out, low[loc[0]:loc[1]])
			break
		}
	}
	return out
}

func section(re *regexp.Regexp, text string, count *regexp.Regexp) int {
	m := re.FindStringSubmatch(text)
	if m == nil {
		return 0
	}
	return len(count.FindAllString(m[1], -1))
}

func first(s []string, n int) []string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// Risky says the text names a risky word (smelt's Risky list), minus the domain's nouns.
func Risky(text, domain string) bool {
	return len(matches(strings.ToLower(text), riskyWithout(domain))) > 0
}

// Route picks the tier for a task text, kind (ship, scout, review, fix, tend) and speed (fast,
// normal, full), with the reasons.
func Route(text, kind, speed string) (string, []string) {
	return RouteDomain(text, kind, speed, "")
}

// riskyWithout is the risky list minus the words a domain noun names as a whole word (secret or secrets).
func riskyWithout(domain string) []string {
	var nouns []string
	for _, d := range strings.Split(strings.ToLower(domain), ",") {
		if d = strings.TrimSpace(d); d != "" {
			nouns = append(nouns, d)
		}
	}
	var out []string
	for _, w := range risky {
		keep := true
		for _, d := range nouns {
			if d == w || d == w+"s" || d+"s" == w {
				keep = false
			}
		}
		if keep {
			out = append(out, w)
		}
	}
	return out
}

// RouteDomain is Route where the comma list domain names the product's nouns, which never count as risk.
func RouteDomain(text, kind, speed, domain string) (string, []string) {
	risky := riskyWithout(domain)
	low := strings.ToLower(text)
	criteria := len(criteriaRe.FindAllString(text, -1))
	files := section(filesRe, text, pathRe)
	interfaces := section(interfaceRe, text, bulletRe)
	score, reasons := 1, []string{}
	title := strings.ToLower(strings.SplitN(strings.TrimSpace(text), "\n", 2)[0])
	risk, hrd, triv := matches(low, risky), matches(low, hard), matches(title, trivial)
	if len(matches(title, prose)) > 0 && len(matches(title, risky)) == 0 {
		return Tiers[0], []string{"prose only: " + strings.Join(first(matches(title, prose), 2), ", ")}
	}
	if kind == "scout" || kind == "review" || kind == "tend" {
		score = 0
		reasons = append(reasons, kind+" work")
	}
	if len(risk) > 0 {
		score = 2
		reasons = append(reasons, "risky: "+strings.Join(first(risk, 3), ", "))
	}
	if len(hrd) > 0 && score < 2 {
		score++
		reasons = append(reasons, "hard: "+strings.Join(first(hrd, 3), ", "))
	}
	if criteria > 6 || files > 8 || interfaces > 4 {
		score++
		reasons = append(reasons, fmt.Sprintf("large: %d criteria, %d files, %d interfaces", criteria, files, interfaces))
	}
	if len(risk) == 0 && len(hrd) == 0 && len(triv) > 0 && criteria <= 2 && files <= 2 {
		score--
		reasons = append(reasons, "small: "+strings.Join(first(triv, 2), ", "))
	}
	if speed == "full" {
		score = max(score, 2)
		reasons = append(reasons, "speed full")
	}
	if speed == "fast" && len(risk) == 0 {
		score = min(score, 1)
		reasons = append(reasons, "speed fast")
	}
	if kind == "test" {
		reasons = append(reasons, "test agent")
	}
	if kind == "fix" {
		score = max(score, 1)
		reasons = append(reasons, "code fix")
	}
	score = max(0, min(2, score))
	if len(reasons) == 0 {
		reasons = append(reasons, "ordinary feature work")
	}
	return Tiers[score], reasons
}

// AgentKind maps a smelt agent file or name to its routing kind.
func AgentKind(agent string) (string, bool) {
	name := strings.TrimSuffix(agent[strings.LastIndex(agent, "/")+1:], ".md")
	if name == "SKILL" {
		dir := strings.TrimSuffix(agent, "/SKILL.md")
		name = dir[strings.LastIndex(dir, "/")+1:]
	}
	switch name {
	case "reviewer", "spec-check", "standards", "security", "builder":
		return "review", true
	case "adversary", "regression", "property", "mutation", "e2e", "hostile":
		return "test", true
	case "implementer":
		return "ship", true
	case "tend", "scout":
		return name, true
	}
	return "", false
}

// AgentFloor is the lowest tier an agent may run on: a cheap adversary missed a planted bug,
// and security review is risky by nature, so both run on at least mid.
func AgentFloor(agent string) string {
	name := strings.TrimSuffix(agent[strings.LastIndex(agent, "/")+1:], ".md")
	if name == "adversary" || name == "security" {
		return "mid"
	}
	return ""
}

// issueText reads a GitHub issue's title and body; a var so tests can stub gh.
var issueText = func(repo, n string) (string, error) {
	return ghx.Run("gh", "issue", "view", n, "-R", repo, "--json", "title,body", "-q", `.title + "\n" + .body`)
}

var boardRe = regexp.MustCompile(`^([\w.-]+/[\w.-]+)#(\d+)$`)

func tierIndex(t string) int {
	for i, x := range Tiers {
		if x == t {
			return i
		}
	}
	return 0
}

func oneOf(s string, opts ...string) bool {
	for _, o := range opts {
		if s == o {
			return true
		}
	}
	return false
}

// RouteMain runs `smithy route` and returns the exit code.
func RouteMain(args []string) int {
	opt := func(k string) (string, bool) {
		for i, a := range args {
			if a == k {
				if i+1 < len(args) {
					return args[i+1], true
				}
				return "", false
			}
		}
		return "", false
	}
	has := func(k string) bool {
		for _, a := range args {
			if a == k {
				return true
			}
		}
		return false
	}
	if has("-h") || has("--help") {
		fmt.Fprintln(os.Stderr, routeUsage)
		return 2
	}
	for i, a := range args {
		switch a {
		case "--file", "--text", "--kind", "--role", "--agent", "--speed", "--domain", "--board":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				fmt.Fprintf(os.Stderr, "smithy route: %s needs a value\n", a)
				return 2
			}
		}
	}
	if k, ok := opt("--kind"); ok && !oneOf(k, "ship", "scout", "review", "fix", "tend", "test") {
		fmt.Fprintf(os.Stderr, "smithy route: unknown --kind %q (ship, scout, review, fix, tend, test)\n", k)
		return 2
	}
	if s, ok := opt("--speed"); ok && !oneOf(s, "fast", "normal", "full") {
		fmt.Fprintf(os.Stderr, "smithy route: unknown --speed %q (fast, normal, full)\n", s)
		return 2
	}
	text, _ := opt("--text")
	if f, ok := opt("--file"); ok {
		b, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintln(os.Stderr, "smithy route:", err)
			return 1
		}
		text += "\n" + string(b)
	}
	if b, ok := opt("--board"); ok {
		m := boardRe.FindStringSubmatch(b)
		if m == nil {
			fmt.Fprintf(os.Stderr, "smithy route: --board %q is not owner/repo#n\n", b)
			return 2
		}
		if body, err := issueText(m[1], m[2]); err != nil {
			fmt.Fprintln(os.Stderr, "smithy route: warning: cannot read", b, "(gh missing or signed out?); routing on --text/--file only")
		} else {
			text += "\n" + body
		}
	}
	kind, _ := opt("--kind")
	floor := ""
	if has("--batch") {
		floor = "mid"
	}
	if a, ok := opt("--agent"); ok {
		k, known := AgentKind(a)
		if !known {
			fmt.Fprintf(os.Stderr, "smithy route: unknown agent %q\n", a)
			return 2
		}
		kind = k
		if f := AgentFloor(a); f != "" {
			floor = f
		}
	}
	if kind == "" {
		kind = "ship"
	}
	speed, _ := opt("--speed")
	if speed == "" {
		speed = "normal"
	}
	if _, isAgent := opt("--agent"); strings.TrimSpace(text) == "" && !isAgent && !has("--board") {
		fmt.Fprintln(os.Stderr, routeUsage)
		return 2
	}
	domain, ok := opt("--domain")
	if !ok {
		domain = config.Get("route.domain", "")
	}
	tier, reasons := RouteDomain(text, kind, speed, domain)
	if floor != "" && tierIndex(tier) < tierIndex(floor) {
		tier = floor
		reasons = append(reasons, "needs at least "+floor+" (agent or batch check)")
	}
	role, ok := opt("--role")
	if !ok {
		role = KindRole(kind)
	}
	if role == roster.Decide {
		tier = string(roster.Top)
		reasons = append(reasons, "the decide role resolves at top")
	}
	model, more, err := RouteModel(role, tier)
	if err != nil {
		fmt.Fprintln(os.Stderr, "smithy route:", err)
		return 2
	}
	reasons = append([]string{"role " + role + ", min tier " + tier}, append(reasons, more...)...)
	if has("--json") {
		var m *string
		if model != "" {
			m = &model
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(struct {
			Tier    string   `json:"tier"`
			Role    string   `json:"role"`
			MinTier string   `json:"min_tier"`
			Model   *string  `json:"model"`
			Reasons []string `json:"reasons"`
		}{tier, role, tier, m, reasons})
		return 0
	}
	if model == "" {
		model = "-"
	}
	fmt.Printf("%s %s  # %s\n", tier, model, strings.Join(reasons, "; "))
	return 0
}

// KindRole is the roster role a routing kind's work needs.
func KindRole(kind string) string {
	switch kind {
	case "scout":
		return roster.Explore
	case "review":
		return roster.Review
	case "tend":
		return roster.Watch
	case "test":
		return roster.Test
	}
	return roster.Build
}

// harnessInstalled reports whether a harness's CLI is on PATH; a var so tests can stub it.
// A custom provider counts as installed when the CLI it runs through is.
var harnessInstalled = func(h string) bool {
	if p, ok := roles.LookupProvider(h, configSource); ok {
		h = p.Harness
	}
	return installed(Bin(h))
}

// RouteModel is the model for role at tier min or above: the roster's pick when a roster exists,
// else the tier's model in this harness; "" when none, with the reasons. An unknown role is an error.
func RouteModel(role, min string) (string, []string, error) {
	r, notes, err := roster.Current()
	if err != nil {
		return "", nil, err
	}
	for _, n := range notes {
		fmt.Fprintln(os.Stderr, "smithy:", n)
	}
	if _, ok := r.Roles[role]; !ok {
		return "", nil, fmt.Errorf("unknown role %q (%s)", role, strings.Join(r.RoleNames(), ", "))
	}
	if !r.Present {
		if min == string(roster.Top) {
			min = string(roster.Strong)
		}
		m, _ := config.Model(min)
		return m, nil, nil
	}
	e, why, err := roster.Resolve(r, role, roster.Tier(min), harnessInstalled)
	if err != nil {
		return "", append(why, "ask the user once (smithy roster model add), else use the session model and log it"), nil
	}
	return e.ID, why[1:], nil
}
