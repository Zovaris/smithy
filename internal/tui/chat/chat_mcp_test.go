//go:build harness

package chat

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/internal/api"
)

type fakeMCPSettings struct {
	fakeSettings
	changes []api.MCPChange
}

func (f *fakeMCPSettings) MCPSettings(context.Context) (api.MCPState, error) {
	return api.MCPState{Tools: []api.MCPEntry{{Name: "search", Enabled: true}}}, nil
}

func (f *fakeMCPSettings) ChangeMCP(_ context.Context, req api.MCPChange) (api.MCPState, error) {
	f.changes = append(f.changes, req)
	return api.MCPState{Tools: []api.MCPEntry{{Name: "search"}}, Servers: []api.MCPEntry{{Name: "test", Transport: "stdio"}}}, nil
}

func TestMCPPanelsManageToolsAndServers(t *testing.T) {
	m := newChatTest(0)
	cfg := &fakeMCPSettings{}
	m.cfg = cfg
	m = cpress(typeIn(m, "/tools"), ckey("enter"))
	if !strings.Contains(screen(m), "search") {
		t.Fatal(screen(m))
	}
	m = cpress(m, ckey("enter"))
	m = cpress(m, ckey("esc"))
	m = cpress(typeIn(m, "/mcps"), ckey("enter"))
	m = cpress(m, ckey("a"))
	if m.input.Value() != "/mcps add " {
		t.Fatal(m.input.Value())
	}
	m = cpress(typeIn(m, `test node "/tmp/my server.js"`), ckey("enter"))
	if len(cfg.changes) != 2 || cfg.changes[0].Kind != "tool" || cfg.changes[0].Enabled ||
		cfg.changes[1].Kind != "server" || !slices.Equal(cfg.changes[1].Argv, []string{"node", "/tmp/my server.js"}) ||
		!strings.Contains(screen(m), "stdio") {
		t.Fatalf("changes: %+v\n%s", cfg.changes, screen(m))
	}
}
