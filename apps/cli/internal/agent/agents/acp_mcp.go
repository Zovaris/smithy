package agents

import (
	"path/filepath"
	"slices"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/acp"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

func ACPMCPServers(o Options, getenv func(string) string) ([]acp.MCPServer, error) {
	if len(KitMCP) == 0 {
		return nil, nil
	}
	settings, err := filepath.Abs(config.UserFile())
	if err != nil {
		return nil, err
	}
	useMCP, _ := KitChoice()
	var servers []acp.MCPServer
	if useMCP {
		args := slices.Clone(KitMCP[1:])
		if o.ReadOnly {
			args = append(args, "--readonly")
		}
		env := map[string]string{"SMITHY_CONFIG": settings}
		if batch, id := cardOf(o.Log, o.Cwd); batch != "" {
			env["SMITHY_MCP_CARD"] = batch + "/" + id
		}
		if o.Profile == "auto" || o.Bg || getenv(WorkerEnv) != "" {
			env["SMITHY_MCP_WORKER"] = "1"
		}
		if key := getenv("SMITHY_SESSION_KEY"); key != "" && !o.ReadOnly {
			env["SMITHY_SESSION"], env["SMITHY_SESSION_KEY"] = getenv("SMITHY_SESSION"), key
			if v := getenv(ChatEnv); v != "" {
				env[ChatEnv] = v
			}
		}
		servers = append(servers, acp.MCPServer{Name: "smithy", Command: KitMCP[0], Args: args, Env: env})
	}
	if o.ReadOnly {
		return servers, nil
	}
	apps, hasApps := appsServer(settings, getenv)
	if s := apps; hasApps {
		servers = append(servers, acp.MCPServer{Name: AppsServer, Command: s.Command, Args: s.Args, Env: s.Env})
	}
	external, err := config.MCPServers()
	if err != nil {
		return nil, err
	}
	for _, name := range sortedKeys(external) {
		server := external[name]
		if !server.Enabled || hasApps && name == AppsServer || (server.Tools != nil && len(server.Tools) == 0) {
			continue
		}
		if server.URL != "" {
			m := acp.MCPServer{Name: name}
			if server.Tools == nil {
				m.URL = server.URL
			} else {
				m.Command = KitMCP[0]
				m.Args = append(slices.Clone(KitMCP[1:]), "--external", name)
				m.Env = map[string]string{"SMITHY_CONFIG": settings}
			}
			servers = append(servers, m)
			continue
		}
		m := acp.MCPServer{Name: name, Command: KitMCP[0], Args: append(slices.Clone(KitMCP[1:]), "--external", name), Env: map[string]string{"SMITHY_CONFIG": settings}}
		servers = append(servers, m)
	}
	return servers, nil
}
