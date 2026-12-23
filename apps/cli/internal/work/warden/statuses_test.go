package warden

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/linear"
)

func TestDoctorChecksAutoStatuses(t *testing.T) {
	newDoctor(t, "git", "gh")
	t.Setenv("LINEAR_API_KEY", "lin_api_SECRET")
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Write([]byte(`{"data":{"workflowStates":{"nodes":[{"name":"Approved","team":{"key":"ENG"}}]}}}`))
	}))
	defer srv.Close()
	old := linear.Endpoint
	linear.Endpoint = srv.URL
	defer func() { linear.Endpoint = old }()

	if o, _ := doctor(t); strings.Contains(o, "auto.statuses") || calls != 0 {
		t.Fatalf("unset, it still checked (%d calls):\n%s", calls, o)
	}
	for _, c := range []struct{ key, value, want string }{
		{"auto.statuses", "approved", "  warn  auto.statuses is set but no source in auto.sources has statuses"},
		{"auto.sources", "github,linear", "  warn  auto.statuses not checked: linear: set linear.team"},
		{"linear.team", "ENG", "  ok    auto.statuses: approved\n"},
		{"auto.statuses", "Approved,Aproved", "  warn  auto.statuses: no status Aproved in Linear team ENG\n"},
		{"linear.team", "ENG,OPS", "  warn  auto.statuses: no status Approved in Linear team OPS\n"},
		{"auto.sources", "board", "  warn  auto.statuses is set but no source in auto.sources has statuses"},
		{"board.linear_sync", "true", "  warn  auto.statuses: no status Aproved in Linear team ENG, OPS\n"},
	} {
		if err := config.Set(config.UserFile(), c.key, c.value); err != nil {
			t.Fatal(err)
		}
		o, code := doctor(t)
		if !strings.Contains(o, c.want) || code != 0 || strings.Contains(o, "SECRET") {
			t.Errorf("%s=%s: code %d, want %q in:\n%s", c.key, c.value, code, c.want, o)
		}
	}
}
