package gitx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
)

var (
	failRe    = regexp.MustCompile(`(?i)FAIL|ERROR|CANCEL|TIMED_OUT|ACTION_REQUIRED|STARTUP_FAILURE`)
	pendingRe = regexp.MustCompile(`(?i)PENDING|QUEUED|IN_PROGRESS|EXPECTED|WAITING|REQUESTED`)
	passRe    = regexp.MustCompile(`(?i)^(SUCCESS|SKIPPED|NEUTRAL)$`)
)

// Grace is how long after a push smithy keeps a PR pending even when every check it sees
// passed: GitHub registers check suites a few seconds after the push, so a green read inside this
// window may be the checks that registered first, or none of them yet.
var Grace = 90 * time.Second

// Rollup is one entry of a PR's statusCheckRollup: a check run (name, status, conclusion) or a
// commit status (context, state).
type Rollup struct {
	Name       string `json:"name"`
	Context    string `json:"context"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	State      string `json:"state"`
}

func (r Rollup) outcome() string {
	switch {
	case r.Conclusion != "":
		return r.Conclusion
	case r.Status != "" && !strings.EqualFold(r.Status, "COMPLETED"):
		return r.Status
	case r.State != "":
		return r.State
	}
	return "PENDING"
}

func (r Rollup) label() string {
	if r.Name != "" {
		return r.Name
	}
	return r.Context
}

// CI is the sum of a PR's checks: State is green, red, pending or none (no checks, or only
// skipped or neutral ones), Why says why it is not green, Failed names the red checks and Unseen what
// the GitHub token could not read, "" when it read everything.
type CI struct {
	State, Why string
	Failed     []string
	Unseen     string
}

// WithUnseen is c with what could not be read of the checks (checksUnseen of ghx.PRView).
func (c CI) WithUnseen(s string) CI {
	switch c.Unseen = s; {
	case s == "":
	case c.State == "none":
		c.Why = s
	case c.State == "pending":
		c.Why += "; " + s
	}
	return c
}

// Green reports a CI state that proves the change: never true for none.
func (c CI) Green() bool { return c.State == "green" }

// Evaluate sums a statusCheckRollup. Empty is never green: no checks reads none ("no checks
// yet"), and so do only skipped or neutral checks unless the branch's required checks (required,
// from branch protection or rulesets) are all present and passing. A required check that has not
// registered keeps the PR pending.
func Evaluate(rollup []Rollup, required []string) CI {
	if len(rollup) == 0 {
		return CI{State: "none", Why: "no checks yet"}
	}
	var failed []string
	pending := false
	success := false
	for _, r := range rollup {
		o := r.outcome()
		switch {
		case failRe.MatchString(o):
			n := r.label()
			if n == "" {
				n = "?"
			}
			failed = append(failed, strings.Join(strings.Fields(n), "-"))
		case pendingRe.MatchString(o):
			pending = true
		case strings.EqualFold(o, "SUCCESS"):
			success = true
		case !passRe.MatchString(o): // a word smithy does not know is no pass
			pending = true
		}
	}
	switch {
	case len(failed) > 0:
		return CI{State: "red", Why: "checks failed", Failed: failed}
	case pending:
		return CI{State: "pending", Why: "checks running"}
	}
	if miss := missingRequired(rollup, required); len(miss) > 0 {
		return CI{State: "pending", Why: "required checks not reported yet: " + strings.Join(miss, ",")}
	}
	if !success && len(required) == 0 {
		return CI{State: "none", Why: "only skipped checks"}
	}
	return CI{State: "green"}
}

// missingRequired names the required checks with no passing entry in rollup.
func missingRequired(rollup []Rollup, required []string) []string {
	var miss []string
	for _, req := range required {
		found := false
		for _, r := range rollup {
			if r.label() == req && passRe.MatchString(r.outcome()) {
				found = true
				break
			}
		}
		if !found {
			miss = append(miss, req)
		}
	}
	return miss
}

// Checks sums a statusCheckRollup into green, red, pending or none, without required checks.
func Checks(rollup []Rollup) string { return Evaluate(rollup, nil).State }

// InGrace keeps a green CI pending while the push is younger than Grace.
func InGrace(c CI, pushed, now time.Time) CI {
	if c.State == "green" && !pushed.IsZero() && now.Sub(pushed) < Grace {
		return CI{State: "pending", Why: "pushed " + strconv.Itoa(int(now.Sub(pushed).Seconds())) + "s ago, checks may still register"}
	}
	return c
}

// Reason is the verdict with why it is not green, as smithy prints it: "pending: no checks yet".
func Reason(verdict string, c CI) string {
	if verdict == "pending" && c.Why != "" && c.State != "green" {
		return verdict + ": " + c.Why
	}
	return verdict
}

// PushedAt is the newest of the head commit's committer date and the time this checkout's
// origin/<branch> last moved to head (its reflog: a push or a fetch), or zero when neither is
// known (a fork, another checkout).
func PushedAt(dir, branch, head string) time.Time {
	var t time.Time
	at := func(s string) {
		if n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil {
			if u := time.Unix(n, 0); u.After(t) {
				t = u
			}
		}
	}
	if head == "" {
		return t
	}
	if s, err := ghx.Run("git", "-C", dir, "log", "-1", "--format=%ct", head, "--"); err == nil {
		at(s)
	}
	if branch != "" {
		ref := "refs/remotes/origin/" + branch
		if s, err := ghx.Run("git", "-C", dir, "rev-parse", "--verify", "-q", ref); err == nil && strings.TrimSpace(s) == head {
			if s, err := ghx.Run("git", "-C", dir, "reflog", "show", "-1", "--format=%gd", "--date=unix", ref, "--"); err == nil {
				if _, n, ok := strings.Cut(strings.TrimSpace(s), "@{"); ok {
					at(strings.TrimSuffix(n, "}"))
				}
			}
		}
	}
	return t
}

// NoCI reports the repo's ci.none opt-in: no CI, so a local test receipt stands in for checks.
func NoCI() bool { return config.Get("ci.none", "false") == "true" }

// WithNoCI is ci unchanged unless ci.none is on; then PR checks are ignored and the green signal
// is a fresh passing receipt for head in the checkout at dir (smithy receipt run: exit 0, clean
// tree, tests ran). No such receipt is pending.
func WithNoCI(ci CI, dir, head string) CI {
	if !NoCI() {
		return ci
	}
	if ReceiptPasses(dir, head) {
		return CI{State: "green", Why: "ci.none: passing receipt for head"}
	}
	return CI{State: "pending", Why: "ci.none: no passing test receipt for head " + shortSHA(head)}
}

// ReceiptPasses reports a receipt in <repo>/.smelt/receipts.jsonl taken on head with exit 0, a
// clean tree and tests that ran.
func ReceiptPasses(dir, head string) bool {
	if head == "" {
		return false
	}
	root := ghx.RepoRoot(dir)
	if root == "" {
		return false
	}
	b, err := os.ReadFile(filepath.Join(root, ".smelt", "receipts.jsonl"))
	if err != nil {
		return false
	}
	for _, l := range strings.Split(string(b), "\n") {
		var r struct {
			Commit  string `json:"commit"`
			Exit    int    `json:"exit"`
			Dirty   bool   `json:"dirty"`
			NoTests bool   `json:"no_tests"`
		}
		if json.Unmarshal([]byte(l), &r) == nil && r.Commit == head && r.Exit == 0 && !r.Dirty && !r.NoTests {
			return true
		}
	}
	return false
}

// Required is the base branch's required check names (branch protection and rulesets); nil when
// none are set or GitHub won't say.
func Required(repo, base string) []string {
	if repo == "" || base == "" {
		return nil
	}
	req, err := ghx.RequiredChecks(repo, base)
	if err != nil {
		return nil
	}
	return req
}
