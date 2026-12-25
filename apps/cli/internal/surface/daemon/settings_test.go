package daemon

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	authstore "github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
)

func settingsClient(t *testing.T) (*Server, *Client) {
	t.Helper()
	sv, url, _ := setupTest(t)
	return sv, &Client{Base: url, Token: testToken}
}

func TestSettingsListSetAndUnset(t *testing.T) {
	_, c := settingsClient(t)
	ctx := context.Background()
	if err := c.SetSetting(ctx, "linear.team", "eng"); err != nil {
		t.Fatal(err)
	}
	st, err := c.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(st.Settings, func(r SettingRow) bool { return r.Key == "linear.team" })
	if i < 0 || st.Settings[i].Value != "eng" || st.Settings[i].Src != "user" || st.Settings[i].Meaning == "" {
		t.Fatalf("linear.team row: %+v", st.Settings)
	}
	if st.Settings[i].Label != "Linear teams" {
		t.Fatalf("linear.team label %q", st.Settings[i].Label)
	}
	for _, r := range st.Settings {
		if r.Label == "" {
			t.Errorf("%s has no label", r.Key)
		}
	}
	if err := c.SetSetting(ctx, "warden.max", "many"); err == nil {
		t.Fatal("an invalid value must be refused")
	}
	if err := c.SetSetting(ctx, "roles.mian", "claude:opus"); err == nil || !strings.Contains(err.Error(), "unknown role") {
		t.Fatalf("an unknown role must be refused: %v", err)
	}
	if err := c.SetSetting(ctx, "notify.telegram.token", "x"); err == nil {
		t.Fatal("a secret key never goes through settings")
	}
	if err := c.UnsetSetting(ctx, "notify.telegram.token"); err == nil {
		t.Fatal("a secret key is never removed through settings")
	}
	if err := c.UnsetSetting(ctx, "linear.team"); err != nil {
		t.Fatal(err)
	}
	if v := config.Get("linear.team", ""); v != "" {
		t.Fatalf("unset left %q", v)
	}
}

func TestSettingsAPIKeysMaskedAndRemovable(t *testing.T) {
	_, c := settingsClient(t)
	ctx := context.Background()
	key := strings.Repeat("k", 12) + "wxyz"
	if err := c.SetKey(ctx, "linear", key); err != nil {
		t.Fatal(err)
	}
	if authstore.Stored("linear") != key {
		t.Fatal("key not stored")
	}
	st, err := c.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(st.Keys, func(k KeyRow) bool { return k.Service == "linear" })
	if i < 0 || st.Keys[i].Masked != "****wxyz" || strings.Contains(st.Keys[i].Masked, "kkkk") {
		t.Fatalf("keys: %+v", st.Keys)
	}
	if err := c.SetKey(ctx, "Bad Name", key); err == nil {
		t.Fatal("bad service name must be refused")
	}
	if err := c.RemoveKey(ctx, "linear"); err != nil {
		t.Fatal(err)
	}
	if authstore.Stored("linear") != "" {
		t.Fatal("key not removed")
	}
}

func TestSettingsListProvidersWithoutTheirKey(t *testing.T) {
	_, c := settingsClient(t)
	ctx := context.Background()
	key := "sk-gw-" + strings.Repeat("s", 20) + "9876"
	if err := c.SetKey(ctx, "provider-mygw", key); err != nil {
		t.Fatal(err)
	}
	if err := c.SetSetting(ctx, "provider.mygw.url", "https://gw.example.com"); err != nil {
		t.Fatal(err)
	}
	if err := c.SetSetting(ctx, "provider.mygw.key", key); err == nil {
		t.Fatal("a provider key never goes through settings")
	}
	st, err := c.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(st.Settings, func(r SettingRow) bool { return r.Key == "provider.mygw.url" })
	if i < 0 || st.Settings[i].Value != "https://gw.example.com" {
		t.Fatalf("no provider row: %+v", st.Settings)
	}
	if b, _ := json.Marshal(st); strings.Contains(string(b), key) {
		t.Fatal("the provider key leaks into /v1/settings")
	}
}

func TestSettingsListAPIProvidersAndTestTheirConnection(t *testing.T) {
	_, c := settingsClient(t)
	ctx := context.Background()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer kodo-placeholder" {
			w.WriteHeader(401)
			return
		}
		io.WriteString(w, `{"data":[{"id":"kodo-1"}]}`)
	}))
	defer srv.Close()
	for k, v := range map[string]string{"provider.kodo.url": srv.URL + "/v1", "provider.kodo.protocol": "openai", "provider.kodo.models": "kodo-manual"} {
		if err := c.SetSetting(ctx, k, v); err != nil {
			t.Fatal(err)
		}
	}
	st, err := c.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{"provider.kodo.url": srv.URL + "/v1", "provider.kodo.protocol": "openai", "provider.kodo.models": "kodo-manual"} {
		i := slices.IndexFunc(st.Settings, func(r SettingRow) bool { return r.Key == k })
		if i < 0 || st.Settings[i].Value != want {
			t.Errorf("%s row missing or wrong (a provider with no key yet still lists): %+v", k, st.Settings)
		}
	}
	if r, err := c.TestProvider(ctx, "kodo"); err != nil || r.OK || !strings.Contains(r.Error, "smithy auth set provider-kodo") {
		t.Fatalf("no key: %+v %v", r, err)
	}
	if err := c.SetKey(ctx, "provider-kodo", "kodo-placeholder"); err != nil {
		t.Fatal(err)
	}
	if r, err := c.TestProvider(ctx, "kodo"); err != nil || !r.OK || !slices.Equal(r.Models, []string{"kodo-1"}) {
		t.Fatalf("reachable: %+v %v", r, err)
	}
	if _, err := c.TestProvider(ctx, "nope"); err == nil {
		t.Fatal("an unknown provider must be a 404")
	}
}

func TestServeModeToggle(t *testing.T) {
	_, c := settingsClient(t)
	ctx := context.Background()
	if err := c.SetServe(ctx, false); err != nil {
		t.Fatal(err)
	}
	st, _ := c.Settings(ctx)
	if st.Serve || config.Get("auto.paused", "") != "true" {
		t.Fatalf("serve off: %+v paused=%q", st.Serve, config.Get("auto.paused", ""))
	}
	if err := c.SetServe(ctx, true); err != nil {
		t.Fatal(err)
	}
	if st, _ = c.Settings(ctx); !st.Serve {
		t.Fatal("serve on")
	}
}

func TestDoctorRunsThroughTheDaemon(t *testing.T) {
	sv, c := settingsClient(t)
	sv.Doctor = func(context.Context) []string { return []string{"ok   git found", "warn x"} }
	lines, err := c.Doctor(context.Background())
	if err != nil || len(lines) != 2 || lines[0] != "ok   git found" {
		t.Fatalf("doctor: %v %v", lines, err)
	}
}

// Every row names the section it shows under, so the TUI and the web group alike.
func TestSettingsRowsCarryTheirGroup(t *testing.T) {
	settingsClient(t)
	s, err := loadSettings()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range s.Settings {
		if !slices.Contains(config.Groups, r.Group) {
			t.Fatalf("%s: group %q", r.Key, r.Group)
		}
	}
}

// loadSettings finds the repo settings file once per call, not once per key (it runs git).
func TestLoadSettingsIsFast(t *testing.T) {
	settingsClient(t)
	start := time.Now()
	if _, err := loadSettings(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Fatalf("loadSettings took %v, want under 500ms", d)
	}
}

// A browser sends a body-less DELETE with no Content-Type; the Origin checks still guard it.
func TestBodylessDeleteNeedsNoContentType(t *testing.T) {
	_, c := settingsClient(t)
	ctx := context.Background()
	hdr := func(kv ...string) map[string]string {
		h := map[string]string{"Authorization": "Bearer " + testToken}
		for i := 0; i < len(kv); i += 2 {
			h[kv[i]] = kv[i+1]
		}
		return h
	}
	for _, tc := range []struct {
		name string
		h    map[string]string
		want int
	}{
		{"no content type", hdr(), 200},
		{"json content type", hdr("Content-Type", "application/json"), 200},
		{"same origin", hdr("Origin", c.Base, "Sec-Fetch-Site", "same-origin"), 200},
		{"cross-site", hdr("Sec-Fetch-Site", "cross-site"), 403},
		{"foreign origin", hdr("Origin", "https://evil.example"), 403},
	} {
		if err := c.SetKey(ctx, "linear", strings.Repeat("k", 12)+"wxyz"); err != nil {
			t.Fatal(err)
		}
		if err := c.SetSetting(ctx, "linear.team", "eng"); err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{"/v1/keys/linear", "/v1/settings/linear.team"} {
			if res := do(t, "DELETE", c.Base+p, "", tc.h); res.StatusCode != tc.want {
				t.Errorf("%s %s: %d, want %d", tc.name, p, res.StatusCode, tc.want)
			}
		}
	}
	if res := do(t, "DELETE", c.Base+"/v1/keys/linear", "x", hdr("Content-Type", "text/plain")); res.StatusCode != 415 {
		t.Errorf("DELETE with a text body: %d, want 415", res.StatusCode)
	}
}

func BenchmarkLoadSettings(b *testing.B) {
	for b.Loop() {
		if _, err := loadSettings(); err != nil {
			b.Fatal(err)
		}
	}
}

func TestSettingsReportThePromptFile(t *testing.T) {
	_, c := settingsClient(t)
	st, err := c.Settings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Prompt.Path != PromptStatus().Path || !strings.HasSuffix(st.Prompt.Path, "prompt.md") || st.Prompt.Active {
		t.Fatalf("prompt state: %+v", st.Prompt)
	}
}

// A screen saves for the user, so it lists nothing that only a repo's settings hold, and its numbers
// say their limits.
func TestSettingsRowsAreOnesTheUserCanSet(t *testing.T) {
	settingsClient(t)
	s, err := loadSettings()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range s.Settings {
		if strings.HasPrefix(r.Key, "stack.") {
			t.Errorf("%s is listed, and nothing reads it from the user's settings", r.Key)
		}
		if r.Key == "session.max" && (r.Min != 20 || r.Max != 100) {
			t.Errorf("session.max from %d to %d", r.Min, r.Max)
		}
		if r.Key == "notify.kinds" {
			for _, k := range connect.DefaultKinds() {
				if !slices.Contains(strings.Split(r.Default, ","), k) {
					t.Errorf("%s is sent by default and the setting does not show it", k)
				}
			}
		}
	}
}
