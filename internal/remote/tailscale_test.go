package remote

import (
	"strings"
	"testing"
)

const tsSelf = `{"BackendState":"Running","Self":{"HostName":"box","DNSName":"box.tail1.ts.net.","UserID":7,"TailscaleIPs":["100.64.0.9","fd7a::9"]},
"User":{"7":{"LoginName":"me@example.com"}},"Peer":{}}`

func TestParseStatusSelf(t *testing.T) {
	t.Parallel()
	st, err := ParseStatus([]byte(tsSelf))
	if err != nil {
		t.Fatal(err)
	}
	if st.State != "Running" || st.SelfDNS != "box.tail1.ts.net" || st.SelfLogin != "me@example.com" || st.SelfIP != "100.64.0.9" || st.SelfHost != "box" {
		t.Fatalf("%+v", st)
	}
	if st.Problem() != "" {
		t.Fatalf("running has no problem: %q", st.Problem())
	}
}

func TestStatusProblemNamesTheFix(t *testing.T) {
	t.Parallel()
	for state, want := range map[string]string{
		"NeedsLogin":       "tailscale up",
		"Stopped":          "stopped",
		"NeedsMachineAuth": "admin console",
		"Starting":         "starting",
	} {
		st, err := ParseStatus([]byte(`{"BackendState":"` + state + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		if p := st.Problem(); !strings.Contains(p, want) {
			t.Errorf("%s: %q lacks %q", state, p, want)
		}
	}
	if _, err := ParseTailscale([]byte(`{"BackendState":"NeedsLogin","Peer":{}}`)); err == nil || !strings.Contains(err.Error(), "not logged in") {
		t.Fatalf("logged out is not 'no peers': %v", err)
	}
}

func TestTailscaleBin(t *testing.T) {
	t.Parallel()
	none := func(string) (string, error) { return "", errNotFound }
	mac := "/Applications/Tailscale.app/Contents/MacOS/Tailscale"
	has := func(p string) bool { return p == mac }
	if p, err := TailscaleBin("/opt/ts", "darwin", none, has); err != nil || p != "/opt/ts" {
		t.Fatalf("SMITHY_TAILSCALE wins: %q %v", p, err)
	}
	if p, err := TailscaleBin("", "darwin", func(string) (string, error) { return "/usr/bin/tailscale", nil }, has); err != nil || p != "/usr/bin/tailscale" {
		t.Fatalf("PATH next: %q %v", p, err)
	}
	if p, err := TailscaleBin("", "darwin", none, has); err != nil || p != mac {
		t.Fatalf("the macOS app outside PATH: %q %v", p, err)
	}
	_, err := TailscaleBin("", "linux", none, has)
	if err == nil || !strings.Contains(err.Error(), "tailscale.com/download") || !strings.Contains(err.Error(), "SMITHY_TAILSCALE") {
		t.Fatalf("missing says how to install: %v", err)
	}
}

func TestServesPort(t *testing.T) {
	t.Parallel()
	on := `{"TCP":{"443":{"HTTPS":true}},"Web":{"box.tail1.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:7477"}}}}}`
	if !ServesPort([]byte(on), 7477) {
		t.Fatal("serve proxies 7477")
	}
	if ServesPort([]byte(on), 7480) || ServesPort([]byte(`{}`), 7477) || ServesPort([]byte(`nope`), 7477) {
		t.Fatal("another port, nothing served or bad json is not serving")
	}
	if !ServesPort([]byte(`{"Web":{"b:443":{"Handlers":{"/":{"Proxy":"localhost:7477"}}}}}`), 7477) {
		t.Fatal("host:port without a scheme")
	}
}
