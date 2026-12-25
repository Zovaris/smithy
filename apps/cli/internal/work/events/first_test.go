package events

import (
	"os"
	"testing"
	"time"
)

func TestFirstIsTheOldestEventKept(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	if at := First(); !at.IsZero() {
		t.Errorf("an empty log: %v", at)
	}
	write := func(file, s string) {
		if err := os.WriteFile(file, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(File(), "not json\n{\"t\":\"2026-03-02T10:00:00Z\",\"kind\":\"x\"}\n{\"t\":\"2026-03-03T10:00:00Z\",\"kind\":\"x\"}\n")
	if at := First(); !at.Equal(time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("the first line that is an event: %v", at)
	}
	write(File()+".1", "{\"t\":\"2026-02-01T10:00:00Z\",\"kind\":\"x\"}\n")
	if at := First(); !at.Equal(time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("the rotated file is older: %v", at)
	}
}
