package daemon

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestSameVersion(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		a, b string
		ok   bool
	}{
		{"0.32.0", "0.32.0", true},
		{"v0.32.0", "0.32.0", true},
		{"0.32.0", "0.32.1", false},
		{"0.31.0", "0.32.0", false},
		{"dev", "0.32.0", true},
		{"0.32.0", "dev", true},
		{"", "0.32.0", true},
	} {
		if got := SameVersion(c.a, c.b); got != c.ok {
			t.Errorf("SameVersion(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func withVersion(v string) map[string]string {
	h := map[string]string{VersionHeader: v}
	for k, x := range auth {
		h[k] = x
	}
	return h
}

func TestDaemonRefusesAnotherClientVersion(t *testing.T) {
	t.Parallel()
	_, local, remote := newRemoteTest(t) // the daemon is 0.23.0
	for _, base := range []string{local.URL, remote.URL} {
		// hello stays open whatever the client's version, so it can read the daemon's.
		res := do(t, "GET", base+"/v1/hello", "", map[string]string{VersionHeader: "0.24.0"})
		var h map[string]any
		_ = json.NewDecoder(res.Body).Decode(&h)
		if res.StatusCode != 200 || h["version"] != "0.23.0" {
			t.Fatalf("%s hello: %d %v", base, res.StatusCode, h)
		}
	}
	for _, v := range []string{"0.24.0", "0.22.9"} {
		res := do(t, "GET", local.URL+"/v1/state", "", withVersion(v))
		var b map[string]string
		_ = json.NewDecoder(res.Body).Decode(&b)
		if res.StatusCode != 426 || b["client"] != v || b["daemon"] != "0.23.0" || b["error"] != "This app is v"+v+", the daemon is v0.23.0. Update to continue." {
			t.Fatalf("client %s: %d %v", v, res.StatusCode, b)
		}
	}
	// The same version (with or without its v), a dev client and a client that sends none pass.
	for _, h := range []map[string]string{withVersion("0.23.0"), withVersion("v0.23.0"), withVersion("dev"), auth} {
		if res := do(t, "GET", local.URL+"/v1/state", "", h); res.StatusCode != 200 {
			t.Fatalf("%v: %d", h, res.StatusCode)
		}
	}
}

func TestDevDaemonChecksNoVersion(t *testing.T) {
	t.Parallel()
	sv, local, _ := newRemoteTest(t)
	sv.Version = "dev"
	if res := do(t, "GET", local.URL+"/v1/state", "", withVersion("0.32.0")); res.StatusCode != 200 {
		t.Fatalf("a dev daemon refused a release client: %d", res.StatusCode)
	}
}

func TestUpdateEndpoint(t *testing.T) {
	t.Parallel()
	sv, local, remote := newRemoteTest(t)
	started := 0
	sv.StartUpdate = func() (string, error) { started++; return "/tmp/update.log", nil }
	older := withVersion("0.24.0") // a newer client updates its older daemon: not refused with 426
	older["Content-Type"] = "application/json"
	res := do(t, "POST", local.URL+"/v1/update", "{}", older)
	if res.StatusCode != 202 || started != 1 {
		t.Fatalf("update: %d, started %d", res.StatusCode, started)
	}
	cross := map[string]string{"Content-Type": "application/json", "Sec-Fetch-Site": "cross-site"}
	for k, v := range auth {
		cross[k] = v
	}
	if res := do(t, "POST", local.URL+"/v1/update", "{}", cross); res.StatusCode != 403 {
		t.Fatalf("a cross-site page may not update the daemon: %d", res.StatusCode)
	}
	if res := do(t, "POST", remote.URL+"/v1/update", "{}", map[string]string{"Content-Type": "application/json"}); res.StatusCode == 202 {
		t.Fatal("the remote listener updated the daemon")
	}
	sv.StartUpdate = func() (string, error) { return "", errors.New("boom") }
	if res := do(t, "POST", local.URL+"/v1/update", "{}", older); res.StatusCode != 500 {
		t.Fatalf("a failed start: %d", res.StatusCode)
	}
	sv.Version = "dev"
	if res := do(t, "POST", local.URL+"/v1/update", "{}", older); res.StatusCode != 409 {
		t.Fatalf("a dev daemon updates itself: %d", res.StatusCode)
	}
	if started != 1 {
		t.Fatalf("started %d", started)
	}
}
