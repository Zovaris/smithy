// Package feed keeps a public JSON feed (a model list) cached under the smithy home: it is read
// from disk, fetched again once older than MaxAge, and the old copy is kept when a fetch fails
// or its answer does not parse, so it works offline from the last good copy.
package feed

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
)

// Timeout bounds one fetch; a slow feed leaves the cached copy in use.
const Timeout = 5 * time.Second

// Get fetches url; it always fails in a test binary, so tests never reach the network.
func Get(url string) ([]byte, error) {
	if testing.Testing() {
		return nil, errors.New("no network in tests")
	}
	c := &http.Client{Timeout: Timeout}
	resp, err := c.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<20))
}

// Cache is one feed parsed into T. Fetch and Path default to Get and <home>/cache/<File>.
type Cache[T any] struct {
	URL    string
	File   string
	MaxAge time.Duration
	Parse  func([]byte) (T, error)
	Fetch  func(url string) ([]byte, error)
	Path   func() string

	mu     sync.Mutex
	loaded string
	v      T
	ok     bool
}

// Reset forgets the parsed value, so the next Get reads the disk again.
func (c *Cache[T]) Reset() {
	c.mu.Lock()
	var zero T
	c.loaded, c.v, c.ok = "", zero, false
	c.mu.Unlock()
}

func (c *Cache[T]) path() string {
	if c.Path != nil {
		return c.Path()
	}
	return filepath.Join(layout.Home(), "cache", c.File)
}

// Get is the feed's value, read once per cache path (a new SMITHY_HOME is read anew). The fetch
// runs outside the lock: other callers meanwhile get the old value (or none) instead of waiting.
func (c *Cache[T]) Get() (T, bool) { return c.get(false) }

// Refresh fetches the feed now, however fresh the cached copy; offline it keeps that copy.
func (c *Cache[T]) Refresh() (T, bool) { return c.get(true) }

func (c *Cache[T]) get(force bool) (T, bool) {
	c.mu.Lock()
	path := c.path()
	if c.loaded == path && !force {
		defer c.mu.Unlock()
		return c.v, c.ok
	}
	var zero T
	c.loaded, c.v, c.ok = path, zero, false
	if b, err := os.ReadFile(path); err == nil {
		if v, err := c.Parse(b); err == nil {
			c.v, c.ok = v, true
			if st, err := os.Stat(path); err == nil && time.Since(st.ModTime()) < c.MaxAge && !force {
				defer c.mu.Unlock()
				return c.v, true
			}
		}
	}
	old, oldOK := c.v, c.ok
	c.mu.Unlock()
	fetch := c.Fetch
	if fetch == nil {
		fetch = Get
	}
	b, err := fetch(c.URL)
	if err != nil {
		return old, oldOK
	}
	v, err := c.Parse(b)
	if err != nil {
		return old, oldOK
	}
	if os.MkdirAll(filepath.Dir(path), 0o700) == nil {
		tmp := path + ".tmp"
		if os.WriteFile(tmp, b, 0o600) == nil {
			_ = os.Rename(tmp, path)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loaded == path {
		c.v, c.ok = v, true
	}
	return v, true
}

// OpenRouter's public model list (prices, context lengths), shared by its readers through one file.
const (
	OpenRouterURL  = "https://openrouter.ai/api/v1/models"
	OpenRouterFile = "model-prices.json"
)
