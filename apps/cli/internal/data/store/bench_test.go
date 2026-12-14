package store

import (
	"path/filepath"
	"testing"
)

// BenchmarkAppend is one event appended through Store.Append, the daemon's write path.
func BenchmarkAppend(b *testing.B) {
	st, err := Open(filepath.Join(b.TempDir(), "bench.db"))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { st.Close() })
	data := []byte(`{"role":"agent","text":"some streamed reply text, about thirty-odd bytes "}`)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := st.Append(Event{Kind: "session.message", Session: "load00000", Data: data}); err != nil {
			b.Fatal(err)
		}
	}
}
