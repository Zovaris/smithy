// Package limits is each model's context window and output cap, read from models.dev's public
// catalog with OpenRouter's model list as the fallback, both cached on disk under the smithy home
// for a day. A model neither lists is unknown (0), never a guess.
package limits

import (
	"cmp"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/feed"
)

const maxAge = 24 * time.Hour

type limit struct {
	context, output int64
	family, release string
	name            string
	tools           bool
}

// catalog is models.dev's api.json: provider id → model id → limits.
type catalog map[string]map[string]limit

var (
	devFeed    = &feed.Cache[catalog]{URL: "https://models.dev/api.json", File: "models-dev.json", MaxAge: maxAge, Parse: parseDev}
	routerFeed = &feed.Cache[map[string]limit]{URL: feed.OpenRouterURL, File: feed.OpenRouterFile, MaxAge: maxAge, Parse: parseRouter}
)

func parseDev(b []byte) (catalog, error) {
	var f map[string]struct {
		Models map[string]struct {
			Name        string `json:"name"`
			ToolCall    bool   `json:"tool_call"`
			Family      string `json:"family"`
			ReleaseDate string `json:"release_date"`
			Limit       struct {
				Context int64 `json:"context"`
				Output  int64 `json:"output"`
			} `json:"limit"`
		} `json:"models"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	c := catalog{}
	for p, v := range f {
		for id, m := range v.Models {
			if m.Limit.Context <= 0 {
				continue
			}
			if c[p] == nil {
				c[p] = map[string]limit{}
			}
			c[p][id] = limit{m.Limit.Context, m.Limit.Output, m.Family, m.ReleaseDate, m.Name, m.ToolCall}
		}
	}
	if len(c) == 0 {
		return nil, errors.New("models.dev: no models")
	}
	return c, nil
}

func parseRouter(b []byte) (map[string]limit, error) {
	var f struct {
		Data []struct {
			ID            string `json:"id"`
			ContextLength int64  `json:"context_length"`
			Top           struct {
				MaxCompletion int64 `json:"max_completion_tokens"`
			} `json:"top_provider"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	m := map[string]limit{}
	for _, d := range f.Data {
		if d.ContextLength > 0 && !strings.HasPrefix(d.ID, "openrouter/") {
			m[key(d.ID)] = limit{context: d.ContextLength, output: d.Top.MaxCompletion}
		}
	}
	if len(m) == 0 {
		return nil, errors.New("openrouter: no models")
	}
	return m, nil
}

func key(id string) string { return strings.ToLower(strings.ReplaceAll(id, ".", "-")) }

// providers maps an agent or API provider name to its models.dev id; firstParty is where a model
// named without a provider is looked up, in order.
var (
	providers  = map[string]string{"claude": "anthropic", "codex": "openai", "gemini": "google"}
	firstParty = []string{"anthropic", "openai", "google", "deepseek", "mistral", "xai", "moonshotai", "zai", "alibaba"}
	routerPre  = map[string]string{"anthropic": "anthropic/", "openai": "openai/", "google": "google/", "deepseek": "deepseek/"}
	snapshot   = regexp.MustCompile(`-(\d{8}|\d{4}-\d{2}-\d{2}|latest)$`)
	aliases    = map[string]bool{"haiku": true, "sonnet": true, "opus": true, "fable": true}
)

// Context is model's context window in tokens; 0 when unknown. provider is the agent ("claude",
// "opencode", "codex") or "api:<provider>", or "" when the model id carries it ("opencode/x").
func Context(provider, model string) int64 {
	if strings.HasSuffix(strings.ToLower(model), "[1m]") {
		return 1_000_000
	}
	return lookup(provider, model).context
}

// Output is model's output cap in tokens; 0 when unknown.
func Output(provider, model string) int64 { return lookup(provider, model).output }

func lookup(provider, model string) limit {
	model = strings.TrimSpace(model)
	if i := strings.Index(model, "["); i > 0 {
		model = model[:i]
	}
	if model == "" {
		return limit{}
	}
	provider = strings.TrimPrefix(strings.TrimPrefix(provider, "acp:"), "api:")
	provider, _, _ = strings.Cut(provider, "/")
	if p, ok := providers[provider]; ok {
		provider = p
	}
	ids := []string{model, snapshot.ReplaceAllString(model, "")}
	if dev, ok := devFeed.Get(); ok {
		var order []string
		if pre, rest, ok := strings.Cut(model, "/"); ok && dev[pre] != nil {
			if l, ok := find(dev[pre], rest); ok {
				return l
			}
		}
		if dev[provider] != nil {
			order = append(order, provider)
		}
		if provider == "" || dev[provider] == nil {
			order = append(order, firstParty...)
		}
		for _, p := range order {
			if l, ok := find(dev[p], model); ok {
				return l
			}
		}
	}
	if router, ok := routerFeed.Get(); ok {
		for _, id := range ids {
			if l, ok := router[key(routerPre[provider]+id)]; ok {
				return l
			}
		}
		if !strings.Contains(model, "/") {
			for _, id := range ids {
				for k, l := range router {
					if _, rest, _ := strings.Cut(k, "/"); rest == key(id) {
						return l
					}
				}
			}
		}
	}
	return limit{}
}

// find is model in one provider's list: its id, the id without a snapshot date, or, for a claude
// alias (haiku), the newest model of that family.
func find(models map[string]limit, model string) (limit, bool) {
	if l, ok := models[model]; ok {
		return l, true
	}
	if l, ok := models[snapshot.ReplaceAllString(model, "")]; ok {
		return l, true
	}
	if !aliases[strings.ToLower(model)] {
		return limit{}, false
	}
	var best limit
	for _, l := range models {
		if l.family == "claude-"+strings.ToLower(model) && l.release > best.release {
			best = l
		}
	}
	return best, best.context > 0
}

// Model is one models.dev model of a provider.
type Model struct {
	ID, Name, Family, Release string
	Context                   int64
}

// Provider lists the models.dev models of provider (its models.dev id: anthropic, deepseek, xai)
// that call tools, newest first; refresh fetches the catalog again first (offline, the cached
// copy stays). nil when the catalog or the provider is unknown.
func Provider(provider string, refresh bool) []Model {
	get := devFeed.Get
	if refresh {
		get = devFeed.Refresh
	}
	dev, ok := get()
	if !ok {
		return nil
	}
	var out []Model
	for id, l := range dev[provider] {
		if l.tools {
			out = append(out, Model{ID: id, Name: l.name, Family: l.family, Release: l.release, Context: l.context})
		}
	}
	slices.SortFunc(out, func(a, b Model) int {
		return cmp.Or(cmp.Compare(b.Release, a.Release), cmp.Compare(a.ID, b.ID))
	})
	return out
}
