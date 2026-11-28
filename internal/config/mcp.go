package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var mcpName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

type MCPServer struct {
	Argv    []string `json:"argv,omitempty"`
	URL     string   `json:"url,omitempty"`
	Tools   []string `json:"tools"`
	Enabled bool     `json:"enabled"`
}

func MCPServers() (map[string]MCPServer, error) {
	v, err := UserGet("mcp.servers", "{}")
	if err != nil {
		return nil, err
	}
	servers := map[string]MCPServer{}
	if err := json.Unmarshal([]byte(v), &servers); err != nil || servers == nil {
		return nil, errors.New("invalid mcp.servers in user settings")
	}
	for name, server := range servers {
		if err := validateMCPServer(name, server); err != nil {
			return nil, err
		}
	}
	return servers, nil
}

func validateMCPTools(tools []string) error {
	if len(tools) > 500 {
		return errors.New("too many selected MCP tools")
	}
	for _, tool := range tools {
		if tool == "" || len(tool) > 256 || strings.ContainsAny(tool, "\x00\r\n") {
			return errors.New("invalid MCP tool name")
		}
	}
	return nil
}

func validateMCPServer(name string, server MCPServer) error {
	if err := validateMCPTools(server.Tools); err != nil {
		return err
	}
	if !mcpName.MatchString(name) || strings.EqualFold(name, "smithy") {
		return errors.New("use a server name with letters, numbers, dashes, or underscores (smithy is reserved)")
	}
	argv := server.Argv
	if server.URL != "" {
		u, err := url.Parse(server.URL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(argv) != 0 {
			return errors.New("use an HTTPS MCP URL without credentials, query parameters, or extra arguments")
		}
		return nil
	}
	if len(argv) == 0 || argv[0] == "" || strings.HasPrefix(argv[0], "-") ||
		(!filepath.IsAbs(argv[0]) && strings.ContainsAny(argv[0], `/\`)) {
		return errors.New("use an executable name on PATH or an absolute path")
	}
	for _, arg := range argv {
		if strings.ContainsAny(arg, "\x00\r\n") {
			return errors.New("server arguments must be single-line text")
		}
	}
	return nil
}

func ChangeMCPServer(name, action string, input MCPServer) error {
	if !mcpName.MatchString(name) || strings.EqualFold(name, "smithy") {
		return errors.New("invalid external MCP server name")
	}
	file, err := target(UserFile())
	if err != nil {
		return err
	}
	return withLock(file, func() error {
		servers, err := MCPServers()
		if err != nil {
			return err
		}
		server, exists := servers[name]
		switch action {
		case "add":
			if exists {
				return fmt.Errorf("MCP server %s already exists", name)
			}
			if err := validateMCPServer(name, input); err != nil {
				return err
			}
			input.Enabled = false
			servers[name] = input
		case "enable":
			if !exists {
				return fmt.Errorf("MCP server %s not found", name)
			}
			server.Enabled = input.Enabled
			servers[name] = server
		case "tools":
			if !exists {
				return fmt.Errorf("MCP server %s not found", name)
			}
			if err := validateMCPTools(input.Tools); err != nil {
				return err
			}
			slices.Sort(input.Tools)
			server.Tools = slices.Compact(input.Tools)
			servers[name] = server
		case "remove":
			if !exists {
				return fmt.Errorf("MCP server %s not found", name)
			}
			delete(servers, name)
		default:
			return errors.New("unknown MCP action")
		}
		raw, err := json.Marshal(servers)
		if err != nil {
			return err
		}
		return set(file, "mcp.servers", string(raw))
	})
}

func MCPToolAllowed(name string) bool {
	v, err := UserGet("mcp.tools."+name, "true")
	return err == nil && v == "true"
}
