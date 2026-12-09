package daemon

import (
	"bytes"
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
)

func TestSwitchesDefaultOff(t *testing.T) {
	isolate(t)
	if auto.Enabled() {
		t.Fatal("auto must be off by default")
	}
	if m := TendMode(); m != "off" {
		t.Fatalf("tend default %q, want off", m)
	}
}

func TestServicesAPI(t *testing.T) {
	_, c := settingsClient(t)
	ctx := context.Background()
	s, err := c.Services(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if s.Auto.Enabled || s.Tend.Mode != "off" || s.Auto.Sources == nil {
		t.Fatalf("defaults: %+v", s)
	}
	a, err := c.SetAuto(ctx, true)
	if err != nil || !a.Enabled || !auto.Enabled() {
		t.Fatalf("auto on: %+v %v", a, err)
	}
	tm, err := c.SetTend(ctx, "watch")
	if err != nil || tm.Mode != "watch" || TendMode() != "watch" {
		t.Fatalf("tend watch: %+v %v", tm, err)
	}
	if _, err := c.SetTend(ctx, "loud"); err == nil {
		t.Fatal("bad mode must be refused")
	}
	req, _ := http.NewRequest("PUT", c.Base+"/v1/auto", strings.NewReader(`{"enabled":false}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 401 {
		t.Fatalf("no token must be refused: %v %v", resp, err)
	}
	resp.Body.Close()
}

func TestSwitchCommands(t *testing.T) {
	isolate(t)
	if code := auto.Main([]string{"on"}); code != 0 || !auto.Enabled() {
		t.Fatalf("auto on: %d", code)
	}
	if code := auto.Main([]string{"off"}); code != 0 || auto.Enabled() {
		t.Fatalf("auto off: %d", code)
	}
	if code := TendMain([]string{"fix"}); code != 0 || TendMode() != "fix" {
		t.Fatalf("tend fix: %d %q", code, TendMode())
	}
	if code := TendMain([]string{"loud"}); code != 2 {
		t.Fatalf("bad mode: %d", code)
	}
	if v, _ := config.UserGet("tend.daemon", ""); v != "fix" {
		t.Fatalf("tend.daemon %q", v)
	}
}

func TestServicesLinesWithoutDaemon(t *testing.T) {
	isolate(t)
	var b bytes.Buffer
	PrintServices(&b, LocalServices())
	out := b.String()
	for _, want := range []string{"daemon     stopped", "auto       off", "tend       off", "tailscale  ", "webhooks   "} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if n := strings.Count(out, "\n"); n != 5 {
		t.Errorf("want 5 lines, got %d:\n%s", n, out)
	}
}

func isolate(t *testing.T) {
	h := t.TempDir()
	t.Setenv("SMITHY_HOME", h)
	t.Setenv("SMITHY_CONFIG", filepath.Join(h, "config.json"))
}
