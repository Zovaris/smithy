//go:build harness

package main

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestExternalMCPCommandAcceptsServerName(t *testing.T) {
	args, code, done := entry("mcp", commands["mcp"], []string{"--external", "fixture"})
	if done || code != 0 || !slices.Equal(args, []string{"--external", "fixture"}) {
		t.Fatalf("args = %q, exit = %d, done = %v", args, code, done)
	}
	t.Setenv("SMITHY_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	if code := commands["mcp"].run(args); code != 1 {
		t.Fatalf("unconfigured MCP exited %d", code)
	}
}
