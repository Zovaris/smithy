package fsx

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteAtomic(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p := filepath.Join(dir, "a", "b.json")
	if err := WriteAtomic(p, []byte("x"), 0o640); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	fi, _ := os.Stat(p)
	if string(b) != "x" || fi.Mode().Perm() != 0o640 {
		t.Fatalf("got %q %v", b, fi.Mode())
	}
	if es, _ := os.ReadDir(filepath.Dir(p)); len(es) != 1 {
		t.Fatalf("temp file left: %v", es)
	}
	if !Exists(p) || Exists("") || IsDir(p) || !IsDir(dir) || Exists(filepath.Join(dir, "no")) {
		t.Fatal("Exists/IsDir wrong")
	}
}
