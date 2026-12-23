package rules

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The files smithy rules writes. It creates them and never edits one that is there.
const (
	WorkflowPath = ".github/workflows/smithy-rules.yml"
	HookDir      = ".githooks"
	HookPath     = HookDir + "/pre-push"
	hookOn       = "git config core.hooksPath " + HookDir
)

// job is one command to run and the rules it stands for.
type job struct {
	Check
	title string
}

var notName = regexp.MustCompile(`[^A-Za-z0-9._/:-]+`)

// jobs lists the checks of rules once each, the quick ones about commits first. A title holds the
// kind and the rules' file and line, with every character that could mean something to YAML or a
// shell replaced; the rule's own text never gets into a file.
func jobs(rs []Rule) []job {
	var out []job
	where := map[string][]string{}
	for _, r := range rs {
		id := notName.ReplaceAllString(r.ID, "_")
		for _, c := range r.Checks {
			if where[c.Command] == nil {
				out = append(out, job{Check: c})
			}
			if !slices.Contains(where[c.Command], id) {
				where[c.Command] = append(where[c.Command], id)
			}
		}
	}
	for i := range out {
		out[i].title = out[i].Kind + " (" + strings.Join(where[out[i].Command], ", ") + ")"
	}
	slices.SortStableFunc(out, func(a, b job) int {
		switch {
		case a.perCommit() == b.perCommit():
			return 0
		case a.perCommit():
			return -1
		}
		return 1
	})
	return out
}

func (s step) yaml() string {
	if s.uses == "" {
		return "      - run: " + s.run + "\n"
	}
	out := "      - uses: " + s.uses + "\n"
	for i, kv := range s.with {
		if i == 0 {
			out += "        with:\n"
		}
		out += "          " + kv[0] + ": " + kv[1] + "\n"
	}
	return out
}

// workflow is the CI workflow that runs js on pull requests: read-only token, no secrets, and the
// pull request's own code only ever checked out without credentials.
func (r *repo) workflow(js []job) string {
	var b strings.Builder
	b.WriteString(`# Written by smithy rules from the rules this repo gives its agents. Yours to edit.
name: smithy-rules
on:
  pull_request:
permissions:
  contents: read
jobs:
  rules:
    runs-on: ubuntu-latest
    timeout-minutes: 30
    env:
      BASE_SHA: ${{ github.event.pull_request.base.sha }}
    steps:
      - uses: actions/checkout@v7
        with:
          ref: ${{ github.event.pull_request.head.sha }}
          fetch-depth: 0
          persist-credentials: false
`)
	done := map[string]bool{}
	for _, j := range js {
		steps, _, _ := r.setup(j.need)
		for _, s := range steps {
			if y := s.yaml(); !done[y] {
				done[y] = true
				b.WriteString(y)
			}
		}
		fmt.Fprintf(&b, "      - name: '%s'\n        run: |\n", j.title)
		if j.perCommit() {
			b.WriteString("          heads=HEAD\n          commits=$(git rev-list \"$BASE_SHA..HEAD\")\n")
		}
		b.WriteString("          " + j.Command + "\n")
	}
	return b.String()
}

// hook is the pre-push hook that runs js on the commits a push sends.
func hook(js []job) string {
	var b strings.Builder
	b.WriteString(`#!/bin/sh
# Written by smithy rules from the rules this repo gives its agents. Yours to edit.
# Checks the commits a push sends. Each clone turns it on: ` + hookOn + `
set -eu
heads= commits=
while read -r _ head _ _; do
  case $head in *[!0]*) ;; *) continue ;; esac # a deleted branch
  heads="$heads $head"
  commits="$commits $(git rev-list "$head" --not --remotes)"
done
set -- $commits
[ $# -gt 0 ] || exit 0 # nothing the remote doesn't have
unset $(git rev-parse --local-env-vars) # or a test that uses git would work on this repo
exec </dev/null
`)
	for _, j := range js {
		fmt.Fprintf(&b, "\necho 'smithy rules: %s' >&2\n%s\n", j.title, j.Command)
	}
	return b.String()
}
