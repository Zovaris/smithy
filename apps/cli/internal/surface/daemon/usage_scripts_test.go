package daemon

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	authstore "github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
)

func usageScript(t *testing.T, name, body string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	dir := filepath.Join(layout.Home(), "usage")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func usageProvider(t *testing.T, name, key string) {
	t.Helper()
	for k, v := range map[string]string{"url": "https://api." + name + ".example/v1", "protocol": "openai"} {
		if err := config.Set(config.UserFile(), "provider."+name+"."+k, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := authstore.Set("provider-"+name, key); err != nil {
		t.Fatal(err)
	}
}

func TestUsageScriptShowsAsItsProvidersAgentWithOnlyThatProvidersKey(t *testing.T) {
	sv, url, _ := sessionTest(t, nil)
	noProbes(sv)
	usageProvider(t, "kodo", "sk-kodo-key-1")
	usageProvider(t, "acme", "sk-acme-key-2")
	// Each script answers only when it holds its own provider's key and nothing of the other's.
	usageScript(t, "kodo.sh", `[ "$SMITHY_API_KEY" = sk-kodo-key-1 ] && [ "$SMITHY_PROVIDER" = kodo ] && [ "$SMITHY_BASE_URL" = https://api.kodo.example/v1 ] || exit 9
env | grep -q sk-acme && exit 8
echo '{"windows":[{"id":"five_hour","used":0.31,"resets_at":4102444800},{"id":"month","label":"Monthly credits","used":5,"limit":20}],"spend":{"today":1.5}}'`)
	usageScript(t, "acme.sh", `[ "$SMITHY_API_KEY" = sk-acme-key-2 ] || exit 9
echo '{"windows":[{"minutes":10080,"used":0.5}]}'`)
	got := limitsOf(t, url)
	k := got["api:kodo"]
	if k.Source != "script" || k.Error != "" || len(k.Windows) != 2 || k.SpendToday == nil || *k.SpendToday != 1.5 {
		t.Fatalf("kodo %+v", k)
	}
	if w := k.Windows[0]; w.ID != "five_hour" || w.Minutes != 300 || w.Utilization != 0.31 || w.ResetsAt != 4102444800 {
		t.Fatalf("five_hour %+v", w)
	}
	if w := k.Windows[1]; w.ID != "month" || w.Label != "Monthly credits" || w.Utilization != 0.25 {
		t.Fatalf("month %+v", w)
	}
	if a := got["api:acme"]; len(a.Windows) != 1 || a.Windows[0].ID != "seven_day" {
		t.Fatalf("acme %+v", a)
	}
}

func TestUsageScriptBindingAndAgentComeFromTheUsersSettings(t *testing.T) {
	sv, url, _ := sessionTest(t, nil)
	noProbes(sv)
	usageProvider(t, "kodo", "sk-kodo-key-1")
	usageScript(t, "plan.sh", `[ "$SMITHY_API_KEY" = sk-kodo-key-1 ] || exit 9
echo '{"windows":[{"id":"month","used":0.1}]}'`)
	usageScript(t, "free.sh", `[ -z "$SMITHY_API_KEY$SMITHY_PROVIDER" ] || exit 9
echo '{"windows":[{"id":"month","used":0.2}]}'`)
	usageScript(t, "lost.sh", `echo '{"windows":[{"id":"month","used":0.3}]}'`)
	for k, v := range map[string]string{"usage.plan.provider": "kodo", "usage.plan.agent": "opencode", "usage.lost.provider": "nowhere"} {
		if err := config.Set(config.UserFile(), k, v); err != nil {
			t.Fatal(err)
		}
	}
	got := limitsOf(t, url)
	if a := got["opencode"]; len(a.Windows) != 1 || a.Windows[0].Utilization != 0.1 || a.Script != "plan" {
		t.Fatalf("a script bound by usage.plan.provider, shown as usage.plan.agent: %+v", got)
	}
	if a := got["free"]; len(a.Windows) != 1 || a.Windows[0].Utilization != 0.2 {
		t.Fatalf("a script with no provider of its name runs with no key, as its own name: %+v", got)
	}
	if a := got["lost"]; len(a.Windows) != 0 || !strings.Contains(a.Error, "nowhere") {
		t.Fatalf("a script bound to a provider smithy does not know is not run: %+v", a)
	}
}

func TestUsageScriptFailureIsSaidWithoutTheKeyAndIsNotRunAtEveryRead(t *testing.T) {
	sv, url, _ := sessionTest(t, nil)
	noProbes(sv)
	var mu sync.Mutex
	var logged []string
	sv.log = func(s string) { mu.Lock(); logged = append(logged, s); mu.Unlock() }
	usageProvider(t, "kodo", "sk-kodo-key-1")
	count := filepath.Join(t.TempDir(), "runs")
	usageScript(t, "kodo.sh", `echo run >> `+count+`
echo "debug: asking with $SMITHY_API_KEY" >&2
echo "HTTP 401: key $SMITHY_API_KEY rejected" >&2
exit 1`)
	res := do(t, "GET", url+"/v1/usage/limits", "", auth)
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	k := limitsOf(t, url)["api:kodo"]
	if k.Error != "HTTP 401: key [key] rejected" || len(k.Windows) != 0 || k.Source != "script" {
		t.Fatalf("kodo %+v", k)
	}
	mu.Lock()
	all := strings.Join(logged, "\n")
	mu.Unlock()
	if strings.Contains(string(body), "sk-kodo") || strings.Contains(all, "sk-kodo") {
		t.Fatalf("the key left the daemon:\nbody %s\nlog %s", body, all)
	}
	if !strings.Contains(all, "usage script kodo: debug: asking with [key]") {
		t.Fatalf("the script's stderr is logged: %s", all)
	}
	if b, _ := os.ReadFile(count); strings.Count(string(b), "run") != 1 {
		t.Fatalf("two reads inside usage.interval ran the script %d times", strings.Count(string(b), "run"))
	}
}
