package usagescript

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// A CodexBar provider script with its own key in it runs as it is; the request carries the key
// smithy bound, not the script's.
func TestCodexBarScriptRunsThroughTheAdapterWithTheBoundKey(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	var mu sync.Mutex
	var sent string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		sent = r.Header.Get("Authorization")
		mu.Unlock()
		_, _ = w.Write([]byte(`{"five":40,"week":10}`))
	}))
	defer api.Close()
	dir := t.TempDir()
	adapter, err := Adapter(filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	if again, err := Adapter(filepath.Join(dir, "cache")); err != nil || again != adapter {
		t.Fatal(again, err)
	}
	write(t, dir, "kodo.codexbar.js", `(() => {
  const API_KEY = "key-written-in-the-script";
  defineProvider({ id: "kodo", name: "Kodo", async fetchUsage(ctx) {
    const r = await ctx.http.get("`+api.URL+`/usage", { headers: { Authorization: "Bearer " + API_KEY } });
    if (r.status !== 200) throw ctx.fail.apiFailure("HTTP " + r.status);
    const d = JSON.parse(r.bodyText);
    return {
      primary: { title: "Session (5h)", usedPercent: d.five, windowMinutes: 300, resetsAt: "2099-01-01T00:00:00.000Z" },
      secondary: { title: "Weekly (7d)", usedPercent: d.week, windowMinutes: 10080 },
      tertiary: { title: "Monthly credits", usedPercent: 250 },
      details: [{ title: "rows smithy leaves", rows: [] }],
    };
  } });
})();`, 0o600)
	ss := List(dir, exec.LookPath, adapter)
	if len(ss) != 1 || ss[0].Name != "kodo" {
		t.Fatalf("%+v", ss)
	}
	r, err := Run(context.Background(), ss[0], Bind{Provider: "kodo", BaseURL: api.URL, Key: "sk-bound-key-9"}, 20*time.Second, func(s string) { t.Log(s) })
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	got := sent
	mu.Unlock()
	if got != "Bearer sk-bound-key-9" {
		t.Fatalf("the request carried %q", got)
	}
	want := []Window{
		{ID: "five_hour", Label: "Session (5h)", Minutes: 300, Used: 0.4, ResetsAt: time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC).Unix()},
		{ID: "seven_day", Label: "Weekly (7d)", Minutes: 10080, Used: 0.1},
		{ID: "month", Label: "Monthly credits", Used: 1},
	}
	if len(r.Windows) != 3 {
		t.Fatalf("%+v", r)
	}
	for i, w := range want {
		if r.Windows[i] != w {
			t.Errorf("window %d = %+v, want %+v", i, r.Windows[i], w)
		}
	}
	// Without a bound key the script's own key is sent, as CodexBar would.
	if _, err := Run(context.Background(), ss[0], Bind{}, 20*time.Second, nil); err != nil || sent != "Bearer key-written-in-the-script" {
		t.Fatalf("unbound: %q %v", sent, err)
	}
}
