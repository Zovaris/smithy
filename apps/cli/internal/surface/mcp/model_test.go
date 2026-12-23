package mcp

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

type fakeModeler struct{ got api.ModelReq }

func (f *fakeModeler) Model(_ context.Context, q api.ModelReq) (string, error) {
	f.got = q
	return "said", nil
}

func TestModelToolPassesTheWordsOn(t *testing.T) {
	f := &fakeModeler{}
	tool := ModelTool(func() (Modeler, error) { return f, nil })
	var a Args
	if err := json.Unmarshal([]byte(`{"agent":"OpenCode","model":"DeepSeek Flash 4.1","effort":"max","scope":"idea"}`), &a); err != nil {
		t.Fatal(err)
	}
	out, err := tool.Call(t.Context(), a)
	if err != nil || out != "said" || f.got != (api.ModelReq{Agent: "OpenCode", Model: "DeepSeek Flash 4.1", Effort: "max", Scope: "idea"}) {
		t.Fatalf("%q %v %+v", out, err, f.got)
	}
	if _, err := tool.Call(t.Context(), Args{}); err == nil {
		t.Error("no scope")
	}
}
