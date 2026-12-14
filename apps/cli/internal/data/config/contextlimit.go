package config

import (
	"fmt"
	"strconv"
	"strings"
)

// The context limit caps the context window Smithy works with: context.limit for every model,
// context.limit_providers (agent=size, comma separated) per agent or API provider, and
// context.limit_models (model=size) per model. The narrowest one set wins; unset, the model's own
// window stands, and a cap above it changes nothing.
const (
	ContextLimitKey          = "context.limit"
	ContextLimitProvidersKey = "context.limit_providers"
	ContextLimitModelsKey    = "context.limit_models"
)

// ContextSteps are the sizes the settings selectors offer, besides the model default and a custom value.
var ContextSteps = []string{"100k", "200k", "300k", "400k", "500k", "600k", "700k", "800k", "900k", "1000k"}

// minContextLimit keeps a typo (400 for 400k) from leaving no room for a prompt.
const minContextLimit = 1000

// ParseContextSize reads a size: "" or default (0: no cap), a token count, or one with a k or m suffix.
func ParseContextSize(v string) (int64, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" || v == "default" || v == "model default" || v == "off" {
		return 0, nil
	}
	mult := int64(1)
	switch {
	case strings.HasSuffix(v, "k"):
		mult, v = 1000, strings.TrimSuffix(v, "k")
	case strings.HasSuffix(v, "m"):
		mult, v = 1000000, strings.TrimSuffix(v, "m")
	}
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil || n < 1 || n > 100000000/mult || n*mult < minContextLimit {
		return 0, fmt.Errorf("a context limit is default or a token count of at least 1000, such as 400k, 1m or 250000")
	}
	return n * mult, nil
}

// FormatContextSize writes n the way settings save it: 400k, or the plain count when not whole thousands.
func FormatContextSize(n int64) string {
	if n > 0 && n%1000 == 0 {
		return strconv.FormatInt(n/1000, 10) + "k"
	}
	return strconv.FormatInt(n, 10)
}

// normalizeContextLimit checks one of the three context limit keys and returns its saved form.
func normalizeContextLimit(key, value string) (string, error) {
	if key == ContextLimitKey {
		n, err := ParseContextSize(value)
		if err != nil {
			return "", fmt.Errorf("%s: %v", key, err)
		}
		if n == 0 {
			return "", nil
		}
		return FormatContextSize(n), nil
	}
	m, err := parseContextLimits(value)
	if err != nil {
		return "", fmt.Errorf("%s: %v", key, err)
	}
	var parts []string
	seen := map[string]bool{}
	for _, e := range m {
		if !seen[e.name] {
			seen[e.name] = true
			parts = append(parts, e.name+"="+FormatContextSize(e.size))
		}
	}
	return strings.Join(parts, ","), nil
}

type contextEntry struct {
	name string
	size int64
}

// parseContextLimits reads name=size entries, comma separated; a later entry for a name loses to the first.
func parseContextLimits(v string) ([]contextEntry, error) {
	var out []contextEntry
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		name, size, ok := strings.Cut(p, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" || !modelIDRe.MatchString(name) {
			return nil, fmt.Errorf("bad entry %q: name=size, such as claude=200k", p)
		}
		n, err := ParseContextSize(size)
		if err != nil {
			return nil, fmt.Errorf("bad entry %q: %v", p, err)
		}
		if n > 0 {
			out = append(out, contextEntry{name, n})
		}
	}
	return out, nil
}

// ContextProvider is the name context.limit_providers knows an agent by: acp: dropped, and an API
// agent's model dropped (api:openrouter/x is api:openrouter).
func ContextProvider(agent string) string {
	agent = strings.TrimPrefix(agent, "acp:")
	if p, ok := strings.CutPrefix(agent, "api:"); ok {
		p, _, _ = strings.Cut(p, "/")
		return "api:" + p
	}
	agent, _, _ = strings.Cut(agent, ":")
	return agent
}

// ContextLimit is the cap set for agent running model, and the level that set it (model, provider
// or global); 0 and "" when none is set. An API provider matches as api:<name> or <name>.
func ContextLimit(agent, model string) (int64, string) {
	return contextLimitFrom(Get, agent, model)
}

func contextLimitFrom(get func(key, fallback string) string, agent, model string) (int64, string) {
	if model != "" {
		if es, err := parseContextLimits(get(ContextLimitModelsKey, "")); err == nil {
			for _, e := range es {
				if e.name == model {
					return e.size, "model"
				}
			}
		}
	}
	if p := ContextProvider(agent); p != "" {
		if es, err := parseContextLimits(get(ContextLimitProvidersKey, "")); err == nil {
			for _, e := range es {
				if e.name == p || "api:"+e.name == p {
					return e.size, "provider"
				}
			}
		}
	}
	if n, err := ParseContextSize(get(ContextLimitKey, "")); err == nil && n > 0 {
		return n, "global"
	}
	return 0, ""
}

// CapWindow is the window Smithy works with for agent running model whose own window is window
// (0: unknown), and the level whose cap applied ("" when the model's own window stands). A cap at or
// above the model's window changes nothing.
func CapWindow(window int64, agent, model string) (int64, string) {
	return capWindow(Get, window, agent, model)
}

func capWindow(get func(key, fallback string) string, window int64, agent, model string) (int64, string) {
	limit, level := contextLimitFrom(get, agent, model)
	if limit > 0 && (window <= 0 || limit < window) {
		return limit, level
	}
	return window, ""
}

// AutoCompactPercents are the thresholds session.auto_compact_percent accepts.
var AutoCompactPercents = []string{"50", "60", "70", "80", "90"}

// SafetyCompactPercent is where a conversation compacts with session.auto_compact off, so a turn
// never reaches the hard limit of the window.
const SafetyCompactPercent = 95

// CompactPercent is the share of the effective context window (the model's, or the context
// limit) at which every harness compacts: session.auto_compact_percent when session.auto_compact
// is on (90 when unset or invalid), SafetyCompactPercent when it is off.
func CompactPercent() int {
	if Get("session.auto_compact", "false") != "true" {
		return SafetyCompactPercent
	}
	v := Get("session.auto_compact_percent", "90")
	for _, p := range AutoCompactPercents {
		if v == p {
			n, _ := strconv.Atoi(v)
			return n
		}
	}
	return 90
}
