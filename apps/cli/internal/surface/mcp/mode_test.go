package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// The session only names the mode: the question goes to the daemon, and nothing changes before its answer.
func TestModeToolAsksAPerson(t *testing.T) {
	f := &fakeAsker{asked: map[string]string{}}
	tool := ModeTool(func() (Asker, error) { return f, nil })
	call := func(tool Tool, args string) (string, error) {
		var a Args
		if err := json.Unmarshal([]byte(args), &a); err != nil {
			t.Fatal(err)
		}
		return tool.Call(context.Background(), a)
	}
	out, err := call(tool, `{"mode":"auto"}`)
	if err != nil || !strings.Contains(out, "only when a person presses it") {
		t.Fatalf("%q %v", out, err)
	}
	if len(f.specs) != 1 || !strings.HasPrefix(f.specs[0].ID, "mode:auto/") || len(f.specs[0].Options) != 0 {
		t.Fatalf("asked %+v", f.specs)
	}
	for _, bad := range []string{`{}`, `{"mode":"yolo"}`} {
		if _, err := call(tool, bad); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
	off := ModeTool(func() (Asker, error) { return nil, errors.New("no daemon") })
	if _, err := call(off, `{"mode":"manual"}`); err == nil || !strings.Contains(err.Error(), "needs smithy daemon") {
		t.Errorf("without a daemon: %v", err)
	}
}
