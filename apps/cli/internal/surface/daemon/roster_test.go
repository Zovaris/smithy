package daemon

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

func TestRosterReadAndSave(t *testing.T) {
	sv, c := settingsClient(t)
	code, b := status(t, do(t, "GET", c.Base+"/v1/roster", "", bearer(testToken)))
	var got struct {
		Roster struct {
			Limits struct {
				MaxDepth int `json:"max_depth"`
			} `json:"limits"`
			Roles map[string]struct{ Spawn []string } `json:"roles"`
		} `json:"roster"`
		BuiltIns []string `json:"builtins"`
		Tiers    []string `json:"tiers"`
		Notes    []string `json:"notes"`
	}
	if code != 200 || json.Unmarshal([]byte(b), &got) != nil || got.Roster.Limits.MaxDepth != 3 || got.Roster.Roles["build"].Spawn == nil || len(got.BuiltIns) != 9 || len(got.Tiers) != 4 {
		t.Fatalf("roster: %d %s", code, b)
	}
	if len(got.Notes) != 1 || !strings.Contains(got.Notes[0], "No roster yet") {
		t.Errorf("a missing roster is not said: %v", got.Notes)
	}
	good := `{"roster":{"limits":{"max_depth":2,"max_running":10},"models":[{"id":"claude:anthropic/sonnet","tier":"mid","roles":["build","fixer"]}],"roles":{"fixer":{"spawn":["explore"],"about":"fixes"}}}}`
	if code, b := status(t, do(t, "PUT", c.Base+"/v1/roster", good, bearer(testToken))); code != 200 {
		t.Fatalf("save: %d %s", code, b)
	}
	if v, _ := config.UserGet("roster", ""); !strings.Contains(v, `"fixer"`) || !strings.Contains(v, `"max_depth":2`) {
		t.Fatalf("saved %s", v)
	}
	bad := strings.Replace(good, `"mid"`, `"huge"`, 1)
	if code, b := status(t, do(t, "PUT", c.Base+"/v1/roster", bad, bearer(testToken))); code != 400 || !strings.Contains(b, "tier") {
		t.Fatalf("unknown tier: %d %s", code, b)
	}
	for _, d := range []string{"0", "6"} {
		deep := strings.Replace(good, `"max_depth":2`, `"max_depth":`+d, 1)
		if code, b := status(t, do(t, "PUT", c.Base+"/v1/roster", deep, bearer(testToken))); code != 400 || !strings.Contains(b, "1-5") {
			t.Fatalf("depth %s: %d %s", d, code, b)
		}
	}
	rw, _ := pairDevice(t, sv, "laptop", ScopeRW)
	if code, b := status(t, do(t, "PUT", c.Base+"/v1/roster", good, bearer(rw))); code != 403 || !strings.Contains(b, "daemon token") {
		t.Fatalf("a device never changes the roster: %d %s", code, b)
	}
	if code, _ := status(t, do(t, "GET", c.Base+"/v1/roster", "", bearer(rw))); code != 200 {
		t.Fatalf("a device reads the roster: %d", code)
	}
}
