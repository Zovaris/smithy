package mcp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

type fakeChat struct {
	Chat
	merge api.MergeReq
	issue api.IssueReq
}

func (f *fakeChat) Merge(_ context.Context, q api.MergeReq) (string, error) {
	f.merge = q
	return "merged", nil
}

func (f *fakeChat) Issue(_ context.Context, q api.IssueReq) (string, error) {
	f.issue = q
	return "filed", nil
}

func TestChatToolsPassOnWhatTheBotSays(t *testing.T) {
	t.Parallel()
	f := &fakeChat{}
	on := map[string]Tool{}
	for _, tool := range ChatTools(func() (Chat, error) { return f, nil }) {
		on[tool.Name] = tool
	}
	if out, bad := call(t.Context(), on["merge"], map[string]any{"pr": "https://github.com/o/r/pull/7", "checked": "ran it"}); bad || out != "merged" || f.merge != (api.MergeReq{PR: "https://github.com/o/r/pull/7", Checked: "ran it"}) {
		t.Fatalf("%q %+v", out, f.merge)
	}
	if out, bad := call(t.Context(), on["issue"], map[string]any{"title": "Dark mode", "body": "Why\nand how"}); bad || out != "filed" || f.issue != (api.IssueReq{Title: "Dark mode", Body: "Why\nand how"}) {
		t.Fatalf("%q %+v", out, f.issue)
	}
	for name, args := range map[string]map[string]any{"merge": {"pr": "x"}, "issue": {"title": "x"}, "model": {"model": "x"}} {
		if out, bad := call(t.Context(), on[name], args); !bad {
			t.Errorf("%s with a part missing: %q", name, out)
		}
	}
	full := map[string]map[string]any{"merge": {"pr": "x", "checked": "y"}, "issue": {"title": "x", "body": "y"}}
	for _, tool := range ChatTools(func() (Chat, error) { return nil, errors.New("no daemon") }) {
		if args := full[tool.Name]; args != nil {
			if out, bad := call(t.Context(), tool, args); !bad || !strings.Contains(out, "smithy daemon") {
				t.Errorf("%s without a daemon: %q", tool.Name, out)
			}
		}
	}
}
