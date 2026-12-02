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
	t.Parallel()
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

func (f *fakeMCPSettings) ExternalMCPTools(context.Context, string) (api.MCPState, error) {
	return api.MCPState{AllTools: true, Tools: []api.MCPEntry{{Name: "keep", Enabled: true}, {Name: "block", Enabled: true}}}, nil
}

func TestMCPExternalToolSelectionPersistsExplicitChoices(t *testing.T) {
	t.Parallel()
	m := newChatTest(0)
	cfg := &fakeMCPSettings{}
	m.cfg = cfg
	m = cpress(typeIn(m, "/mcps add test /usr/bin/true"), ckey("enter"))
	m = cpress(m, ckey("t"))
	m = cpress(m, ckey("down"))
	m = cpress(m, ckey("enter"))
	m = cpress(m, ckey("n"))
	m = cpress(m, ckey("a"))
	if len(cfg.changes) != 4 {
		t.Fatalf("changes = %+v", cfg.changes)
	}
	if c := cfg.changes[1]; c.Action != "tools" || c.Name != "test" || !slices.Equal(c.Tools, []string{"keep"}) {
		t.Fatalf("expected one selected tool: %+v", c)
	}
	if cfg.changes[2].Tools == nil || len(cfg.changes[2].Tools) != 0 || cfg.changes[3].Tools != nil {
		t.Fatalf("none must preserve empty list and all must clear the list: %+v", cfg.changes[2:])
	}
	if !strings.Contains(screen(m), "All tools, including newly discovered tools") {
		t.Fatal(screen(m))
	}
}
