package auto

import (
	"errors"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// noAgent makes the machine have no agent CLI: an empty PATH and no AGENT_CMD.
func noAgent(t *testing.T) {
	t.Helper()
	t.Setenv("PATH", t.TempDir())
	t.Setenv("AGENT_CMD", "")
}

// The daemon must start without an agent CLI: the loop waits for one instead of stopping the
// whole daemon (chat, the API and the app do not need it).
func TestServeWithoutAnAgentStartsAndWaits(t *testing.T) {
	home(t)
	noAgent(t)
	if err := config.Set(config.UserFile(), "auto.enabled", "true"); err != nil {
		t.Fatal(err)
	}
	var logs []string
	sv, err := NewServer(ServeOptions{}, func(l string) { logs = append(logs, l) })
	if err != nil {
		t.Fatalf("NewServer without an agent: %v", err)
	}
	if d := sv.Cycle(); d <= 0 {
		t.Fatalf("Cycle returned %v, want a wait", d)
	}
	if st := sv.Heartbeat().State; st != "no agent" {
		t.Fatalf("state %q, want no agent", st)
	}
	if sv.Heartbeat().Agent != "" {
		t.Fatalf("agent %q found on a machine with none", sv.Heartbeat().Agent)
	}
	_ = sv.Cycle()
	n := 0
	for _, l := range logs {
		if strings.Contains(l, "no agent CLI found") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("the no-agent line was logged %d times, want once: %q", n, logs)
	}
}

// An agent installed while the loop waits is picked up on the next cycle, without a restart.
func TestServeTakesAnAgentInstalledLater(t *testing.T) {
	home(t)
	noAgent(t)
	if err := config.Set(config.UserFile(), "auto.enabled", "true"); err != nil {
		t.Fatal(err)
	}
	sv, err := NewServer(ServeOptions{}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	_ = sv.Cycle()
	t.Setenv("AGENT_CLI", "claude")
	_ = sv.Cycle()
	if got := sv.Heartbeat().Agent; got != "claude" {
		t.Fatalf("agent %q after one was installed, want claude", got)
	}
}

// A one-off run has no loop to wait in, so no agent is still an error.
func TestServeOnceWithoutAnAgentFails(t *testing.T) {
	home(t)
	noAgent(t)
	_, err := NewServer(ServeOptions{Once: true}, nil)
	if !errors.Is(err, agents.ErrNoCLI) {
		t.Fatalf("err %v, want ErrNoCLI", err)
	}
}
