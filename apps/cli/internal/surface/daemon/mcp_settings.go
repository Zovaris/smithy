package daemon

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/mcp"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

func writeMCPSettings(w http.ResponseWriter) {
	var out api.MCPState
	for _, name := range mcp.BuiltinNames() {
		out.Tools = append(out.Tools, api.MCPEntry{Name: name, Enabled: config.MCPToolAllowed(name)})
	}
	servers, err := config.MCPServers()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	for name, server := range servers {
		transport := "stdio"
		if server.URL != "" {
			transport = "https"
		}
		out.Servers = append(out.Servers, api.MCPEntry{Name: name, Enabled: server.Enabled, Transport: transport})
	}
	slices.SortFunc(out.Servers, func(a, b api.MCPEntry) int { return strings.Compare(a.Name, b.Name) })
	writeJSON(w, 200, out)
}

func (sv *Server) listMCPSettings(w http.ResponseWriter, r *http.Request) {
	if settingsGuard(w, r) {
		writeMCPSettings(w)
	}
}

func (sv *Server) changeMCP(w http.ResponseWriter, r *http.Request) {
	if !settingsGuard(w, r) {
		return
	}
	var change api.MCPChange
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&change); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid MCP settings request"})
		return
	}
	var err error
	switch {
	case change.Kind == "server":
		err = config.ChangeMCPServer(change.Name, change.Action, config.MCPServer{Argv: change.Argv, URL: change.URL, Tools: change.Tools, Enabled: change.Enabled})
	case change.Kind == "tool" && change.Action == "enable" && slices.Contains(mcp.BuiltinNames(), change.Name):
		err = config.Set(config.UserFile(), "mcp.tools."+change.Name, strconv.FormatBool(change.Enabled))
	case change.Kind == "tool" && change.Action == "enable" && change.Name == codeModeTool:
		err = config.Set(config.UserFile(), "agent.code_mode", strconv.FormatBool(change.Enabled))
	default:
		writeJSON(w, 400, map[string]string{"error": "unknown MCP setting"})
		return
	}
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	writeMCPSettings(w)
}

func (sv *Server) externalMCPTools(w http.ResponseWriter, r *http.Request) {
	if !settingsGuard(w, r) {
		return
	}
	servers, err := config.MCPServers()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	server, ok := servers[r.PathValue("name")]
	if !ok || !server.Enabled {
		writeJSON(w, 400, map[string]string{"error": "Enable this MCP server before loading its tools"})
		return
	}
	names, err := mcp.ExternalTools(r.Context(), server)
	if err != nil {
		writeJSON(w, 502, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	out := api.MCPState{AllTools: server.Tools == nil}
	for _, name := range names {
		out.Tools = append(out.Tools, api.MCPEntry{Name: name, Enabled: out.AllTools || slices.Contains(server.Tools, name)})
	}
	writeJSON(w, 200, out)
}
