package feed

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func cache(t *testing.T, fetch func(string) ([]byte, error)) (*Cache[int], string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "n.json")
	return &Cache[int]{
		URL: "https://example.invalid/n", File: "n.json", MaxAge: time.Hour,
		Parse: func(b []byte) (int, error) { return strconv.Atoi(string(b)) },
		Fetch: fetch, Path: func() string { return path },
	}, path
}

func TestFetchesOnceAndCachesOnDisk(t *testing.T) {
	t.Parallel()
	calls := 0
	c, path := cache(t, func(string) ([]byte, error) { calls++; return []byte("7"), nil })
	if v, ok := c.Get(); !ok || v != 7 {
		t.Fatalf("got %d %v", v, ok)
	}
	c.Reset()
	if v, _ := c.Get(); v != 7 || calls != 1 {
		t.Fatalf("fresh disk cache refetched: %d calls", calls)
	}
	old := time.Now().Add(-2 * time.Hour)
	os.Chtimes(path, old, old)
	c.Reset()
	c.Get()
	if calls != 2 {
		t.Fatalf("stale cache not refreshed: %d calls", calls)
	}
}

func TestOfflineUsesStaleCacheAndBadAnswerKeepsIt(t *testing.T) {
	t.Parallel()
	c, path := cache(t, func(string) ([]byte, error) { return nil, errors.New("offline") })
	if _, ok := c.Get(); ok {
		t.Fatal("nothing cached, offline: want no value")
	}
	os.WriteFile(path, []byte("3"), 0o600)
	old := time.Now().Add(-48 * time.Hour)
	os.Chtimes(path, old, old)
	c.Reset()
	if v, ok := c.Get(); !ok || v != 3 {
		t.Fatalf("offline with old cache: %d %v", v, ok)
	}
	c.Fetch = func(string) ([]byte, error) { return []byte("<html>"), nil }
	c.Reset()
	if v, _ := c.Get(); v != 3 {
		t.Fatalf("bad answer replaced cache: %d", v)
	}
	if b, _ := os.ReadFile(path); string(b) != "3" {
		t.Fatal("cache file overwritten by a bad answer")
	}
}

func TestNoNetworkInTests(t *testing.T) {
	t.Parallel()
	if _, err := Get("https://example.invalid"); err == nil {
		t.Fatal("network fetch in a test binary")
	}
}
