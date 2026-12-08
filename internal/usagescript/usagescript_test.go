package usagescript

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestParseReadsSharesAmountsAndResets(t *testing.T) {
	t.Parallel()
	r, err := Parse([]byte(`{"windows":[
		{"id":"five_hour","used":0.31,"resets_at":1796680460},
		{"minutes":10080,"used":12,"limit":48,"resets_at":"2026-12-11T21:53:01Z"},
		{"label":"Monthly credits","id":"month","used":3.5,"limit":20},
		{"label":"Requests","minutes":90,"used":1}
	],"spend":{"today":1.25}}`))
	if err != nil || len(r.Windows) != 4 {
		t.Fatalf("%+v %v", r, err)
	}
	want := []Window{
		{ID: "five_hour", Minutes: 300, Used: 0.31, ResetsAt: 1796680460},
		{ID: "seven_day", Minutes: 10080, Used: 0.25, ResetsAt: time.Date(2026, 12, 11, 21, 53, 1, 0, time.UTC).Unix()},
		{ID: "month", Label: "Monthly credits", Used: 0.175},
		{ID: "90m", Label: "Requests", Minutes: 90, Used: 1},
	}
	for i, w := range want {
		if r.Windows[i] != w {
			t.Errorf("window %d = %+v, want %+v", i, r.Windows[i], w)
		}
	}
	if r.SpendToday == nil || *r.SpendToday != 1.25 {
		t.Fatalf("spend %v", r.SpendToday)
	}
}

func TestParseRefusesWhatItCannotShowAsANumber(t *testing.T) {
	t.Parallel()
	for name, in := range map[string]string{
		"not json":           `usage: 31%`,
		"share over one":     `{"windows":[{"id":"five_hour","used":31}]}`,
		"negative":           `{"windows":[{"id":"five_hour","used":-0.1}]}`,
		"no used":            `{"windows":[{"id":"five_hour"}]}`,
		"no id or minutes":   `{"windows":[{"used":0.2}]}`,
		"bad id":             `{"windows":[{"id":"<b>","used":0.2}]}`,
		"bad reset":          `{"windows":[{"id":"month","used":0.2,"resets_at":"soon"}]}`,
		"too many":           `{"windows":[` + strings.Repeat(`{"id":"month","used":0.2},`, 12) + `{"id":"month","used":0.2}]}`,
		"negative spend":     `{"windows":[],"spend":{"today":-1}}`,
		"nothing to show":    `{}`,
		"zero limit, amount": `{"windows":[{"id":"month","used":3,"limit":0}]}`,
	} {
		if r, err := Parse([]byte(in)); err == nil {
			t.Errorf("%s: accepted as %+v", name, r)
		}
	}
	if r, err := Parse([]byte(`{"spend":{"today":0}}`)); err != nil || len(r.Windows) != 0 || *r.SpendToday != 0 {
		t.Fatalf("spend alone is a report: %+v %v", r, err)
	}
	if r, err := Parse([]byte(`{"windows":[{"id":"five_hour","used":7,"limit":5}]}`)); err != nil || r.Windows[0].Used != 1 {
		t.Fatalf("over the limit is full, not more: %+v %v", r, err)
	}
}

func write(t *testing.T, dir, name, body string, mode os.FileMode) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestListNamesEachScriptAndHowItRuns(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, "kodo.sh", "", 0o644)
	write(t, dir, "acme.py", "", 0o644)
	write(t, dir, "openkodo.codexbar.js", "", 0o644)
	write(t, dir, "tool", "", 0o755)
	write(t, dir, "notes.txt", "", 0o644)
	write(t, dir, "plain", "", 0o644)
	write(t, dir, ".hidden.sh", "", 0o644)
	write(t, dir, "Bad Name.sh", "", 0o644)
	if err := os.Mkdir(filepath.Join(dir, "dir.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	look := func(bin string) (string, error) { return "/bin/" + bin, nil }
	ss := List(dir, look, "/cache/adapter.mjs")
	got := map[string]string{}
	for _, s := range ss {
		got[s.Name] = strings.Join(s.Argv, " ")
	}
	want := map[string]string{
		"kodo":     "/bin/sh " + filepath.Join(dir, "kodo.sh"),
		"acme":     "/bin/python3 " + filepath.Join(dir, "acme.py"),
		"openkodo": "/bin/node /cache/adapter.mjs " + filepath.Join(dir, "openkodo.codexbar.js"),
		"tool":     filepath.Join(dir, "tool"),
	}
	if len(got) != len(want) {
		t.Fatalf("scripts %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s runs %q, want %q", k, got[k], v)
		}
	}
}

func TestRunPassesOnlyTheBoundKeyAndNeverShowsIt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	t.Setenv("OTHER_PROVIDER_KEY", "sk-other-secret")
	dir := t.TempDir()
	// The script proves what it was given, then fails loudly with the key in its error text.
	p := write(t, dir, "kodo.sh", `echo "provider=$SMITHY_PROVIDER base=$SMITHY_BASE_URL argv=$*" >&2
echo "leak: $SMITHY_API_KEY" >&2
echo "{\"windows\":[{\"id\":\"five_hour\",\"used\":0.5,\"label\":\"$SMITHY_API_KEY\"}]}"
`, 0o644)
	var logged []string
	r, err := Run(context.Background(), Script{Name: "kodo", Argv: []string{"/bin/sh", p}},
		Bind{Provider: "kodo", BaseURL: "https://api.kodo.example/v1", Key: "sk-kodo-secret-123"}, 5*time.Second, func(s string) { logged = append(logged, s) })
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(logged, "\n")
	if !strings.Contains(all, "provider=kodo base=https://api.kodo.example/v1 argv=") || strings.Contains(all, "argv=sk-") {
		t.Fatalf("the script's env: %s", all)
	}
	if strings.Contains(all, "sk-kodo-secret-123") || !strings.Contains(all, "leak: [key]") {
		t.Fatalf("the key reached the log: %s", all)
	}
	if r.Windows[0].Label != "[key]" {
		t.Fatalf("the key reached the report: %+v", r.Windows[0])
	}

	// A failing script's error carries its last stderr line, with the key struck out.
	bad := write(t, dir, "bad.sh", `echo "HTTP 401 for $SMITHY_API_KEY" >&2; exit 3`, 0o644)
	_, err = Run(context.Background(), Script{Name: "bad", Argv: []string{"/bin/sh", bad}}, Bind{Provider: "kodo", Key: "sk-kodo-secret-123"}, 5*time.Second, nil)
	if err == nil || strings.Contains(err.Error(), "sk-kodo") || !strings.Contains(err.Error(), "HTTP 401 for [key]") {
		t.Fatalf("err %v", err)
	}
}

func TestRunWithoutABindingGivesNoKey(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	t.Setenv("SMITHY_API_KEY", "sk-from-the-daemons-own-env")
	t.Setenv("SMITHY_PROVIDER", "other")
	dir := t.TempDir()
	p := write(t, dir, "free.sh", `[ -z "$SMITHY_API_KEY$SMITHY_PROVIDER$SMITHY_BASE_URL" ] || { echo "got a key" >&2; exit 1; }
echo '{"windows":[{"id":"month","used":0.1}]}'`, 0o644)
	if _, err := Run(context.Background(), Script{Name: "free", Argv: []string{"/bin/sh", p}}, Bind{}, 5*time.Second, nil); err != nil {
		t.Fatalf("an unbound script must get no key, not even one in the daemon's env: %v", err)
	}
}

func TestRunStopsAScriptAtItsTimeoutAndCapsItsOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	dir := t.TempDir()
	slow := write(t, dir, "slow.sh", `sleep 30`, 0o644)
	start := time.Now()
	_, err := Run(context.Background(), Script{Name: "slow", Argv: []string{"/bin/sh", slow}}, Bind{}, 300*time.Millisecond, nil)
	if err == nil || !strings.Contains(err.Error(), "timed out") || time.Since(start) > 5*time.Second {
		t.Fatalf("err %v after %s", err, time.Since(start))
	}
	big := write(t, dir, "big.sh", `head -c 400000 /dev/zero | tr '\0' 'x'`, 0o644)
	if _, err := Run(context.Background(), Script{Name: "big", Argv: []string{"/bin/sh", big}}, Bind{}, 5*time.Second, nil); err == nil || !strings.Contains(err.Error(), "too much output") {
		t.Fatalf("err %v", err)
	}
}
