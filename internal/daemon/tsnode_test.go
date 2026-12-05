package daemon

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// nodeTest serves sv.Handler() the way the embedded node does, with whois answering who.
func nodeTest(t *testing.T, who string, tagged bool) (*Server, string) {
	t.Helper()
	sv, _, _ := newRemoteTest(t)
	whois := func(context.Context, string) (string, bool, error) {
		if who == "" && !tagged {
			return "", false, errors.New("unknown peer")
		}
		return who, tagged, nil
	}
	hs := httptest.NewServer(nodeHandler(sv.Handler(), func() []string { return []string{"smithy-box.tail1.ts.net", "smithy.headscale.example"} }, whois))
	t.Cleanup(hs.Close)
	return sv, hs.URL
}

func nodeGet(t *testing.T, url, host string, hdr map[string]string) int {
	t.Helper()
	r, _ := http.NewRequest("GET", url, nil)
	r.Host = host
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

func TestNodeIdentityComesFromWhoIsNotHeaders(t *testing.T) {
	t.Parallel()
	_, u := nodeTest(t, "me@example.com", false)
	if c := nodeGet(t, u+"/v1/state", "smithy-box.tail1.ts.net", nil); c != 200 {
		t.Fatalf("a peer WhoIs says is an allowed login gets in: %d", c)
	}
	_, u = nodeTest(t, "eve@example.com", false)
	if c := nodeGet(t, u+"/v1/state", "smithy-box.tail1.ts.net", map[string]string{LoginHeader: "me@example.com", "X-Forwarded-For": servePeerIP}); c != 401 {
		t.Fatalf("a peer cannot claim an allowed login with a header: %d", c)
	}
	_, u = nodeTest(t, "me@example.com", true)
	if c := nodeGet(t, u+"/v1/state", "smithy-box.tail1.ts.net", map[string]string{LoginHeader: "me@example.com"}); c != 401 {
		t.Fatalf("a tagged peer has no login: %d", c)
	}
	_, u = nodeTest(t, "", false)
	if c := nodeGet(t, u+"/v1/state", "smithy-box.tail1.ts.net", nil); c != 401 {
		t.Fatalf("an unknown peer gets nothing: %d", c)
	}
}

func TestNodeServesOnlyItsNamesAndRefusesTheDaemonToken(t *testing.T) {
	t.Parallel()
	_, u := nodeTest(t, "eve@example.com", false)
	for _, h := range []string{"127.0.0.1", "localhost:7999", "[::1]", "evil.example", "other.tail1.ts.net"} {
		if c := nodeGet(t, u+"/v1/state", h, auth); c != http.StatusMisdirectedRequest {
			t.Errorf("Host %s is not the node's name: %d", h, c)
		}
	}
	if c := nodeGet(t, u+"/v1/state", "smithy-box.tail1.ts.net", auth); c != 401 {
		t.Fatalf("the daemon token is for this machine only: %d", c)
	}
	if c := nodeGet(t, u+"/v1/remote/tailnet", "smithy-box.tail1.ts.net", nil); c == 200 {
		t.Fatalf("no peer controls the node")
	}
}

func TestNodePairedDeviceOnAnyTailnetName(t *testing.T) {
	t.Parallel()
	sv, u := nodeTest(t, "eve@example.com", false)
	tok, _ := pairDevice(t, sv, "phone", ScopeRW)
	if c := nodeGet(t, u+"/v1/state", "smithy.headscale.example", bearer(tok)); c != 200 {
		t.Fatalf("a paired device works on a Headscale name too: %d", c)
	}
	if c := nodeGet(t, u+"/", "smithy.headscale.example", nil); c != 200 {
		t.Fatalf("the web shell is served over the node: %d", c)
	}
}

func TestTailnetAPIIsLocalOnlyAndOffByDefault(t *testing.T) {
	t.Parallel()
	_, local, _ := newRemoteTest(t)
	if code, body := status(t, do(t, "GET", local.URL+"/v1/remote/tailnet", "", auth)); code != 200 || !strings.Contains(body, `"off"`) {
		t.Fatalf("%d %s", code, body)
	}
	if code, _ := status(t, do(t, "GET", local.URL+"/v1/remote/tailnet", "", map[string]string{LoginHeader: "me@example.com"})); code != 403 {
		t.Fatalf("an allowed login cannot start a node: %d", code)
	}
}
