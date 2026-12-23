package config

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestMCPServerIsAddedOffAndChangedByName(t *testing.T) {
	setup(t)
	change := func(name, action string, in MCPServer) {
		t.Helper()
		if err := ChangeMCPServer(name, action, in); err != nil {
			t.Fatalf("%s %s: %v", action, name, err)
		}
	}
	get := func() map[string]MCPServer {
		t.Helper()
		m, err := MCPServers()
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	change("docs", "add", MCPServer{URL: "https://mcp.example.com/v1", Enabled: true})
	change("local", "add", MCPServer{Argv: []string{"my-mcp", "--stdio"}})
	if s := get()["docs"]; s.Enabled || s.Tools != nil {
		t.Fatalf("a new server must wait for the user to turn it on: %+v", s)
	}
	change("docs", "enable", MCPServer{Enabled: true})
	change("docs", "tools", MCPServer{Tools: []string{"b", "a", "b"}})
	if s := get()["docs"]; !s.Enabled || !slices.Equal(s.Tools, []string{"a", "b"}) || s.URL == "" {
		t.Fatalf("%+v", s)
	}
	change("local", "remove", MCPServer{})
	if m := get(); len(m) != 1 {
		t.Fatalf("%+v", m)
	}
}

func TestMCPServerRefusals(t *testing.T) {
	setup(t)
	ok := MCPServer{Argv: []string{"my-mcp"}}
	if err := ChangeMCPServer("docs", "add", ok); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(UserFile())
	many := make([]string, 501)
	for i := range many {
		many[i] = "t"
	}
	for _, c := range []struct {
		why, name, action string
		in                MCPServer
	}{
		{"smithy's own name", "Smithy", "add", ok},
		{"a dotted name would be another key", "a.b", "add", ok},
		{"added twice", "docs", "add", ok},
		{"unknown action", "docs", "rename", ok},
		{"enable of none", "none", "enable", ok},
		{"tools of none", "none", "tools", ok},
		{"remove of none", "none", "remove", ok},
		{"plain http", "x", "add", MCPServer{URL: "http://mcp.example.com"}},
		{"a password in the URL", "x", "add", MCPServer{URL: "https://u:p@mcp.example.com"}},
		{"a token in the query", "x", "add", MCPServer{URL: "https://mcp.example.com?token=1"}},
		{"a URL and a command", "x", "add", MCPServer{URL: "https://mcp.example.com", Argv: []string{"sh"}}},
		{"nothing to run", "x", "add", MCPServer{}},
		{"a flag as the command", "x", "add", MCPServer{Argv: []string{"-c"}}},
		{"a path relative to whatever folder", "x", "add", MCPServer{Argv: []string{"./mcp"}}},
		{"a second line in an argument", "x", "add", MCPServer{Argv: []string{"mcp", "a\nb"}}},
		{"an empty tool", "docs", "tools", MCPServer{Tools: []string{""}}},
		{"too many tools", "docs", "tools", MCPServer{Tools: many}},
	} {
		if err := ChangeMCPServer(c.name, c.action, c.in); err == nil {
			t.Errorf("%s was accepted", c.why)
		}
	}
	if after, _ := os.ReadFile(UserFile()); string(after) != string(before) {
		t.Fatalf("a refused change was written:\n%s", after)
	}
}

func TestMCPServersEditedByHandAreChecked(t *testing.T) {
	setup(t)
	for _, v := range []string{`[]`, `{"x":{"url":"http://a.example"}}`, `{"smithy":{"argv":["sh"]}}`} {
		write(t, UserFile(), `{"mcp":{"servers":`+v+`}}`)
		if m, err := MCPServers(); err == nil {
			t.Errorf("%s gives %+v", v, m)
		}
	}
}

func TestMCPToolIsAllowedUnlessTheUserTurnedItOff(t *testing.T) {
	setup(t)
	if !MCPToolAllowed("search") {
		t.Fatal("a tool is on by default")
	}
	if err := Set(UserFile(), "mcp.tools.search", "false"); err != nil {
		t.Fatal(err)
	}
	if MCPToolAllowed("search") || !MCPToolAllowed("ask") {
		t.Fatal("only the tool turned off is off")
	}
	write(t, UserFile(), `{broken`)
	if MCPToolAllowed("ask") {
		t.Fatal("settings that can't be read must not allow a tool")
	}
}

func TestCompactPercent(t *testing.T) {
	setup(t)
	set := func(k, v string) {
		t.Helper()
		if err := Set(UserFile(), k, v); err != nil {
			t.Fatal(err)
		}
	}
	set("session.auto_compact", "false")
	set("session.auto_compact_percent", "60")
	if n := CompactPercent(); n != SafetyCompactPercent {
		t.Fatalf("off: %d, want the safety limit", n)
	}
	set("session.auto_compact", "true")
	if n := CompactPercent(); n != 60 {
		t.Fatalf("on: %d", n)
	}
	set("session.auto_compact_percent", "7")
	if n := CompactPercent(); n != 90 {
		t.Fatalf("a value that is no choice: %d", n)
	}
}

func TestOwnerOnlyErrorNamesTheKey(t *testing.T) {
	t.Parallel()
	if err := OwnerOnlyError("daemon.allow"); !strings.HasPrefix(err.Error(), "daemon.allow ") {
		t.Fatal(err)
	}
}
