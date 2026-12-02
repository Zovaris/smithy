//go:build harness

package chat

import (
	"testing"
)

func TestNewSessionWhileScrolledUpDoesNotPanic(t *testing.T) {
	t.Parallel()
	m := newChatTest(60)
	_ = screen(m)
	m = chatStep(m, ckey("pgup"))
	_ = screen(m)
	if m.offset == 0 {
		t.Fatal("pgup did not scroll")
	}
	m = typeIn(m, "/new")
	m = chatStep(m, ckey("enter"))
	_ = screen(m)
}
