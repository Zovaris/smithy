package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	"github.com/Zovaris/smithy/apps/cli/internal/vcs/ghx"
	"github.com/Zovaris/smithy/apps/cli/internal/work/linear"
)

// DemoReady is the demo's agent list: CLIs on its PATH only, so the host's own agents in
// ~/.local/bin, /opt/homebrew/bin or /usr/local/bin never show.
func DemoReady() []agents.Ready {
	d := agents.DefaultReadyDeps()
	d.PathOnly = true
	return agents.DetectReady(d)
}

// DemoRunner is the scripted agent of `smithy daemon --demo`: every turn reads a file, runs the
// tests, asks one decision and answers, with no CLI, key or network. The recorded demo uses it.
func DemoRunner(agent, model, dir, sessionDir string) (Runner, error) {
	return demoRunner{dir: dir}, nil
}

type demoRunner struct{ dir string }

func (demoRunner) Close() {}

// Side gives /btw a canned answer, so the demo shows side questions with no CLI.
func (demoRunner) Side(ctx context.Context, _ string, _ Emit) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(400 * time.Millisecond):
	}
	return "It is adding a health check: " + demoFile + " answers the load balancer's probe with 200 ok, then the tests run. Nothing else in the repo changes.", nil
}

// demoFile is what the scripted Write fills in, so the session's Changes show a real diff: it is
// created, or replaced only while it holds just demoStub (tools/demo/run.sh commits that stub so git
// diff HEAD shows the change). Any other content is left alone.
const demoFile, demoStub = "health.go", "package main\n"

const demoHealth = `package main

import "net/http"

// health answers the load balancer's probe.
func health(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("ok"))
}
`

// demoRefined is what the refine skill ends with, so the harness's copy and new-session buttons show.
const demoRefined = "You want dark mode that follows the system setting.\n\n```refined\n# Goal\nAdd a dark theme that follows the OS setting.\n\n# Context\nThemes live in apps/web/src/theme.\n\n# Constraints\nNo new dependencies.\n\n# Acceptance criteria\n- prefers-color-scheme: dark switches the theme\n\n# Output format\nA PR with screenshots.\n```\n\nCopy it, or start a new chat with it."

func (r demoRunner) Turn(ctx context.Context, msg string, _ []Exchange, e Emit) (string, error) {
	pause := func() error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(400 * time.Millisecond):
			return nil
		}
	}
	if strings.Contains(strings.ToLower(msg), "refine") {
		return demoRefined, pause()
	}
	args := func(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
	e.Text("Looking at the server first.")
	read := ToolEvent{ID: "t1", Name: "Read", Args: args(map[string]string{"path": "main.go"}), Output: "1 line", Took: "0.1s"}
	toolStart(e, read)
	if err := pause(); err != nil {
		return "", err
	}
	e.Tool(read)
	edit := ToolEvent{ID: "t2", Name: "Write", Args: args(map[string]string{"path": demoFile}), Output: "+8", Took: "0.2s"}
	toolStart(e, edit)
	if err := pause(); err != nil {
		return "", err
	}
	path := filepath.Join(r.dir, demoFile)
	if b, err := os.ReadFile(path); err == nil && string(b) != demoStub {
		edit.Output = demoFile + " exists, left as is"
	} else if err := os.WriteFile(path, []byte(demoHealth), 0o644); err != nil {
		edit.Output, edit.IsError = err.Error(), true
	}
	e.Tool(edit)
	test := ToolEvent{ID: "t3", Name: "Bash", Args: args(map[string]string{"command": "go test ./..."}), Output: "ok  ./cmd/server  0.4s", Took: "1.2s"}
	toolStart(e, test)
	if err := pause(); err != nil {
		return "", err
	}
	e.Tool(test)
	e.Usage(usage.Usage{Input: 1800, Output: 240})
	a, err := e.Ask(ctx, "Tests pass. Commit the change?", []string{"commit", "not yet"})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Done: %q is handled, tests pass, you answered %q.", msg, a), nil
}

// DemoLinker links every demo session to one PR, one Linear issue and one GitHub issue, with
// the PR's checks going green a minute after the daemon starts: live links with no network.
func DemoLinker() *Linker {
	start := time.Now()
	const pr = "https://github.com/acme/app/pull/42"
	return &Linker{
		Repo:   func(string) string { return "acme/app" },
		Branch: func(string) string { return "feat/tk-112-health" },
		BranchPR: func(string, string) (string, error) {
			return pr, nil
		},
		PR: func(string) (ghx.PRLink, error) {
			checks := "pending"
			if time.Since(start) > time.Minute {
				checks = "green"
			}
			return ghx.PRLink{URL: pr, Number: 42, Title: "Add a health check endpoint", Body: "Closes #12", State: "OPEN",
				Mergeable: "MERGEABLE", Review: "REVIEW_REQUIRED", Checks: checks, Additions: 48, Deletions: 3, Head: "feat/tk-112-health"}, nil
		},
		Linear: func(id string) (linear.Issue, error) {
			if id != "TK-112" {
				return linear.Issue{}, linear.ErrNotFound
			}
			return linear.Issue{ID: id, Title: "Health check for the load balancer", URL: "https://linear.app/acme/issue/TK-112",
				Status: "In Progress", StateType: "started", Assignee: "Ana", Milestone: "v0.26"}, nil
		},
		GHIssue: func(_ string, n int) (ghx.IssueLink, error) {
			if n != 12 {
				return ghx.IssueLink{}, ghx.ErrNotFound
			}
			return ghx.IssueLink{Number: 12, Title: "Load balancer marks the app down", URL: "https://github.com/acme/app/issues/12", State: "OPEN", Assignee: "ana"}, nil
		},
		Base: 20 * time.Second,
		Max:  time.Minute,
	}
}
