//go:build harness

package daemon

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/Zovaris/smithy/internal/api"
	"github.com/Zovaris/smithy/internal/config"
	"github.com/Zovaris/smithy/internal/mcp"
	"github.com/Zovaris/smithy/internal/text"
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
	if !readBody(w, r, &change, "an MCP change") {
		return
	}
	var err error
	switch {
	case change.Kind == "server":
		err = config.ChangeMCPServer(change.Name, change.Action, config.MCPServer{Argv: change.Argv, URL: change.URL, Enabled: change.Enabled})
	case change.Kind == "tool" && change.Action == "enable" && slices.Contains(mcp.BuiltinNames(), change.Name):
		err = config.Set(config.UserFile(), "mcp.tools."+change.Name, strconv.FormatBool(change.Enabled))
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
