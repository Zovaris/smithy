//go:build harness

package chat

import (
	"strconv"
	"testing"
)

func TestSendQueuesOrderAndCap(t *testing.T) {
	t.Parallel()
	q := sendQueues{}
	q.add("s", "b", false)
	q.add("s", "a", true)
	q.add("s", "c", false)
	for _, want := range []string{"a", "b", "c"} {
		if got := q.take("s"); got != want {
			t.Fatalf("take = %q, want %q", got, want)
		}
	}
	for i := range maxQueue {
		if !q.add("s", strconv.Itoa(i), false) {
			t.Fatalf("add %d refused", i)
		}
	}
	if q.add("s", "over", false) || len(q["s"]) != maxQueue {
		t.Fatalf("queue grew past %d: %d", maxQueue, len(q["s"]))
	}
}
