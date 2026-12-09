package tasktree

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ResultEnv names the file a child writes its standard result to.
const ResultEnv = "SMITHY_RESULT_FILE"

// MaxSummary caps the summary lines of a result.
const MaxSummary = 5

// Result is a child's standard result: plain text, one "key: value" per line, starting with done:.
type Result struct {
	Done      string
	Summary   []string
	Artifacts string
	Verdict   string
}

var keyRe = regexp.MustCompile(`^([a-z_]+):\s?(.*)$`)

// ParseResult reads a result file's text; a missing done: line first, a line without a key or
// more than MaxSummary summary lines make it malformed.
func ParseResult(s string) (Result, error) {
	var r Result
	n := 0
	for line := range strings.SplitSeq(strings.TrimSpace(s), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		m := keyRe.FindStringSubmatch(line)
		if m == nil {
			return Result{}, fmt.Errorf("line %q has no key:", line)
		}
		k, v := m[1], strings.TrimSpace(m[2])
		if n == 0 && (k != "done" || v == "") {
			return Result{}, errors.New("the first line must be done: <state>")
		}
		n++
		switch k {
		case "done":
			r.Done = v
		case "summary":
			r.Summary = append(r.Summary, v)
		case "artifacts":
			r.Artifacts = v
		case "verdict":
			r.Verdict = v
		}
	}
	if n == 0 {
		return Result{}, errors.New("empty result")
	}
	if len(r.Summary) > MaxSummary {
		return Result{}, fmt.Errorf("%d summary lines, at most %d", len(r.Summary), MaxSummary)
	}
	return r, nil
}

// String is the result in its file format.
func (r Result) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "done: %s\n", r.Done)
	for _, s := range r.Summary {
		fmt.Fprintf(&b, "summary: %s\n", s)
	}
	if r.Artifacts != "" {
		fmt.Fprintf(&b, "artifacts: %s\n", r.Artifacts)
	}
	if r.Verdict != "" {
		fmt.Fprintf(&b, "verdict: %s\n", r.Verdict)
	}
	return b.String()
}

// BuildResult is the result the wrapper writes when the child left none (or a malformed one):
// from its exit code, the files git shows changed and its last message. No retry.
func BuildResult(exit int, changed []string, last string) Result {
	r := Result{Done: "completed", Verdict: "no result file: built by smithy from the exit code, git state and last message"}
	if exit != 0 {
		r.Done = "failed"
		r.Summary = append(r.Summary, fmt.Sprintf("exit code %d", exit))
	}
	var lines []string
	for l := range strings.SplitSeq(strings.TrimSpace(last), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			if len(l) > 300 {
				l = l[:300]
			}
			lines = append(lines, l)
		}
	}
	if room := MaxSummary - len(r.Summary); len(lines) > room {
		lines = lines[len(lines)-room:]
	}
	r.Summary = append(r.Summary, lines...)
	r.Artifacts = strings.Join(changed, ", ")
	return r
}

// Brief is prompt with the request for the standard result appended.
func Brief(prompt, file string) string {
	return strings.TrimRight(prompt, "\n") + `

## When you finish
Write your result to the file in $` + ResultEnv + ` (` + file + `): plain text, one "key: value" per line, first line done:.
    done: completed | failed | blocked
    summary: <what you did, one line; at most ` + fmt.Sprint(MaxSummary) + ` summary lines>
    artifacts: <files, branches or PRs you produced, comma-separated>
    verdict: <your verdict, when asked for one>
You cannot ask the user. If you are stuck on a decision, ask your parent with the ask_parent tool (or smithy ask-parent "<question>").
`
}
