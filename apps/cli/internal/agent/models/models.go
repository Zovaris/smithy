// Package models lists the models each agent offers, from what the agent itself reports: an ACP
// agent's session/new answer, a CLI's own list command, or an API provider's models endpoint;
// Claude Code answers its stream-json initialize request with its model picker's list; when that
// fails, Claude Code and CLIs with no list of their own get models.dev's list for their provider. Lists
// are cached per agent for a day.
package models

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/acp"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/limits"
)

// Model is one model an agent can run. Default marks the one it starts with when none is given;
// the prices (USD per million tokens) come only when the source states them.
type Model struct {
	ContextWindow int64    `json:"context_window,omitempty"`
	ID            string   `json:"id"`
	Name          string   `json:"name,omitempty"`
	Default       bool     `json:"default,omitempty"`
	Alias         string   `json:"alias,omitempty"` // the model an alias (opus) runs today
	InPerM        *float64 `json:"in_per_m,omitempty"`
	OutPerM       *float64 `json:"out_per_m,omitempty"`
}

// Window is m's context window when agent runs it: the source's own figure, else the model
// catalogs' (apps/cli/internal/agent/limits); 0 when unknown.
func (m Model) Window(agent string) int64 {
	if m.ContextWindow > 0 {
		return m.ContextWindow
	}
	return limits.Context(agent, m.ID)
}

// List is an agent's models, the default first, where they came from and when.
type List struct {
	Agent   string    `json:"agent"`
	Models  []Model   `json:"models"`
	Source  string    `json:"source"`
	Fetched time.Time `json:"fetched"`
	Error   string    `json:"error,omitempty"` // the last refresh failed; Models are the cached ones
}

func (l List) Window(id string) int64 {
	if i := slices.IndexFunc(l.Models, func(m Model) bool { return m.ID == id }); i >= 0 {
		return l.Models[i].Window(l.Agent)
	}
	return limits.Context(l.Agent, id)
}

// MaxAge is how long a cached list is used before it is fetched again.
const MaxAge = 24 * time.Hour

// Deps is what discovery runs: a list command, an ACP probe, an HTTP GET, the stored API key for
// a smithy auth service, Claude Code's configured model and a provider's models.dev list (refresh
// fetches models.dev again). Dir holds the cache; Refresh is set for a forced fetch.
type Deps struct {
	Catalog     func(provider string, refresh bool) []limits.Model
	Refresh     bool
	Dir         string
	Now         func() time.Time
	Output      func(ctx context.Context, argv ...string) ([]byte, error)
	ACP         func(ctx context.Context, argv []string) (acp.ModelList, error)
	Codex       func(ctx context.Context) ([]Model, error)
	Get         func(ctx context.Context, url string, h http.Header) ([]byte, error)
	Key         func(service string) string
	ClaudeModel func() string
	Claude      func(ctx context.Context) ([]Model, error)
}

// ClaudeAliases are the model names Claude Code accepts for its newest model of a family.
var ClaudeAliases = []string{"opus", "fable", "sonnet", "haiku"}

// claudeKnown is Claude Code's current models as of claudeKnownAsOf, listed only when models.dev
// was never reached; the one static model list in smithy.
const claudeKnownAsOf = "2026-12-02"

var claudeKnown = []limits.Model{
	{ID: "claude-opus-5-5", Name: "Claude Opus 5.5", Family: "claude-opus"},
	{ID: "claude-fable-5-2", Name: "Claude Fable 5.2", Family: "claude-fable"},
	{ID: "claude-sonnet-5-5", Name: "Claude Sonnet 5.5", Family: "claude-sonnet"},
	{ID: "claude-haiku-5-5", Name: "Claude Haiku 5.5", Family: "claude-haiku"},
}

// devProvider is the models.dev provider whose list a CLI with no list of its own shows, and
// whose names fill in a list that gives only ids.
var devProvider = map[string]string{"claude": "anthropic", "dsh": "deepseek", "grok": "xai", "codex": "openai", "agy": "google"}

// devOnly are the CLIs whose models come from models.dev when they report none themselves.
var devOnly = map[string]bool{"dsh": true}

// listCmd is the command a CLI lists its models with, for the ones that have one.
var listCmd = func() map[string][]string {
	m := map[string][]string{}
	for _, a := range agents.KnownCLIs {
		if a.Models != nil {
			m[a.Name] = a.Models
		}
	}
	return m
}()

// dated is a snapshot date ending a model id (claude-opus-4-5-20251101).
var dated = regexp.MustCompile(`-\d{8}$`)

var validAgent = regexp.MustCompile(`^(api:)?[a-z][a-z0-9_-]*$`)

// Discover asks agent for its models now, without the cache.
func Discover(ctx context.Context, d Deps, agent string) (List, error) {
	l := List{Agent: agent, Models: []Model{}, Fetched: d.Now()}
	if !validAgent.MatchString(agent) {
		return l, fmt.Errorf("unknown agent %q", agent)
	}
	if p, ok := strings.CutPrefix(agent, "api:"); ok {
		ms, src, err := apiModels(ctx, d, p)
		l.Source = src
		if err != nil {
			return l, err
		}
		l.Models = ms
		return l, nil
	}
	if !slices.Contains(agents.CLIs, agent) {
		return l, fmt.Errorf("unknown agent %q", agent)
	}
	if agent == "claude" {
		if d.Claude != nil {
			if ms, err := d.Claude(ctx); err == nil {
				l.Models, l.Source = ms, "claude (initialize)"
				return l, nil
			}
		}
		return claudeList(d, l), nil
	}
	l, err := discoverCLI(ctx, d, l)
	if err == nil {
		named(d, &l)
	}
	return l, err
}

func (d Deps) catalog(provider string) []limits.Model {
	if d.Catalog == nil {
		return nil
	}
	return d.Catalog(provider, d.Refresh)
}

func discoverCLI(ctx context.Context, d Deps, l List) (List, error) {
	agent := l.Agent
	if agent == "codex" && d.Codex != nil {
		l.Source = "codex app-server"
		ms, err := d.Codex(ctx)
		if err == nil && len(ms) > 0 {
			l.Models = ms
		}
		return l, err
	}
	var errs []error
	if agent == "grok" {
		out, err := d.Output(ctx, "grok", "models")
		if err == nil {
			l.Models = grokModels(string(out))
			if len(l.Models) > 0 {
				l.Source = "grok models"
				return l, nil
			}
			err = errors.New("grok models returned no models")
		}
		errs = append(errs, err)
	}
	argv, hasList := listCmd[agent]
	var viaACP []Model
	if acpArgv, ok := agents.ACPCLIs[agent]; ok {
		ml, err := d.ACP(ctx, acpArgv)
		if err == nil && len(ml.Models) > 0 {
			for _, m := range ml.Models {
				viaACP = append(viaACP, Model{ID: m.ID, Name: m.Name, Default: m.ID == ml.Current})
			}
			viaACP = defaultFirst(viaACP)
			if len(viaACP) > 1 || !hasList {
				l.Source, l.Models = "ACP session/new", viaACP
				return l, nil
			}
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	if hasList {
		out, err := d.Output(ctx, argv...)
		if err == nil {
			if ms := listed(string(out)); len(ms) > 0 {
				l.Source, l.Models = strings.Join(argv, " "), ms
				return l, nil
			}
			err = errors.New(strings.Join(argv, " ") + " listed no models")
		}
		errs = append(errs, err)
	}
	if viaACP != nil {
		l.Source, l.Models = "ACP session/new", viaACP
		return l, nil
	}
	if p := devProvider[agent]; devOnly[agent] {
		l.Source = "models.dev (" + p + ")"
		for _, m := range d.catalog(p) {
			l.Models = append(l.Models, Model{ID: m.ID, Name: m.Name, ContextWindow: m.Context})
		}
		if len(l.Models) > 0 {
			return l, nil
		}
		errs = append(errs, errors.New("models.dev not reached and nothing cached"))
	}
	if len(errs) > 0 {
		return l, errors.Join(errs...)
	}
	l.Source = agent + " has no list command"
	return l, nil
}

// listed parses a list command's output: one model a line, as "id", "id<TAB>name" (agy) or
// "id - name" with a "(default)" or "(current)" mark (cursor; the current one runs, so it is the
// default); other lines are skipped.
func listed(out string) []Model {
	var ms []Model
	current := strings.Contains(out, "(current)")
	for line := range strings.SplitSeq(out, "\n") {
		line = strings.TrimSpace(line)
		id, name, ok := strings.Cut(line, "\t")
		if !ok {
			id, name, _ = strings.Cut(line, " - ")
		}
		id, name = strings.TrimSpace(id), strings.TrimSpace(name)
		if id == "" || strings.ContainsAny(id, " \t") {
			continue
		}
		m := Model{ID: id}
		if n, cut := strings.CutSuffix(name, "(current)"); cut {
			name, m.Default = strings.TrimSpace(n), true
		}
		if n, cut := strings.CutSuffix(name, "(default)"); cut {
			name, m.Default = strings.TrimSpace(n), !current
		}
		m.Name = name
		ms = append(ms, m)
	}
	return defaultFirst(ms)
}

// named gives the models a list names only by id their models.dev name.
func named(d Deps, l *List) {
	p := devProvider[l.Agent]
	if p == "" || !slices.ContainsFunc(l.Models, func(m Model) bool { return m.Name == "" }) {
		return
	}
	names := map[string]string{}
	for _, m := range d.catalog(p) {
		names[m.ID] = m.Name
	}
	for i, m := range l.Models {
		if m.Name == "" {
			l.Models[i].Name = names[m.ID]
		}
	}
}

// claudeList, used when Claude Code's own list can't be read, is its aliases, each naming the model it runs today, then every full model
// id models.dev lists for Anthropic (claudeKnown when models.dev was never reached), with the
// model set in Claude Code's settings first as the default.
func claudeList(d Deps, l List) List {
	known := d.catalog("anthropic")
	l.Source = "models.dev (anthropic) and Claude Code aliases"
	if len(known) == 0 {
		known = claudeKnown
		l.Source = "Claude Code aliases and smithy's built-in list of " + claudeKnownAsOf
	}
	rank := func(family string) int {
		if i := slices.Index(ClaudeAliases, strings.TrimPrefix(family, "claude-")); i >= 0 {
			return i
		}
		return len(ClaudeAliases)
	}
	have := map[string]bool{}
	for _, k := range known {
		have[k.ID] = true
	}
	var full []limits.Model
	for _, k := range known {
		if base := dated.ReplaceAllString(k.ID, ""); base == k.ID || !have[base] {
			full = append(full, k)
		}
	}
	slices.SortStableFunc(full, func(a, b limits.Model) int { return rank(a.Family) - rank(b.Family) })
	for _, a := range ClaudeAliases {
		m := Model{ID: a, Name: strings.ToUpper(a[:1]) + a[1:] + " (latest)"}
		if i := slices.IndexFunc(full, func(k limits.Model) bool { return k.Family == "claude-"+a }); i >= 0 {
			m.Alias = full[i].ID
		}
		l.Models = append(l.Models, m)
	}
	for _, k := range full {
		l.Models = append(l.Models, Model{ID: k.ID, Name: k.Name, ContextWindow: k.Context})
	}
	if d.ClaudeModel == nil {
		return l
	}
	id := strings.TrimSpace(d.ClaudeModel())
	if id == "" {
		return l
	}
	if i := slices.IndexFunc(l.Models, func(m Model) bool { return m.ID == id }); i >= 0 {
		l.Models[i].Default = true
	} else {
		l.Models = append(l.Models, Model{ID: id, Default: true})
	}
	return List{Agent: l.Agent, Models: defaultFirst(l.Models), Source: l.Source, Fetched: l.Fetched}
}

func grokModels(out string) []Model {
	_, list, ok := strings.Cut(out, "Available models:")
	if !ok {
		return nil
	}
	var ms []Model
	for line := range strings.SplitSeq(list, "\n") {
		mark, id, _ := strings.Cut(strings.TrimSpace(line), " ")
		if mark != "*" && mark != "-" {
			continue
		}
		id = strings.TrimSuffix(id, " (default)")
		if id != "" && !strings.ContainsAny(id, " \t") {
			ms = append(ms, Model{ID: id, Default: mark == "*"})
		}
	}
	return defaultFirst(ms)
}

func defaultFirst(ms []Model) []Model {
	slices.SortStableFunc(ms, func(a, b Model) int {
		switch {
		case a.Default == b.Default:
			return 0
		case a.Default:
			return -1
		}
		return 1
	})
	return ms
}

// apiModels is provider p's models: its endpoint's list, else for a custom provider the
// provider.<p>.models list (with source naming it).
func apiModels(ctx context.Context, d Deps, p string) ([]Model, string, error) {
	src := "the " + p + " models endpoint"
	ms, err := Probe(ctx, d, p)
	prov, _ := apiloop.Lookup(p)
	if !prov.Custom || (err == nil && len(ms) > 0) || len(prov.Models) == 0 || isKeyless(err) {
		return ms, src, err
	}
	out := make([]Model, 0, len(prov.Models))
	for _, id := range prov.Models {
		out = append(out, Model{ID: id})
	}
	return out, "provider." + p + ".models", nil
}

type errNoKey struct{ error }

func isKeyless(err error) bool {
	var e errNoKey
	return errors.As(err, &e)
}

// Probe asks provider p's models endpoint for its list, with no fallback: the connection test.
func Probe(ctx context.Context, d Deps, p string) ([]Model, error) {
	prov, ok := apiloop.Lookup(p)
	if !ok {
		return nil, fmt.Errorf("unknown provider %q", p)
	}
	key := ""
	if prov.Service != "" {
		if key = strings.TrimSpace(d.Key(prov.Service)); key == "" && p != "openrouter" {
			return nil, errNoKey{fmt.Errorf("no %s key; store one with: smithy auth set %s", p, prov.Service)}
		}
	}
	h := http.Header{}
	base := strings.TrimRight(prov.BaseURL, "/")
	var u string
	switch prov.Protocol {
	case apiloop.ProtoAnthropic:
		u = base + "/v1/models?limit=1000"
		h.Set("X-Api-Key", key)
		h.Set("Anthropic-Version", "2023-06-01")
	case apiloop.ProtoGemini:
		u = base + "/v1beta/models?pageSize=1000"
		h.Set("X-Goog-Api-Key", key)
	default:
		u = base + "/models"
		if key != "" {
			h.Set("Authorization", "Bearer "+key)
		}
	}
	b, err := d.Get(ctx, u, h)
	if err != nil {
		return nil, err
	}
	var f struct {
		Data []struct {
			ID             string `json:"id"`
			Name           string `json:"name"`
			Display        string `json:"display_name"`
			ContextLength  int64  `json:"context_length"`
			MaxInputTokens int64  `json:"max_input_tokens"`
			Pricing        *struct {
				Prompt     string `json:"prompt"`
				Completion string `json:"completion"`
			} `json:"pricing"`
		} `json:"data"`
		Models []struct {
			Name            string   `json:"name"`
			Display         string   `json:"displayName"`
			Methods         []string `json:"supportedGenerationMethods"`
			InputTokenLimit int64    `json:"inputTokenLimit"`
		} `json:"models"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("%s models: %w", p, err)
	}
	out := []Model{}
	for _, m := range f.Data {
		if m.ID == "" {
			continue
		}
		capacity := m.ContextLength
		if capacity <= 0 {
			capacity = max(0, m.MaxInputTokens)
		}
		x := Model{ID: m.ID, Name: m.Display, ContextWindow: capacity}
		if p == "openrouter" {
			x.Name = m.Name
		}
		if m.Pricing != nil {
			x.InPerM, x.OutPerM = perM(m.Pricing.Prompt), perM(m.Pricing.Completion)
		}
		out = append(out, x)
	}
	for _, m := range f.Models {
		if id, ok := strings.CutPrefix(m.Name, "models/"); ok && slices.Contains(m.Methods, "generateContent") {
			out = append(out, Model{ID: id, Name: m.Display, ContextWindow: max(0, m.InputTokenLimit)})
		}
	}
	if p != "anthropic" && p != "openrouter" {
		slices.SortFunc(out, func(a, b Model) int { return strings.Compare(a.ID, b.ID) })
	}
	return out, nil
}

func perM(s string) *float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < 0 {
		return nil
	}
	v *= 1e6
	return &v
}

var (
	locksMu sync.Mutex
	locks   = map[string]*sync.Mutex{}
)

func lock(agent string) *sync.Mutex {
	locksMu.Lock()
	defer locksMu.Unlock()
	if locks[agent] == nil {
		locks[agent] = &sync.Mutex{}
	}
	return locks[agent]
}

func cacheFile(d Deps, agent string) string {
	return filepath.Join(d.Dir, url.PathEscape(strings.ReplaceAll(agent, ":", "-"))+".json")
}

func Cached(d Deps, agent string) (List, bool) {
	if !validAgent.MatchString(agent) {
		return List{}, false
	}
	var l List
	b, err := os.ReadFile(cacheFile(d, agent))
	if err != nil || json.Unmarshal(b, &l) != nil || l.Agent != agent {
		return List{}, false
	}
	return l, true
}

// Get is agent's cached list, fetched anew when refresh is set, the cache is missing or a day
// old. A failed fetch keeps the cached list and says why in Error.
func Get(ctx context.Context, d Deps, agent string, refresh bool) List {
	mu := lock(agent)
	mu.Lock()
	defer mu.Unlock()
	cached, have := Cached(d, agent)
	if have && !refresh && (len(cached.Models) > 0 || (agent != "codex" && agent != "grok")) && d.Now().Sub(cached.Fetched) < MaxAge && d.Now().Sub(cached.Fetched) >= 0 {
		return cached
	}
	d.Refresh = refresh
	l, err := Discover(ctx, d, agent)
	if err != nil {
		if have {
			cached.Error = err.Error()
			return cached
		}
		l.Error = err.Error()
		return l
	}
	if b, err := json.Marshal(l); err == nil && os.MkdirAll(d.Dir, 0o700) == nil {
		tmp := cacheFile(d, agent) + ".tmp"
		if os.WriteFile(tmp, b, 0o600) == nil {
			_ = os.Rename(tmp, cacheFile(d, agent))
		}
	}
	return l
}
