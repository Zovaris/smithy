package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGeneratedIsCurrent(t *testing.T) {
	t.Parallel()
	src, err := Generate(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	cur, err := os.ReadFile(filepath.Join("..", "..", Out))
	if err != nil || !bytes.Equal(cur, src) {
		t.Fatalf("%s is stale: run go run ./tools/gen-ts", Out)
	}
}

func TestShapes(t *testing.T) {
	t.Parallel()
	src, err := Generate(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	for _, want := range []string{
		"export type LiveMsg = {",
		"  error?: LiveError;",
		"  since?: Record<string, number>;",
		"  started: string;",
		"  sessions: Session[];",
		"  usage?: Usage;",
		"  subscribe: { params: SubscribeParams; result: SubscribeResult };",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(s, "export type Error ") {
		t.Error("live.Error shadows the global Error")
	}
}

func TestForgeVerbsCopied(t *testing.T) {
	t.Parallel()
	src, err := Generate(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "export const FORGE_VERBS = [\n  \"forging\",\n") {
		t.Fatal("FORGE_VERBS missing from the generated file")
	}
}

func TestStatesCopied(t *testing.T) {
	t.Parallel()
	src, err := Generate(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "export const STATES = {\n  working: { glyph: \"●\", dark: \"#f2762e\"") {
		t.Fatal("STATES missing from the generated file")
	}
}
