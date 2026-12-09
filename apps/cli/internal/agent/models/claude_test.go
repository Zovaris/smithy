package models

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/limits"
)

const claudeInit = `{"type":"system","subtype":"init"}
{"type":"control_response","response":{"subtype":"success","request_id":"other","response":{}}}
{"type":"control_response","response":{"subtype":"success","request_id":"smithy-models","response":{"commands":[],"models":[` +
	`{"value":"default","resolvedModel":"claude-opus-5-5","displayName":"Default (recommended)","description":"Opus 5.5"},` +
	`{"value":"opus","resolvedModel":"claude-opus-5-5","displayName":"Opus 5.5"},` +
	`{"value":"haiku","resolvedModel":"claude-haiku-5-5","displayName":"Haiku 5.5"},` +
	`{"value":"claude-opus-5","resolvedModel":"claude-opus-5","displayName":"Opus 5"}]}}}
`

func TestClaudeInitializeReadsTheCLIsModelList(t *testing.T) {
	t.Parallel()
	var sent bytes.Buffer
	ms, err := claudeModels(strings.NewReader(claudeInit), &sent)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sent.String(), `"subtype":"initialize"`) || strings.Contains(sent.String(), `"type":"user"`) {
		t.Fatalf("only an initialize request may be sent, no turn: %s", sent.String())
	}
	got := []string{}
	for _, m := range ms {
		got = append(got, m.ID+"="+m.Name+">"+m.Alias)
	}
	want := "default=Default (recommended)>claude-opus-5-5 opus=Opus 5.5>claude-opus-5-5 haiku=Haiku 5.5>claude-haiku-5-5 claude-opus-5=Opus 5>"
	if strings.Join(got, " ") != want {
		t.Fatalf("got %q", strings.Join(got, " "))
	}
	if !ms[0].Default || ms[1].Default {
		t.Fatalf("the CLI's default entry is the default: %+v", ms[:2])
	}
}

func TestClaudeInitializeWithoutModelsIsAnError(t *testing.T) {
	t.Parallel()
	if _, err := claudeModels(strings.NewReader("{\"type\":\"system\"}\n"), &bytes.Buffer{}); err == nil {
		t.Fatal("no control response must fail")
	}
}

func TestClaudePrefersTheCLIOverModelsDev(t *testing.T) {
	t.Parallel()
	d := deps(t)
	d.Catalog = catalog(map[string][]limits.Model{"anthropic": anthropic}, nil)
	d.ClaudeModel = func() string { return "claude-sonnet-5-5" }
	d.Claude = func(context.Context) ([]Model, error) {
		return claudeModels(strings.NewReader(claudeInit), &bytes.Buffer{})
	}
	l, err := Discover(context.Background(), d, "claude")
	if err != nil || ids(l) != "default,opus,haiku,claude-opus-5" || l.Source != "claude (initialize)" {
		t.Fatalf("got %q from %q, %v", ids(l), l.Source, err)
	}
	d.Claude = func(context.Context) ([]Model, error) { return nil, errors.New("claude not found") }
	l, _ = Discover(context.Background(), d, "claude")
	if !strings.HasPrefix(l.Source, "models.dev") {
		t.Fatalf("models.dev is the fallback, got %q", l.Source)
	}
}
