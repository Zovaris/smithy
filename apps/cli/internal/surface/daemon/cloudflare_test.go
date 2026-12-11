package daemon

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/net/remote"
	"github.com/Zovaris/smithy/apps/cli/internal/net/tunnel"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

// fakeCloudflared is a script that prints a quick tunnel URL and waits, as cloudflared does.
func fakeCloudflared(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script")
	}
	p := filepath.Join(t.TempDir(), "cloudflared")
	testkit.Exe(p, "#!/bin/sh\necho 'INF |  https://quick-test-1.trycloudflare.com  |' >&2\nexec sleep 60\n")
	return p
}

func TestCloudflareTunnelServesPairedDevicesOnly(t *testing.T) {
	t.Parallel()
	sv, local, _ := newRemoteTest(t)
	bin := fakeCloudflared(t)
	var target string
	sv.Cloudflared = func(ctx context.Context, tg string) (*tunnel.Tunnel, error) {
		target = tg
		return tunnel.Start(ctx, bin, tg, 5*time.Second)
	}
	t.Cleanup(func() { sv.StopTunnel() })
	tok, _ := pairDevice(t, sv, "phone", ScopeRW)
	if code, _ := status(t, do(t, "POST", local.URL+"/v1/remote/cloudflare", "{}", bearer(tok))); code != 403 {
		t.Fatalf("a paired device cannot open a tunnel: %d", code)
	}
	code, b := status(t, do(t, "POST", local.URL+"/v1/remote/cloudflare", "{}", bearer(testToken)))
	if code != 200 || !strings.Contains(b, "https://quick-test-1.trycloudflare.com") {
		t.Fatalf("%d %s", code, b)
	}
	if !strings.HasPrefix(target, "http://127.0.0.1:") || strings.HasSuffix(target, local.URL[len("http://127.0.0.1"):]) {
		t.Fatalf("cloudflared gets a listener of its own: %s", target)
	}
	if code, _ := status(t, do(t, "GET", target+"/v1/hello", "", nil)); code != 200 {
		t.Fatalf("hello is public: %d", code)
	}
	for _, h := range []map[string]string{bearer(testToken), nil, {LoginHeader: "me@example.com"}} {
		if code, _ := status(t, do(t, "GET", target+"/v1/state", "", h)); code != 401 {
			t.Fatalf("through the tunnel the daemon token and the login header get nothing: %v %d", h, code)
		}
	}
	if code, _ := status(t, do(t, "GET", target+"/v1/state", "", bearer(tok))); code != 200 {
		t.Fatalf("a paired device gets in: %d", code)
	}
	if code, b := status(t, do(t, "POST", target+"/v1/remote/cloudflare", "{}", bearer(tok))); code != 404 && code != 405 {
		t.Fatalf("the tunnel cannot be driven through itself: %d %s", code, b)
	}
	if code, b := status(t, do(t, "GET", local.URL+"/v1/remote/cloudflare", "", bearer(testToken))); code != 200 || !strings.Contains(b, `"on":true`) {
		t.Fatalf("%d %s", code, b)
	}
	if code, b := status(t, do(t, "DELETE", local.URL+"/v1/remote/cloudflare", "", bearer(testToken))); code != 200 || !strings.Contains(b, "true") {
		t.Fatalf("%d %s", code, b)
	}
	if _, err := http.Get(target + "/v1/hello"); err == nil {
		t.Fatal("off closes the tunnel's listener")
	}
	if code, b := status(t, do(t, "GET", local.URL+"/v1/remote/cloudflare", "", bearer(testToken))); code != 200 || !strings.Contains(b, `"on":false`) {
		t.Fatalf("%d %s", code, b)
	}
}

func TestCloudflareTunnelThatFailsLeavesNothing(t *testing.T) {
	t.Parallel()
	sv, local, _ := newRemoteTest(t)
	sv.Cloudflared = func(context.Context, string) (*tunnel.Tunnel, error) { return nil, errors.New("cloudflared not found") }
	if code, b := status(t, do(t, "POST", local.URL+"/v1/remote/cloudflare", "{}", bearer(testToken))); code != 502 || !strings.Contains(b, "not found") {
		t.Fatalf("%d %s", code, b)
	}
	if sv.cfStatus().On {
		t.Fatal("no tunnel")
	}
}

// cfEnv is remoteEnv with fake cloudflared steps; it records what ran.
func cfEnv(t *testing.T, found bool, fetchErr error, answers ...string) (*RemoteEnv, *strings.Builder, *[]string) {
	e, out, _ := remoteEnv(t, &fakeTS{}, answers...)
	var ran []string
	e.FindCF = func() (string, error) {
		if found {
			return "/usr/bin/cloudflared", nil
		}
		return "", tunnel.ErrNotFound
	}
	e.FetchCF = func(context.Context) (string, error) {
		ran = append(ran, "download")
		return "/home/me/.smithy/bin/cloudflared", fetchErr
	}
	e.CF = func(_ context.Context, _ *Info, method, bin string) (api.Tunnel, error) {
		ran = append(ran, method+" "+bin)
		return api.Tunnel{On: true, URL: "https://quick-test-1.trycloudflare.com"}, nil
	}
	e.Reach = func(context.Context, string) (remote.Hello, error) {
		return remote.Hello{Smithy: true, ID: "0123abcd"}, nil
	}
	return e, out, &ran
}

func TestRemoteOnCloudflareAsksDownloadsAndPrintsJoin(t *testing.T) {
	t.Parallel()
	e, out, ran := cfEnv(t, false, nil, "y", "y")
	if code := RemoteCmd([]string{"on", "--cloudflare"}, e); code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	o := out.String()
	for _, want := range []string{"for testing", "download cloudflared " + tunnel.Version, "sha256 pinned", "smithy join smithy://pair/ABCD-2345/0123abcd/box/https://quick-test-1.trycloudflare.com", "changes every time"} {
		if !strings.Contains(o, want) {
			t.Errorf("missing %q:\n%s", want, o)
		}
	}
	if strings.Join(*ran, "|") != "download|POST /home/me/.smithy/bin/cloudflared" {
		t.Fatalf("%v", *ran)
	}
}

func TestRemoteOnCloudflareUsesPathWithoutDownloadQuestion(t *testing.T) {
	t.Parallel()
	e, out, ran := cfEnv(t, true, nil, "y")
	if code := RemoteCmd([]string{"on", "--cloudflare"}, e); code != 0 || strings.Contains(out.String(), "download") {
		t.Fatalf("%d %s", code, out)
	}
	if strings.Join(*ran, "|") != "POST /usr/bin/cloudflared" {
		t.Fatalf("%v", *ran)
	}
}

func TestRemoteOnCloudflareNeedsConsent(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		answers []string
		ran     string
	}{
		{[]string{"n"}, ""},
		{[]string{"y", "n"}, ""},
	} {
		e, out, ran := cfEnv(t, false, nil, c.answers...)
		if code := RemoteCmd([]string{"on", "--cloudflare"}, e); code != 1 || strings.Join(*ran, "|") != c.ran {
			t.Fatalf("%v: %d %v %s", c.answers, code, *ran, out)
		}
	}
}

func TestRemoteOnCloudflareChecksumMismatchRefuses(t *testing.T) {
	t.Parallel()
	e, out, ran := cfEnv(t, false, errors.New("refusing cloudflared: sha256 x does not match the pinned y"), "y", "y")
	if code := RemoteCmd([]string{"on", "--cloudflare"}, e); code != 1 || !strings.Contains(out.String(), "does not match") {
		t.Fatalf("%d %s", code, out)
	}
	if strings.Join(*ran, "|") != "download" {
		t.Fatalf("nothing runs after a mismatch: %v", *ran)
	}
}

func TestRemoteCloudflareStatusAndOff(t *testing.T) {
	t.Parallel()
	e, out, ran := cfEnv(t, true, nil)
	if code := RemoteCmd([]string{"status", "--cloudflare"}, e); code != 0 || !strings.Contains(out.String(), "quick-test-1") {
		t.Fatalf("%d %s", code, out)
	}
	if code := RemoteCmd([]string{"off", "--cloudflare"}, e); code != 0 || !strings.Contains(out.String(), "stopped") {
		t.Fatalf("%d %s", code, out)
	}
	if strings.Join(*ran, "|") != "GET |DELETE " {
		t.Fatalf("%v", *ran)
	}
}

// tunnelTarget starts a tunnel with the fake cloudflared and returns the listener it forwards to.
func tunnelTarget(t *testing.T, sv *Server, local string) string {
	t.Helper()
	bin := fakeCloudflared(t)
	var target string
	sv.Cloudflared = func(ctx context.Context, tg string) (*tunnel.Tunnel, error) {
		target = tg
		return tunnel.Start(ctx, bin, tg, 5*time.Second)
	}
	t.Cleanup(func() { sv.StopTunnel() })
	if code, b := status(t, do(t, "POST", local+"/v1/remote/cloudflare", "{}", bearer(testToken))); code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	return target
}

func TestTunnelNeverOpensScheduleHooks(t *testing.T) {
	sv, u, _ := workflowTest(t)
	sv.Workflows.Store.SaveSchedule(workflow.Schedule{Name: "hook", Workflow: "askme", Webhook: true})
	sv.Workflows.Store.EnableSchedule("hook", time.Now())
	tok := sv.Workflows.Store.HookToken("hook")
	target := tunnelTarget(t, sv, u)
	if code, b := status(t, do(t, "POST", target+"/v1/hooks/schedules/hook", `{}`, map[string]string{"X-Smithy-Hook": tok})); code != 404 {
		t.Fatalf("a schedule hook is for this machine only, never through the tunnel: %d %s", code, b)
	}
}

func TestTunnelPairingLimitsAreKeyedByTheRealClient(t *testing.T) {
	t.Parallel()
	sv, local, _ := newRemoteTest(t)
	target := tunnelTarget(t, sv, local.URL)
	try := func(ip string) int {
		code, _ := status(t, do(t, "POST", target+"/v1/pair", `{"code":"WRNG-CODE","name":"x"}`, map[string]string{"CF-Connecting-IP": ip}))
		return code
	}
	for range PairMaxFails {
		try("203.0.113.7")
	}
	if code := try("203.0.113.7"); code != 429 {
		t.Fatalf("the attacker is locked: %d", code)
	}
	if code := try("198.51.100.9"); code == 429 {
		t.Fatal("another client through the tunnel is not locked by one attacker")
	}
}
