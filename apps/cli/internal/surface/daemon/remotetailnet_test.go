package daemon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// fakeNode plays the daemon's node API: each GET returns the next state.
type fakeNode struct {
	started *api.TailnetStart
	states  []api.TailnetStatus
	deleted bool
}

func (f *fakeNode) call(_ context.Context, _ *Info, method string, o *api.TailnetStart) (api.TailnetStatus, error) {
	switch method {
	case "POST":
		f.started = o
	case "DELETE":
		f.deleted = true
		return api.TailnetStatus{State: "off"}, nil
	}
	st := f.states[0]
	if len(f.states) > 1 {
		f.states = f.states[1:]
	}
	return st, nil
}

func TestRemoteOnTailnetLogsInAndPrintsJoin(t *testing.T) {
	t.Parallel()
	fn := &fakeNode{states: []api.TailnetStatus{
		{State: "starting"},
		{State: "NeedsLogin", AuthURL: "https://login.tailscale.com/a/xyz"},
		{State: "Running", DNSName: "smithy-box.tail1.ts.net", Login: "me@example.com"},
		{State: "Running", DNSName: "smithy-box.tail1.ts.net", Login: "me@example.com", Serving: true},
	}}
	e, out, cfg := remoteEnv(t, &fakeTS{}, "y", "y")
	e.Node, e.Poll = fn.call, 1
	if code := RemoteCmd([]string{"on", "--tailnet", "--tag", "tag:server", "--ephemeral", "--control-url", "https://hs.example"}, e); code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	o := out.String()
	if strings.Count(o, "https://login.tailscale.com/a/xyz") != 1 {
		t.Fatalf("the login URL once:\n%s", o)
	}
	if !strings.Contains(o, "smithy join ") || cfg["daemon.allow"] != "me@example.com" {
		t.Fatalf("join string and allow offer:\n%s %v", o, cfg)
	}
	if cfg["remote.tailnet"] != "on" || cfg["remote.tailnet_tags"] != "tag:server" || cfg["remote.tailnet_ephemeral"] != "true" || cfg["remote.tailnet_control_url"] != "https://hs.example" {
		t.Fatalf("settings saved for restarts: %v", cfg)
	}
	if fn.started == nil || fn.started.Name != "smithy-box" || fn.started.AuthKey != "" {
		t.Fatalf("%+v", fn.started)
	}
}

func TestRemoteOnTailnetAuthKeyFileIsSentNotSaved(t *testing.T) {
	t.Parallel()
	kf := filepath.Join(t.TempDir(), "key")
	os.WriteFile(kf, []byte("tskey-auth-secret\n"), 0o600)
	fn := &fakeNode{states: []api.TailnetStatus{{State: "Running", DNSName: "n.tail1.ts.net", Tagged: true, Serving: true}}}
	e, out, cfg := remoteEnv(t, &fakeTS{}, "y")
	e.Node = fn.call
	if code := RemoteCmd([]string{"on", "--tailnet", "--auth-key-file", kf, "--name", "vps"}, e); code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	if fn.started.AuthKey != "tskey-auth-secret" || fn.started.Name != "vps" {
		t.Fatalf("%+v", fn.started)
	}
	for k, v := range cfg {
		if strings.Contains(v, "tskey") {
			t.Fatalf("the key is never saved: %s", k)
		}
	}
	if strings.Contains(out.String(), "tskey") || strings.Contains(out.String(), "daemon.allow") {
		t.Fatalf("no key printed, no allow offer for a tagged node:\n%s", out)
	}
}

func TestRemoteOnTailnetDeclinedOrFailed(t *testing.T) {
	t.Parallel()
	e, out, cfg := remoteEnv(t, &fakeTS{})
	e.Node = (&fakeNode{}).call
	if code := RemoteCmd([]string{"on", "--tailnet"}, e); code != 1 || cfg["remote.tailnet"] != "" {
		t.Fatalf("no join without a yes: %d %s %v", code, out, cfg)
	}
	fn := &fakeNode{states: []api.TailnetStatus{{State: "failed", Error: "tsnet: you must enable HTTPS"}}}
	e, out, _ = remoteEnv(t, &fakeTS{}, "y")
	e.Node = fn.call
	if code := RemoteCmd([]string{"on", "--tailnet"}, e); code != 1 || !strings.Contains(out.String(), "enable HTTPS") {
		t.Fatalf("%d %s", code, out)
	}
	if code := RemoteCmd([]string{"on", "--tag", "tag:x"}, e); code != 2 {
		t.Fatalf("node flags need --tailnet: %d", code)
	}
}

func TestRemoteOffTailnetStopsNode(t *testing.T) {
	t.Parallel()
	fn := &fakeNode{}
	e, out, cfg := remoteEnv(t, &fakeTS{}, "y")
	cfg["remote.tailnet"] = "on"
	e.Node = fn.call
	if code := RemoteCmd([]string{"off", "--tailnet"}, e); code != 0 || !fn.deleted || cfg["remote.tailnet"] != "off" {
		t.Fatalf("%d %s %v", code, out, cfg)
	}
}

func TestRemoteOnTailnetRefusesPlainControlURLAndBadTags(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"--control-url", "http://hs.example"}, {"--tag", "server"}} {
		e, out, cfg := remoteEnv(t, &fakeTS{}, "y")
		e.Node = (&fakeNode{}).call
		if code := RemoteCmd(append([]string{"on", "--tailnet"}, args...), e); code != 1 || cfg["remote.tailnet"] != "" {
			t.Errorf("%v: %d %s", args, code, out)
		}
	}
}
