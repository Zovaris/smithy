package limits

import (
	"errors"
	"path/filepath"
	"testing"
)

// Fake makes modelsDev (models.dev's api.json shape) the only catalog for t's duration, with no
// OpenRouter fallback and no network.
func Fake(t testing.TB, modelsDev string) {
	t.Helper()
	dir := t.TempDir()
	devFeed.Fetch = func(string) ([]byte, error) { return []byte(modelsDev), nil }
	routerFeed.Fetch = func(string) ([]byte, error) { return nil, errors.New("offline") }
	devFeed.Path = func() string { return filepath.Join(dir, "models-dev.json") }
	routerFeed.Path = func() string { return filepath.Join(dir, "openrouter.json") }
	devFeed.Reset()
	routerFeed.Reset()
	t.Cleanup(func() {
		devFeed.Fetch, devFeed.Path, routerFeed.Fetch, routerFeed.Path = nil, nil, nil, nil
		devFeed.Reset()
		routerFeed.Reset()
	})
}

// TestCatalog is a small models.dev catalog for other packages' tests.
const TestCatalog = `{
 "anthropic":{"models":{
  "claude-haiku-4-5":{"family":"claude-haiku","release_date":"2025-10-15","limit":{"context":200000,"output":64000}},
  "claude-sonnet-4-5":{"family":"claude-sonnet","release_date":"2025-09-29","limit":{"context":200000,"output":64000}},
  "claude-opus-4-5":{"family":"claude-opus","release_date":"2025-11-24","limit":{"context":200000,"output":64000}},
  "claude-x":{"limit":{"context":200000,"output":64000}}}},
 "openai":{"models":{"gpt-6-luna":{"limit":{"context":272000,"output":128000}}}}
}`
