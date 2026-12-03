//go:build harness

package api

import "testing"

func TestClientBoundsRequests(t *testing.T) {
	t.Parallel()
	c := &Client{}
	if c.HTTPClient().Timeout != DefaultTimeout {
		t.Fatalf("request timeout = %v", c.HTTPClient().Timeout)
	}
}
