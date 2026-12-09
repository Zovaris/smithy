package apiloop

import (
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
	modelfeed "github.com/Zovaris/smithy/apps/cli/internal/data/feed"
)

// feedURL is OpenRouter's public model list: per-token USD prices for every model it routes,
// including the first-party ones under their vendor prefix. No key needed.
const feedURL = modelfeed.OpenRouterURL

const feedMaxAge = 24 * time.Hour

// vendor is each provider's prefix in the feed; a provider not listed (ollama) is never priced.
var vendor = map[string]string{
	"anthropic":  "anthropic/",
	"openai":     "openai/",
	"gemini":     "google/",
	"deepseek":   "deepseek/",
	"openrouter": "",
}

type price struct{ in, out, read, write float64 }

var priceFeed = &modelfeed.Cache[map[string]price]{URL: feedURL, File: modelfeed.OpenRouterFile, MaxAge: feedMaxAge, Parse: parseFeed}

// parseFeed keys prices by the feed id with dots turned into dashes, so "claude-sonnet-4.5" and
// the provider's own "claude-sonnet-4-5" meet. Negative or unparsable prices (routers such as
// openrouter/auto) are left out.
func parseFeed(b []byte) (map[string]price, error) {
	var f struct {
		Data []struct {
			ID      string `json:"id"`
			Pricing struct {
				Prompt, Completion string
				Read               string `json:"input_cache_read"`
				Write              string `json:"input_cache_write"`
			} `json:"pricing"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	if len(f.Data) == 0 {
		return nil, errors.New("pricing feed: no models")
	}
	per := func(s string) (float64, bool) {
		if s == "" {
			return 0, true
		}
		v, err := strconv.ParseFloat(s, 64)
		return v * 1e6, err == nil && v >= 0
	}
	m := make(map[string]price, len(f.Data))
	for _, d := range f.Data {
		in, ok1 := per(d.Pricing.Prompt)
		out, ok2 := per(d.Pricing.Completion)
		rd, ok3 := per(d.Pricing.Read)
		wr, ok4 := per(d.Pricing.Write)
		if d.Pricing.Prompt == "" || !ok1 || !ok2 || !ok3 || !ok4 {
			continue
		}
		m[key(d.ID)] = price{in, out, rd, wr}
	}
	return m, nil
}

func key(id string) string { return strings.ToLower(strings.ReplaceAll(id, ".", "-")) }

func loadPrices() map[string]price {
	m, _ := priceFeed.Get()
	return m
}

// snapshot is what may follow a listed model id: a date (-20250929, -2025-08-07) or -latest.
var snapshot = regexp.MustCompile(`-(\d{8}|\d{4}-\d{2}-\d{2}|latest)$`)

// Cost prices u at the feed's price for provider's model: the id must equal a listed one, or be
// one followed by a snapshot date. nil (unknown cost) for any other model, never a guess.
func Cost(provider, model string, u usage.Usage) *float64 {
	pre, ok := vendor[provider]
	if !ok {
		return nil
	}
	m := loadPrices()
	p, ok := m[key(pre+model)]
	if !ok {
		p, ok = m[key(pre+snapshot.ReplaceAllString(model, ""))]
	}
	if !ok {
		return nil
	}
	c := (float64(u.Input)*p.in + float64(u.Output)*p.out + float64(u.CacheRead)*p.read + float64(u.CacheWrite)*p.write) / 1e6
	return &c
}
