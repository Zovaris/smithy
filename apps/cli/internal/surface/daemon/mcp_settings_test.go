package daemon

import (
	"context"
	"slices"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func TestMCPSettingsManageToolsAndServers(t *testing.T) {
	_, c := settingsClient(t)
	ctx := context.Background()
	change := func(update api.MCPChange) api.MCPState {
		t.Helper()
		state, err := c.ChangeMCP(ctx, update)
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	st := change(api.MCPChange{Kind: "tool", Name: "search", Action: "enable"})
	if !slices.Contains(st.Tools, api.MCPEntry{Name: "search", Enabled: false}) || config.MCPToolAllowed("search") {
		t.Fatalf("search still enabled: %+v", st.Tools)
	}
	for _, server := range []api.MCPChange{
		{Kind: "server", Name: "stdio", Action: "add", Argv: []string{"node", "/tmp/server.js"}},
		{Kind: "server", Name: "remote", Action: "add", URL: "https://example.com/mcp"},
	} {
		st = change(server)
		if i := slices.IndexFunc(st.Servers, func(row api.MCPEntry) bool { return row.Name == server.Name }); i < 0 || st.Servers[i].Enabled {
			t.Fatalf("new server should be disabled: %+v", st.Servers)
		}
	}
	st = change(api.MCPChange{Kind: "server", Name: "remote", Action: "enable", Enabled: true})
	if !slices.Contains(st.Servers, api.MCPEntry{Name: "remote", Transport: "https", Enabled: true}) {
		t.Fatalf("server not enabled: %+v", st.Servers)
	}
	if _, err := c.ChangeMCP(ctx, api.MCPChange{Kind: "server", Name: "unsafe", Action: "add", URL: "http://example.com/mcp"}); err == nil {
		t.Fatal("insecure URL accepted")
	}
	st = change(api.MCPChange{Kind: "server", Name: "remote", Action: "remove"})
	if len(st.Servers) != 1 || st.Servers[0].Name != "stdio" {
		t.Fatalf("remove: %+v", st.Servers)
	}
}
