package text

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestZoneName(t *testing.T) {
	was := localtime
	t.Cleanup(func() { localtime = was })
	at := time.Now().In(time.FixedZone("COT", -5*3600))
	t.Setenv("TZ", "America/Bogota")
	if z := ZoneName(at); z != "America/Bogota" {
		t.Errorf("TZ names it: %q", z)
	}
	t.Setenv("TZ", "")
	dir := t.TempDir()
	zone := filepath.Join(dir, "zoneinfo", "America", "Lima")
	if err := os.MkdirAll(filepath.Dir(zone), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(zone, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	localtime = filepath.Join(dir, "localtime")
	if z := ZoneName(at); z != "COT" {
		t.Errorf("nothing says it, so the short name: %q", z)
	}
	if err := os.Symlink(zone, localtime); err != nil {
		t.Skip(err)
	}
	if z := ZoneName(at); z != "America/Lima" {
		t.Errorf("the link names it: %q", z)
	}
}
