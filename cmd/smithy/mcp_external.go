//go:build harness

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/Zovaris/smithy/internal/config"
)

func runExternalMCP(name string) int {
	servers, err := config.MCPServers()
	server, ok := servers[name]
	if err != nil || !ok || !server.Enabled || len(server.Argv) == 0 {
		fmt.Fprintln(os.Stderr, "smithy mcp: external server unavailable:", name)
		return 1
	}
	cmd := exec.Command(server.Argv[0], server.Argv[1:]...)
	cmd.Dir = filepath.Dir(config.UserFile())
	cmd.Env = []string{}
	for _, key := range []string{"HOME", "PATH", "USERPROFILE", "SystemRoot", "APPDATA", "LOCALAPPDATA", "LANG", "LC_ALL", "TMPDIR", "TEMP"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "smithy mcp:", err)
		return 1
	}
	return 0
}
