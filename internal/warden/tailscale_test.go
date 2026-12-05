package warden

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestTailscaleDoctor(t *testing.T) {
	running := `{"BackendState":"Running","Self":{"DNSName":"box.tail1.ts.net."}}`
	served := `{"Web":{"box.tail1.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:7477"}}}}}`
	for name, c := range map[string]struct {
		status, serve string
		err           error
		want          string
		failed        bool
	}{
		"missing":    {err: errors.New("tailscale not found: install it from https://tailscale.com/download"), want: "warn  tailscale: tailscale not found"},
		"logged out": {status: `{"BackendState":"NeedsLogin"}`, want: "not logged in"},
		"not served": {status: running, serve: `{}`, want: "does not serve this daemon"},
		"served":     {status: running, serve: served, want: "ok    tailscale: https://box.tail1.ts.net serves this daemon"},
	} {
		run := func(_ context.Context, args ...string) ([]byte, error) {
			if c.err != nil {
				return nil, c.err
			}
			if args[0] == "status" {
				return []byte(c.status), nil
			}
			return []byte(c.serve), nil
		}
		r := &report{}
		o, _, _ := capture(t, func() int { tailscaleDoctor(r, run, 7477); return 0 })
		if !strings.Contains(o, c.want) || r.failed != c.failed {
			t.Errorf("%s: %q", name, o)
		}
	}
}
