package main

import (
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/work/tasktree"
)

// Only a conversation with a person gets the tools that change how smithy builds.
func TestAWorkerIsUnattended(t *testing.T) {
	marks := []string{"SMITHY_MCP_CARD", agents.WorkerEnv, "SMITHY_MCP_WORKER", tasktree.TaskEnv}
	for _, k := range marks {
		t.Setenv(k, "")
	}
	if unattended() {
		t.Error("a chat session counts as a worker")
	}
	for _, k := range marks {
		t.Run(k, func(t *testing.T) {
			t.Setenv(k, "x")
			if !unattended() {
				t.Error("it counts as a conversation")
			}
			if who := asker("/work"); who == "an agent in /work" && k != "SMITHY_MCP_WORKER" {
				t.Errorf("a secret call would not say who asks: %s", who)
			}
		})
	}
}

func TestAskDaemonSaysThatNoneRuns(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	if a, err := askDaemon(); err == nil || a != nil {
		t.Errorf("got %v, %v", a, err)
	}
}
