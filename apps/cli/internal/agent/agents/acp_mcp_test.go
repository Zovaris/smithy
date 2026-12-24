package agents

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

func TestACPMCPServersUseSmithyProxyForConfiguredServers(t *testing.T) {
	old := KitMCP
	t.Cleanup(func() { KitMCP = old })
	KitMCP = []string{"/bin/smithy", "mcp"}
	home := t.TempDir()
	cfg := filepath.Join(home, "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	t.Setenv("HOME", home)
	if err := config.Set(cfg, "kit.mcp", "true"); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		name   string
		server config.MCPServer
		enable bool
	}{
		{name: "filtered-url", server: config.MCPServer{URL: "https://example.test/mcp", Tools: []string{"selected"}}, enable: true},
		{name: "open-url", server: config.MCPServer{URL: "https://open.test/mcp"}, enable: true},
		{name: "stdio", server: config.MCPServer{Argv: []string{"node", "server.js"}}, enable: true},
		{name: "empty-filter", server: config.MCPServer{URL: "https://empty.test/mcp", Tools: []string{}}, enable: true},
		{name: "disabled", server: config.MCPServer{URL: "https://disabled.test/mcp"}, enable: false},
	} {
		if err := config.ChangeMCPServer(item.name, "add", item.server); err != nil {
			t.Fatal(err)
		}
		if err := config.ChangeMCPServer(item.name, "enable", config.MCPServer{Enabled: item.enable}); err != nil {
			t.Fatal(err)
		}
	}
	servers, err := ACPMCPServers(Options{Cwd: home}, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]struct {
		command string
		args    []string
		env     map[string]string
		url     string
	}{}
	for _, s := range servers {
		byName[s.Name] = struct {
			command string
			args    []string
			env     map[string]string
			url     string
		}{s.Command, s.Args, s.Env, s.URL}
	}
	if _, ok := byName["empty-filter"]; ok {
		t.Fatal("empty tool selection must disable the server")
	}
	if _, ok := byName["disabled"]; ok {
		t.Fatal("disabled server was included")
	}
	if got := byName["filtered-url"]; got.command != "/bin/smithy" || got.url != "" || !reflect.DeepEqual(got.args, []string{"mcp", "--external", "filtered-url"}) {
		t.Fatalf("filtered URL was not proxied: %+v", got)
	}
	if got := byName["open-url"]; got.url != "https://open.test/mcp" || got.command != "" {
		t.Fatalf("unfiltered URL should wait for ACP HTTP capability negotiation: %+v", got)
	}
	if got := byName["stdio"]; got.command != "/bin/smithy" || !reflect.DeepEqual(got.args, []string{"mcp", "--external", "stdio"}) {
		t.Fatalf("stdio server was not routed through the Smithy proxy: %+v", got)
	}
	if smithy, ok := byName["smithy"]; !ok || smithy.command != "/bin/smithy" || !reflect.DeepEqual(smithy.args, []string{"mcp"}) {
		t.Fatalf("Smithy MCP missing: %+v", smithy)
	}
}

func TestACPMCPServersReadOnlyOmitsExternalServers(t *testing.T) {
	old := KitMCP
	t.Cleanup(func() { KitMCP = old })
	KitMCP = []string{"/bin/smithy", "mcp"}
	home := t.TempDir()
	cfg := filepath.Join(home, "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	t.Setenv("HOME", home)
	if err := config.Set(cfg, "kit.mcp", "true"); err != nil {
		t.Fatal(err)
	}
	if err := config.ChangeMCPServer("remote", "add", config.MCPServer{URL: "https://example.test/mcp"}); err != nil {
		t.Fatal(err)
	}
	if err := config.ChangeMCPServer("remote", "enable", config.MCPServer{Enabled: true}); err != nil {
		t.Fatal(err)
	}
	servers, err := ACPMCPServers(Options{ReadOnly: true}, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 1 || servers[0].Name != "smithy" || !reflect.DeepEqual(servers[0].Args, []string{"mcp", "--readonly"}) {
		t.Fatalf("readonly ACP MCP servers = %+v", servers)
	}
}

func TestACPMCPServersHaveTheAppsOfTheSession(t *testing.T) {
	old := KitMCP
	t.Cleanup(func() { KitMCP = old })
	KitMCP = []string{"/bin/smithy", "mcp"}
	t.Setenv("SMITHY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	for _, on := range []string{"", "1"} {
		env := map[string]string{"SMITHY_SESSION_KEY": "k", AppsEnv: on}
		l, err := ACPMCPServers(Options{}, func(k string) string { return env[k] })
		if err != nil {
			t.Fatal(err)
		}
		has := false
		for _, s := range l {
			has = has || s.Name == AppsServer
		}
		if has != (on == "1") {
			t.Errorf("%q: %+v", on, l)
		}
	}
}
