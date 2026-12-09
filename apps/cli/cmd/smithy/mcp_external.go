package main

import (
	"context"
	"fmt"
	"os"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/mcp"
)

func runExternalMCP(name string) int {
	servers, err := config.MCPServers()
	server, ok := servers[name]
	if err != nil || !ok || !server.Enabled || (server.URL == "" && len(server.Argv) == 0) || (server.URL != "" && server.Tools == nil) || (server.Tools != nil && len(server.Tools) == 0) {
		fmt.Fprintln(os.Stderr, "smithy mcp: external server unavailable:", name)
		return 1
	}
	if server.URL != "" {
		if err := mcp.FilterExternalHTTP(os.Stdin, os.Stdout, server.URL, server.Tools); err != nil {
			fmt.Fprintln(os.Stderr, "smithy mcp:", err)
			return 1
		}
		return 0
	}
	cmd := mcp.ExternalCommand(context.Background(), server)
	cmd.Stderr = os.Stderr
	var errRun error
	if server.Tools == nil {
		cmd.Stdin, cmd.Stdout = os.Stdin, os.Stdout
		errRun = cmd.Run()
	} else {
		in, err := cmd.StdinPipe()
		if err != nil {
			fmt.Fprintln(os.Stderr, "smithy mcp:", err)
			return 1
		}
		defer in.Close()
		out, err := cmd.StdoutPipe()
		if err != nil {
			fmt.Fprintln(os.Stderr, "smithy mcp:", err)
			return 1
		}
		defer out.Close()
		if err := cmd.Start(); err != nil {
			fmt.Fprintln(os.Stderr, "smithy mcp:", err)
			return 1
		}
		errRun = mcp.FilterExternalTools(os.Stdin, os.Stdout, in, out, server.Tools)
		if errRun != nil {
			_ = cmd.Process.Kill()
		}
		if err := cmd.Wait(); errRun == nil {
			errRun = err
		}
	}
	if errRun != nil {
		fmt.Fprintln(os.Stderr, "smithy mcp:", errRun)
		return 1
	}
	return 0
}
