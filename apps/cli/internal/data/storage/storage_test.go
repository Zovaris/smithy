package storage

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func write(t *testing.T, p string, n int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, bytes.Repeat([]byte("x"), n), 0o600); err != nil {
		t.Fatal(err)
	}
}

func size(t *testing.T, p string) int64 {
	t.Helper()
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Size()
}

func TestDiskUsageMatchesDu(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("du is unix")
	}
	if _, err := exec.LookPath("du"); err != nil {
		t.Skip("no du")
	}
	dir := t.TempDir()
	for i, n := range []int{1, 100, 4095, 4097, 70000, 300000, 1 << 20} {
		write(t, filepath.Join(dir, "d"+strconv.Itoa(i%3), "f"+strconv.Itoa(i)), n)
	}
	if err := os.Link(filepath.Join(dir, "d0", "f6"), filepath.Join(dir, "hard")); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "big")
	write(t, outside, 4<<20)
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("du", "-sk", dir).Output()
	if err != nil {
		t.Fatal(err)
	}
	kb, _ := strconv.ParseInt(strings.Fields(string(out))[0], 10, 64)
	want, got := kb*1024, DiskUsage(dir)
	if diff := float64(got-want) / float64(want); diff > 0.03 || diff < -0.03 {
		t.Fatalf("DiskUsage = %d, du = %d (%.1f%% apart; the symlinked 4MB file must not count, the hard link once)", got, want, diff*100)
	}
}

func TestDiskUsageMissingIsZero(t *testing.T) {
	if n := DiskUsage(filepath.Join(t.TempDir(), "nope")); n != 0 {
		t.Fatalf("missing path = %d", n)
	}
}

func part(r api.StorageReport, key string) api.StoragePart {
	for _, p := range r.Parts {
		if p.Key == key {
			return p
		}
	}
	return api.StoragePart{}
}

func TestMeasureSplitsSmithyData(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, "sessions", "s-aaaaaaaaaaaa", "turn.log"), 50000)
	write(t, filepath.Join(home, "sessions", "s-bbbbbbbbbbbb", "turn.log"), 20000)
	write(t, filepath.Join(home, "plans", "repo", "p", "spec.md"), 9000)
	write(t, filepath.Join(home, "smithy.db"), 40000)
	write(t, filepath.Join(home, "smithy.db-wal"), 8000)
	write(t, filepath.Join(home, "daemon.log"), 30000)
	write(t, filepath.Join(home, "cache", "models", "x.json"), 12000)
	write(t, filepath.Join(home, "bin", "cloudflared"), 60000)
	write(t, filepath.Join(home, "config.json"), 300)
	vers := t.TempDir()
	write(t, filepath.Join(vers, "0.29.0", "smithy"), 80000)
	r := Measure(Inputs{Home: home, Plans: filepath.Join(home, "plans"), Binaries: []string{vers},
		Archived: func(id string) bool { return id == "s-aaaaaaaaaaaa" }, MemoryBytes: 1234, MemoryCount: 3})
	arch, act := part(r, "sessions_archived"), part(r, "sessions")
	if arch.Count != 1 || act.Count != 1 || arch.Bytes < 50000 || act.Bytes < 20000 || act.Bytes >= arch.Bytes {
		t.Fatalf("sessions split wrong: active %+v archived %+v", act, arch)
	}
	if arch.Clean != "sessions" || part(r, "db").Clean != "vacuum" || part(r, "logs").Clean != "logs" || part(r, "caches").Clean != "caches" {
		t.Fatalf("clean actions wrong: %+v", r.Parts)
	}
	if db := part(r, "db"); db.Bytes < 48000 {
		t.Fatalf("db leaves out the WAL: %+v", db)
	}
	if m := part(r, "memory"); m.Bytes != 1234 || m.Count != 3 || m.Within != "smithy.db" {
		t.Fatalf("memory = %+v", m)
	}
	if b := part(r, "binaries"); b.Bytes < 140000 {
		t.Fatalf("binaries leave out bin or the versions: %+v", b)
	}
	if o := part(r, "other"); o.Bytes <= 0 {
		t.Fatalf("other = %+v, want config.json and folders", o)
	}
	var sum int64
	for _, p := range r.Parts {
		if p.Within == "" {
			sum += p.Bytes
		}
	}
	if sum != r.Total || r.Total < DiskUsage(home) {
		t.Fatalf("parts sum %d, total %d, home %d", sum, r.Total, DiskUsage(home))
	}
}

func TestClearLogsTruncatesOwnLogsOnly(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, "daemon.log"), 50000)
	write(t, filepath.Join(home, "decide.log"), 7000)
	write(t, filepath.Join(home, "config.json"), 100)
	victim := filepath.Join(t.TempDir(), "precious.log")
	write(t, victim, 9000)
	if err := os.Symlink(victim, filepath.Join(home, "evil.log")); err != nil {
		t.Fatal(err)
	}
	f, err := ClearLogs(home)
	if err != nil {
		t.Fatal(err)
	}
	if f.Removed != 2 || f.Freed < 57000 {
		t.Fatalf("freed %+v", f)
	}
	if size(t, filepath.Join(home, "daemon.log")) != 0 || size(t, filepath.Join(home, "config.json")) != 100 {
		t.Fatal("daemon.log kept or config.json touched")
	}
	if size(t, victim) != 9000 {
		t.Fatal("a symlinked log was followed out of the smithy home")
	}
}

func TestClearCachesStaysInsideCache(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, "cache", "models", "a.json"), 30000)
	write(t, filepath.Join(home, "cache", "feed.json"), 2000)
	keep := filepath.Join(t.TempDir(), "keep")
	write(t, filepath.Join(keep, "file"), 5000)
	if err := os.Symlink(keep, filepath.Join(home, "cache", "outside")); err != nil {
		t.Fatal(err)
	}
	f, err := ClearCaches(home)
	if err != nil {
		t.Fatal(err)
	}
	if f.Removed != 3 || f.Freed < 32000 {
		t.Fatalf("freed %+v", f)
	}
	if es, _ := os.ReadDir(filepath.Join(home, "cache")); len(es) != 0 {
		t.Fatalf("cache still holds %d entries", len(es))
	}
	if size(t, filepath.Join(keep, "file")) != 5000 {
		t.Fatal("a symlink in the cache was followed")
	}
}

func TestClearCachesRefusesASymlinkedCache(t *testing.T) {
	home := t.TempDir()
	elsewhere := t.TempDir()
	write(t, filepath.Join(elsewhere, "mine"), 100)
	if err := os.Symlink(elsewhere, filepath.Join(home, "cache")); err != nil {
		t.Fatal(err)
	}
	if _, err := ClearCaches(home); err == nil {
		t.Fatal("cleared a cache folder that links out of the smithy home")
	}
	if size(t, filepath.Join(elsewhere, "mine")) != 100 {
		t.Fatal("followed the cache link")
	}
}

func TestRemoveSessionDirChecksTheID(t *testing.T) {
	sessions := filepath.Join(t.TempDir(), "sessions")
	write(t, filepath.Join(sessions, "s-0123456789ab", "x"), 4000)
	outside := filepath.Join(filepath.Dir(sessions), "keep")
	write(t, filepath.Join(outside, "x"), 100)
	for _, id := range []string{"", "..", "../keep", "s-../../keep", "s-0123/../..", "keep", "/etc"} {
		if _, err := RemoveSessionDir(sessions, id); err == nil {
			t.Fatalf("RemoveSessionDir accepted %q", id)
		}
	}
	n, err := RemoveSessionDir(sessions, "s-0123456789ab")
	if err != nil || n < 4000 {
		t.Fatalf("freed %d, %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(sessions, "s-0123456789ab")); !os.IsNotExist(err) {
		t.Fatal("session folder kept")
	}
	if err := os.Symlink(outside, filepath.Join(sessions, "s-ffffffffffff")); err != nil {
		t.Fatal(err)
	}
	if _, err := RemoveSessionDir(sessions, "s-ffffffffffff"); err != nil {
		t.Fatal(err)
	}
	if size(t, filepath.Join(outside, "x")) != 100 {
		t.Fatal("a symlinked session folder was followed")
	}
	if n, err := RemoveSessionDir(sessions, "s-eeeeeeeeeeee"); err != nil || n != 0 {
		t.Fatalf("a missing folder: %d, %v", n, err)
	}
}
