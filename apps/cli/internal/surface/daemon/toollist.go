package daemon

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop/tools"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/mcp"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// codeModeTool is the API agents' tool that runs a small program over the others (agent.code_mode).
const codeModeTool = "run_code"

// listTools is GET /v1/tools: every tool smithy gives its agents, the MCP servers it passes on and the
// ones agents bring themselves, with how often each was called.
func (sv *Server) listTools(w http.ResponseWriter, r *http.Request) {
	if !configGuard(w, r) {
		return
	}
	external, err := config.MCPServers()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	writeJSON(w, 200, sv.toolList(external))
}

func (sv *Server) toolList(external map[string]config.MCPServer) api.ToolList {
	loop := loopTools()
	bare := map[string]string{}
	for _, t := range loop {
		bare[t.Name] = "api"
	}
	for _, n := range mcp.BuiltinNames() {
		bare[n] = "smithy"
	}
	apps := mcp.AppsTools(nil)
	for _, t := range apps {
		bare[t.Name] = agents.AppsServer
	}
	names := slices.Sorted(maps.Keys(external))
	used := sv.uses.byServer(append([]string{"smithy", agents.AppsServer}, names...), bare)

	kit, _ := agents.KitChoice()
	own := api.ToolServer{Name: "smithy", Kind: "smithy", Enabled: kit, Switch: true, Agents: []string{"claude", "codex", "opencode", "acp", "api"}}
	for _, t := range mcp.Catalog() {
		own.Tools = append(own.Tools, api.ToolInfo{Name: t.Name, About: t.Description, Group: t.Group, Who: t.Who, Enabled: config.MCPToolAllowed(t.Name), Switch: true})
	}
	out := api.ToolList{Silent: silentAgents, Servers: []api.ToolServer{own, {Name: "api", Kind: "api", Enabled: true, Agents: []string{"api"}, Tools: loop}}}
	if hasAppsKey() {
		s := api.ToolServer{Name: agents.AppsServer, Kind: "apps", Transport: "stdio", Enabled: readApps().any(), Agents: []string{"claude", "codex", "opencode", "acp", "api"}}
		for _, t := range apps {
			s.Tools = append(s.Tools, api.ToolInfo{Name: t.Name, About: t.Description, Enabled: s.Enabled})
		}
		out.Servers = append(out.Servers, s)
	}
	for _, name := range names {
		x := external[name]
		s := api.ToolServer{Name: name, Kind: "external", Transport: "stdio", Enabled: x.Enabled, Switch: true, Agents: []string{"claude", "codex", "acp"}, Tools: []api.ToolInfo{}}
		if x.URL != "" {
			s.Transport = "https"
			if u, err := url.Parse(x.URL); err == nil {
				s.At = u.Host
			}
		} else if len(x.Argv) > 0 {
			s.At = filepath.Base(x.Argv[0])
		}
		out.Servers = append(out.Servers, s)
	}
	for i := range out.Servers {
		s := &out.Servers[i]
		for tool, u := range used[s.Name] {
			j := slices.IndexFunc(s.Tools, func(t api.ToolInfo) bool { return t.Name == tool })
			if j < 0 && s.Kind != "external" {
				continue // a tool of an older smithy
			}
			if j < 0 {
				x := external[s.Name]
				s.Tools = append(s.Tools, api.ToolInfo{Name: text.Clean(tool), Enabled: x.Tools == nil || slices.Contains(x.Tools, tool)})
				j = len(s.Tools) - 1
			}
			s.Tools[j].Use = u
			join(&s.Use, u)
		}
		delete(used, s.Name)
		if s.Kind == "external" {
			slices.SortFunc(s.Tools, func(a, b api.ToolInfo) int { return strings.Compare(a.Name, b.Name) })
		}
	}
	for _, name := range slices.Sorted(maps.Keys(used)) {
		s := api.ToolServer{Name: text.Clean(name), Kind: "own", Enabled: true, Agents: []string{}}
		for _, tool := range slices.Sorted(maps.Keys(used[name])) {
			s.Tools = append(s.Tools, api.ToolInfo{Name: text.Clean(tool), Enabled: true, Use: used[name][tool]})
			join(&s.Use, used[name][tool])
		}
		out.Servers = append(out.Servers, s)
	}
	return out
}

// loopTools are the tools of the agents smithy runs by itself (api:<provider>).
func loopTools() []api.ToolInfo {
	var out []api.ToolInfo
	for _, t := range (&tools.Set{}).Specs() {
		out = append(out, api.ToolInfo{Name: t.Name, About: t.Description, Enabled: true})
	}
	return append(out, api.ToolInfo{Name: codeModeTool, About: "Code mode: one small JavaScript program that calls the other tools, instead of many separate calls. It runs in a sandbox without files or network.",
		Enabled: config.Get("agent.code_mode", "false") == "true", Switch: true})
}

// UseApps is the apps tools for an API session in the daemon itself.
func (l localTasker) UseApps(ctx context.Context, q api.AppsReq) (string, error) {
	return l.sv.UseApps(ctx, l.key, q)
}
