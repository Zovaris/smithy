package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/work/tasktree"
)

func startedCount(t *testing.T) int {
	t.Helper()
	st, err := store.Open(store.DefaultPath())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	evs, err := st.Since(0)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range evs {
		if e.Kind == "session_started" {
			n++
		}
	}
	return n
}

func announceEnvFor(t *testing.T, events, session, announceID, task, worker string) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	t.Setenv("SMITHY_EVENTS", events)
	t.Setenv("SMITHY_SESSION", session)
	t.Setenv(announceEnv, announceID)
	t.Setenv(tasktree.TaskEnv, task)
	t.Setenv(agents.WorkerEnv, worker)
}

func TestAnnounceSkipsDaemonChatTurn(t *testing.T) {
	announceEnvFor(t, "off", "chat-1", "", "", "")
	announce(agents.Options{PromptFile: "/s/turn-3.prompt.md"}, "claude")(0)
	if n := startedCount(t); n != 0 {
		t.Fatalf("a daemon chat turn announced %d sessions, want 0", n)
	}
}

func TestAnnounceKeepsRealChildren(t *testing.T) {
	cases := map[string][5]string{
		"headless run":  {"", "", "", "", ""},
		"tasktree task": {"off", "chat-1", "t-1", "", ""},
		"task env":      {"off", "chat-1", "", "t-2", ""},
		"warden worker": {"off", "", "", "", "w-1"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			announceEnvFor(t, c[0], c[1], c[2], c[3], c[4])
			announce(agents.Options{PromptFile: "/s/task.prompt.md"}, "claude")(0)
			if n := startedCount(t); n != 1 {
				t.Fatalf("announced %d sessions, want 1", n)
			}
		})
	}
}

func TestPromptTitleIsTheFirstLineThatSaysSomething(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"# Fix the login\n\nIt fails.":     "Fix the login",
		"\n---\n\nReview pull request 9\n": "Review pull request 9",
		"\n\n":                             "",
		strings.Repeat("word ", 40):        strings.TrimSpace(strings.Repeat("word ", 16)) + "…",
	} {
		f := filepath.Join(t.TempDir(), "p.md")
		if err := os.WriteFile(f, []byte(in), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := promptTitle(f); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if got := promptTitle("/no/such/file"); got != "" {
		t.Errorf("missing file: %q", got)
	}
}
