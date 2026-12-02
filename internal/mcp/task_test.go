//go:build harness

package mcp

import (
	"context"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/internal/api"
)

type fakeTasker struct{ got api.TaskRunReq }

func (f *fakeTasker) TaskRun(_ context.Context, r api.TaskRunReq) (api.TaskRunView, error) {
	f.got = r
	return api.TaskRunView{ID: "j1-1", State: "running"}, nil
}

func (f *fakeTasker) TaskOutput(_ context.Context, id string) (api.TaskOutput, error) {
	return api.TaskOutput{ID: id, State: "failed", Code: 1, Output: "boom\n"}, nil
}

func TestTaskTools(t *testing.T) {
	t.Parallel()
	f := &fakeTasker{}
	ts := TaskTools(func() (Tasker, error) { return f, nil })
	out, isErr := call(context.Background(), ts[0], map[string]any{"command": "go test ./...", "digest": "only failing tests", "timeout": float64(60)})
	if isErr || !strings.Contains(out, "j1-1") || f.got.Command != "go test ./..." || f.got.Timeout != 60 || f.got.Digest != "only failing tests" {
		t.Fatalf("task_run: %q %v %+v", out, isErr, f.got)
	}
	if out, isErr := call(context.Background(), ts[0], map[string]any{}); !isErr {
		t.Fatalf("task_run needs a command or workflow: %q", out)
	}
	if out, isErr := call(context.Background(), ts[0], map[string]any{"command": "x", "workflow": "y"}); !isErr {
		t.Fatalf("not both: %q", out)
	}
	out, isErr = call(context.Background(), ts[1], map[string]any{"id": "j1-1"})
	if isErr || !strings.Contains(out, "failed, exit 1") || !strings.Contains(out, "boom") {
		t.Fatalf("task_output: %q", out)
	}
}
