package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/net/remote"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func TestHelloCarriesTheDaemonID(t *testing.T) {
	t.Parallel()
	sv, local, _ := newRemoteTest(t)
	sv.ID = "0123abcd"
	var h remote.Hello
	json.NewDecoder(do(t, "GET", local.URL+"/v1/hello", "", nil).Body).Decode(&h)
	if h.ID != "0123abcd" || !h.Smithy {
		t.Fatalf("%+v", h)
	}
}

func TestLoadIDIsStable(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "daemon.id")
	a, err := LoadID(p)
	if err != nil || len(a) != 16 {
		t.Fatalf("%q %v", a, err)
	}
	b, _ := LoadID(p)
	if a != b {
		t.Fatalf("the id survives restarts: %q %q", a, b)
	}
}

func TestAllowFollowsConfigWithoutRestart(t *testing.T) {
	t.Parallel()
	sv, local, _ := newRemoteTest(t)
	allow := []string{}
	sv.AllowFrom = func() []string { return allow }
	who := map[string]string{LoginHeader: "me@example.com"}
	res := do(t, "GET", local.URL+"/v1/state", "", who)
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 401 || !strings.Contains(string(body), "daemon.allow") {
		t.Fatalf("a login not allowed is told why: %d %s", res.StatusCode, body)
	}
	allow = []string{"me@example.com"}
	if res := do(t, "GET", local.URL+"/v1/state", "", who); res.StatusCode != 200 {
		t.Fatalf("an allow set after start applies: %d", res.StatusCode)
	}
}

// fakeTS answers the tailscale CLI from a script: the args joined by spaces to (stdout, error).
type fakeTS struct {
	answers map[string]string
	fail    map[string]error
	ran     []string
}

func (f *fakeTS) run(_ context.Context, args ...string) ([]byte, error) {
	k := strings.Join(args, " ")
	f.ran = append(f.ran, k)
	if err := f.fail[k]; err != nil {
		return nil, err
	}
	return []byte(f.answers[k]), nil
}

const tsRunning = `{"BackendState":"Running","Self":{"HostName":"box","DNSName":"box.tail1.ts.net.","UserID":7,"TailscaleIPs":["100.64.0.9"]},"User":{"7":{"LoginName":"me@example.com"}}}`

func remoteEnv(t *testing.T, ts *fakeTS, answers ...string) (*RemoteEnv, *strings.Builder, map[string]string) {
	t.Helper()
	var out strings.Builder
	cfg := map[string]string{}
	asked := 0
	e := &RemoteEnv{
		Out: &out, Err: &out, Tailscale: ts.run, Host: "box",
		Ask: func(q string) bool {
			out.WriteString("? " + q + "\n")
			a := len(answers) > asked && answers[asked] == "y"
			asked++
			return a
		},
		Running: func() *Info { return &Info{Addr: "127.0.0.1:7999", PID: 1} },
		Start:   func() (*Info, error) { return nil, errors.New("a test never starts a daemon") },
		Code: func(context.Context, *Info) (api.PairCode, error) {
			return api.PairCode{Code: "ABCD-2345", Expires: time.Now().Add(5 * time.Minute)}, nil
		},
		ID:   func() string { return "0123abcd" },
		Get:  func(k string) string { return cfg[k] },
		Set:  func(k, v string) error { cfg[k] = v; return nil },
		NoQR: true,
	}
	return e, &out, cfg
}

func TestRemoteOnServesAllowsAndPrintsJoin(t *testing.T) {
	t.Parallel()
	ts := &fakeTS{answers: map[string]string{"status --json": tsRunning, "serve status --json": `{}`}}
	e, out, cfg := remoteEnv(t, ts, "y", "y")
	if code := RemoteCmd([]string{"on"}, e); code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	o := out.String()
	if !strings.Contains(o, "tailscale serve --bg 7999") || !ranCmd(ts.ran, "serve --bg 7999") {
		t.Fatalf("asks with the exact command, then runs it: %v\n%s", ts.ran, o)
	}
	if cfg["daemon.allow"] != "me@example.com" {
		t.Fatalf("own login offered for daemon.allow: %v", cfg)
	}
	i := strings.Index(o, "smithy join smithy://pair/")
	if i < 0 {
		t.Fatalf("prints the join string: %s", o)
	}
	line := strings.Fields(o[i:])[2]
	inv, err := remote.ParseInvite(line, "")
	if err != nil || inv.Routes[0] != "https://box.tail1.ts.net" || inv.Code != "ABCD-2345" || inv.ID != "0123abcd" || inv.Name != "box" {
		t.Fatalf("%+v %v", inv, err)
	}
}

func ranCmd(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func TestRemoteOnAsksBeforeTouchingTailscale(t *testing.T) {
	t.Parallel()
	ts := &fakeTS{answers: map[string]string{"status --json": tsRunning, "serve status --json": `{}`}}
	e, out, cfg := remoteEnv(t, ts, "n", "n")
	if code := RemoteCmd([]string{"on"}, e); code != 1 {
		t.Fatalf("no serve, no remote: %d %s", code, out)
	}
	if ranCmd(ts.ran, "serve --bg 7999") || cfg["daemon.allow"] != "" {
		t.Fatalf("a no changes nothing: %v %v", ts.ran, cfg)
	}
	if !strings.Contains(out.String(), "tailscale serve --bg 7999") {
		t.Fatalf("says the command to run by hand: %s", out)
	}
}

func TestRemoteOnAlreadyServedSkipsTheQuestion(t *testing.T) {
	t.Parallel()
	served := `{"Web":{"box.tail1.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:7999"}}}}}`
	ts := &fakeTS{answers: map[string]string{"status --json": tsRunning, "serve status --json": served}}
	e, out, cfg := remoteEnv(t, ts)
	cfg["daemon.allow"] = "me@example.com"
	if code := RemoteCmd([]string{"on"}, e); code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	if strings.Contains(out.String(), "? ") {
		t.Fatalf("nothing to ask: %s", out)
	}
}

func TestRemoteOnTailscaleProblems(t *testing.T) {
	t.Parallel()
	for name, ts := range map[string]*fakeTS{
		"not logged in": {answers: map[string]string{"status --json": `{"BackendState":"NeedsLogin"}`}},
		"not found":     {fail: map[string]error{"status --json": errors.New("tailscale not found: install it from https://tailscale.com/download")}},
	} {
		e, out, _ := remoteEnv(t, ts)
		if code := RemoteCmd([]string{"on"}, e); code != 1 || !strings.Contains(out.String(), name) {
			t.Errorf("%s: %d %s", name, code, out)
		}
	}
}

func TestRemoteOnOtherTransportsNotYet(t *testing.T) {
	t.Parallel()
	for _, f := range []string{"--ssh"} {
		e, out, _ := remoteEnv(t, &fakeTS{})
		if code := RemoteCmd([]string{"on", f}, e); code != 2 || !strings.Contains(out.String(), "not available yet") {
			t.Errorf("%s: %d %s", f, code, out)
		}
	}
}

func TestRemoteOffAsksThenStopsServe(t *testing.T) {
	t.Parallel()
	served := `{"Web":{"box.tail1.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:7999"}}}}}`
	ts := &fakeTS{answers: map[string]string{"status --json": tsRunning, "serve status --json": served}}
	e, out, _ := remoteEnv(t, ts, "y")
	if code := RemoteCmd([]string{"off"}, e); code != 0 || !ranCmd(ts.ran, "serve --https=443 off") {
		t.Fatalf("%d %v %s", code, ts.ran, out)
	}
}

func TestRemoteStatus(t *testing.T) {
	t.Parallel()
	ts := &fakeTS{answers: map[string]string{"status --json": tsRunning, "serve status --json": `{}`}}
	e, out, _ := remoteEnv(t, ts)
	if code := RemoteCmd([]string{"status"}, e); code != 0 || !strings.Contains(out.String(), "not served") {
		t.Fatalf("%d %s", code, out)
	}
}
