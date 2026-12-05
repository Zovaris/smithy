package api

import (
	"context"
	"testing"
)

func TestScopedAddsTheProjectDir(t *testing.T) {
	ctx := context.Background()
	if got := scoped(ctx, "/v1/stats"); got != "/v1/stats" {
		t.Errorf("no project: %q", got)
	}
	ctx = InProject(ctx, "/w/a b")
	if got := scoped(ctx, "/v1/stats"); got != "/v1/stats?dir=%2Fw%2Fa+b" {
		t.Errorf("project: %q", got)
	}
	if got := scoped(ctx, "/v1/usage?session="); got != "/v1/usage?session=&dir=%2Fw%2Fa+b" {
		t.Errorf("with a query: %q", got)
	}
}
