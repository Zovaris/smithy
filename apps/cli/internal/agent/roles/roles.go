// Package roles is the model each kind of work runs on, as an ordered chain per role: the primary
// entry first, then the fallbacks smithy moves to when an entry hits a usage limit, a quota or an
// auth error. An entry is <agent>:<model> (an agent CLI or a custom provider), an agent alone (its
// own default model) or session (the session's own agent and model). See docs/adr/0019.
package roles

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/catalog"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/harness"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/pool"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

// Names are the roles, in the order the settings show them.
var Names = config.RoleNames

// Meaning is what each role picks the model for.
var Meaning = map[string]string{
	"main":      "new sessions",
	"cheap":     "cheap workers (smithy agent --role cheap)",
	"strong":    "strong workers (smithy agent --role strong)",
	"decisions": "smithy consult, the model that settles decisions",
	"btw":       "/btw side questions",
}

// Key is the setting that holds role's chain.
func Key(role string) string { return "roles." + role }

// Valid reports whether role is one of Names.
func Valid(role string) bool {
	for _, n := range Names {
		if n == role {
			return true
		}
	}
	return false
}

// Session is the entry that means the session's own agent and model.
const Session = "session"

// Entry is one link of a chain. Agent is a CLI name, a provider name, acp:<cli>, api:<p>/<m> or
// session; Model is "" for the agent's own default.
type Entry struct{ Agent, Model string }

func (e Entry) String() string {
	if e.Model == "" {
		return e.Agent
	}
	return e.Agent + ":" + e.Model
}

var (
	agentRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)
	modelRe = regexp.MustCompile(`^[A-Za-z0-9._:/@+-]{1,128}$`)
	apiRe   = regexp.MustCompile(`^(api:[A-Za-z0-9._/@+-]{1,160}|acp:[a-z][a-z0-9_-]{0,63})$`)
)

// Parse reads one entry.
func Parse(s string) (Entry, error) {
	s = strings.TrimSpace(s)
	if s == Session {
		return Entry{Agent: Session}, nil
	}
	if apiRe.MatchString(s) {
		return Entry{Agent: s}, nil
	}
	a, m, hasModel := strings.Cut(s, ":")
	if !agentRe.MatchString(a) {
		return Entry{}, fmt.Errorf("bad entry %q: <agent>:<model>, <agent> or session (agent: lowercase letters, digits, - and _)", s)
	}
	if a == Session {
		return Entry{}, fmt.Errorf("bad entry %q: session takes no model", s)
	}
	if hasModel && (!modelRe.MatchString(m) || strings.HasPrefix(m, "-")) {
		return Entry{}, fmt.Errorf("bad entry %q: the model takes letters, digits and ._:/@+- only, not starting with -", s)
	}
	return Entry{Agent: a, Model: m}, nil
}

// ParseChain reads a comma list of entries; empty items are skipped.
func ParseChain(s string) ([]Entry, error) {
	var c []Entry
	for _, p := range strings.Split(s, ",") {
		if strings.TrimSpace(p) == "" {
			continue
		}
		e, err := Parse(p)
		if err != nil {
			return nil, err
		}
		c = append(c, e)
	}
	return c, nil
}

// Format is the chain as the setting stores it.
func Format(c []Entry) string {
	s := make([]string, len(c))
	for i, e := range c {
		s[i] = e.String()
	}
	return strings.Join(s, ",")
}

// Source reads one setting: its value and whether it is set.
type Source func(key string) (string, bool)

// Chain is role's chain in the current harness: roles.<role> when set, else the older keys it
// replaces (see ChainIn).
func Chain(role string, get Source) []Entry {
	return ChainIn(role, get, func() string { h, _ := harness.Detect(); return h })
}

// ChainIn is Chain with the harness given. With roles.<role> unset the older keys still count:
// main is session.agent + session.model, cheap and strong models.<harness>.<tier>, decisions the
// judge tier else strong, btw is btw.model else session. An empty chain means the agent's default.
func ChainIn(role string, get Source, h func() string) []Entry {
	if v, ok := get(Key(role)); ok && strings.TrimSpace(v) != "" {
		if c, err := ParseChain(v); err == nil && len(c) > 0 {
			return c
		}
	}
	switch role {
	case "main":
		if a, _ := get("session.agent"); a != "" {
			m, _ := get("session.model")
			return []Entry{{Agent: a, Model: m}}
		}
	case "cheap", "strong", "decisions":
		hh := h()
		tiers := []string{role}
		if role == "decisions" {
			tiers = []string{"judge", "strong"}
		}
		for _, t := range tiers {
			if m, ok := get("models." + hh + "." + t); ok && m != "" {
				return []Entry{{Agent: TierOwner(hh), Model: m}}
			}
		}
	case "btw":
		if v, ok := get("btw.model"); ok && strings.TrimSpace(v) != "" {
			if e, err := Parse(v); err == nil {
				return []Entry{e}
			}
		}
		return []Entry{{Agent: Session}}
	}
	return nil
}

// TierOwner is the CLI whose models a models.<harness>.<tier> setting names.
func TierOwner(h string) string {
	if strings.HasPrefix(h, "claude-") {
		return "claude"
	}
	for _, a := range catalog.Known {
		if a.Tier == h {
			return a.Name
		}
	}
	return h
}

// Provider is a custom model service an agent CLI reaches instead of its vendor's: a base URL in
// provider.<name>.url and a key in smithy's auth store under KeyService(name), never in a setting.
type Provider struct{ Name, URL, Harness string }

// KeyService is the auth store service (smithy auth set) that holds provider name's key.
func KeyService(name string) string { return "provider-" + name }

// LookupProvider is the CLI gateway name when provider.<name>.url is set, name is not a CLI and the
// provider is no API provider (a protocol set without harness: those run as api:<name>/<model>).
func LookupProvider(name string, get Source) (Provider, bool) {
	if _, cli := catalog.Lookup(name); cli || !agentRe.MatchString(name) {
		return Provider{}, false
	}
	u, ok := get("provider." + name + ".url")
	if !ok || strings.TrimSpace(u) == "" {
		return Provider{}, false
	}
	h, _ := get("provider." + name + ".harness")
	if proto, _ := get("provider." + name + ".protocol"); proto != "" && h == "" {
		return Provider{}, false
	}
	if h == "" {
		h = "claude"
	}
	return Provider{Name: name, URL: strings.TrimSpace(u), Harness: h}, true
}

// Env is what the provider's harness needs to reach it with key. Only claude takes a custom
// Anthropic-compatible endpoint from the environment (ANTHROPIC_BASE_URL with the key as
// ANTHROPIC_AUTH_TOKEN, the user's own login and API key blanked so they never reach it).
func (p Provider) Env(key string) ([]string, error) {
	if p.Harness != "claude" {
		return nil, fmt.Errorf("provider %s: harness %s can't take a custom endpoint; only claude can (docs/model-roles.md)", p.Name, p.Harness)
	}
	if strings.TrimSpace(key) == "" {
		return nil, fmt.Errorf("provider %s has no key: smithy auth set %s", p.Name, KeyService(p.Name))
	}
	u, err := url.Parse(p.URL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, fmt.Errorf("provider %s: url must be http(s)://host…", p.Name)
	}
	if u.Scheme == "http" && !config.Loopback(u.Hostname()) {
		return nil, fmt.Errorf("provider %s: plain http only on this machine (127.0.0.1, localhost); use https", p.Name)
	}
	return []string{"ANTHROPIC_BASE_URL=" + p.URL, "ANTHROPIC_AUTH_TOKEN=" + key, "ANTHROPIC_API_KEY=", "CLAUDE_CODE_OAUTH_TOKEN="}, nil
}

// ProviderEnv is the env var `smithy agent` reads to run its CLI through a provider.
const ProviderEnv = "SMITHY_PROVIDER"

// Resolve is the CLI an entry runs and the provider it goes through ("" for the vendor's own).
func Resolve(e Entry, get Source) (cli, provider string) {
	if p, ok := LookupProvider(e.Agent, get); ok {
		return p.Harness, p.Name
	}
	return e.Agent, ""
}

// FakeEnv names agents whose entries count as limited before they run: a comma list, for trying a
// chain's fallback without spending a real limit.
const FakeEnv = "SMITHY_FAKE_LIMIT"

// Faked reports whether FakeEnv names e's agent.
func Faked(e Entry) bool {
	for _, a := range strings.Split(os.Getenv(FakeEnv), ",") {
		if a = strings.TrimSpace(a); a != "" && a == e.Agent {
			return true
		}
	}
	return false
}

var (
	ansiRe  = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	authRe  = regexp.MustCompile(`(?i)(invalid[ _-]?(x-)?api[ _-]?key|authentication_error|\b401\b.*unauthori[sz]ed|unauthori[sz]ed.*\b401\b|not logged in|please run /login|oauth token (has )?expired|invalid_api_key)`)
	quotaRe = regexp.MustCompile(`(?i)(insufficient_quota|quota exceeded|exceeded your current quota|credit balance is too low|billing_hard_limit)`)
	httpRe  = regexp.MustCompile(`^smithy agent: HTTP (\d{3})\b`)
)

// StatusFailover is the reason an API entry's HTTP status moves a chain on: a rejected key (401,
// 403), no credit (402) or a rate limit that outlasted the loop's retries (429).
func StatusFailover(code int) (reason string, ok bool) {
	switch code {
	case 401, 403:
		return "auth", true
	case 402:
		return "quota", true
	case 429:
		return "usage limit", true
	}
	return "", false
}

// Failover reads a finished run's log: a usage limit (the pool's own detection), a quota or an
// auth error means the next entry should run. Only a failed run counts (rc != 0, or claude's
// is_error result), and only its last lines, so a log that merely mentions a limit does not.
func Failover(kind, log string, rc int) (reason string, ok bool) {
	if _, hit := pool.Detect(log, kind, rc, time.Now()); hit {
		return "usage limit", true
	}
	if rc == 0 {
		return "", false
	}
	b, err := os.ReadFile(log)
	if err != nil {
		return "", false
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	for i := len(lines) - 1; i >= 0 && i >= len(lines)-8; i-- {
		l := strings.TrimSpace(ansiRe.ReplaceAllString(lines[i], ""))
		if strings.HasPrefix(l, "{") && kind == "claude" && !strings.Contains(l, `"is_error":true`) {
			continue
		}
		if !errorLine(l) {
			continue
		}
		if m := httpRe.FindStringSubmatch(l); m != nil {
			code, _ := strconv.Atoi(m[1])
			if why, ok := StatusFailover(code); ok {
				return why, true
			}
		}
		switch {
		case quotaRe.MatchString(l):
			return "quota", true
		case authRe.MatchString(l):
			return "auth", true
		}
	}
	return "", false
}

// errorLine is a line a CLI prints for its own failure, not output that quotes one.
func errorLine(l string) bool {
	low := strings.ToLower(l)
	return strings.HasPrefix(low, "error") || strings.HasPrefix(low, "fatal") || strings.HasPrefix(l, "{") ||
		strings.Contains(low, `"type":"error"`) || strings.HasPrefix(low, "smithy agent:")
}

// Tried is one entry that failed and why.
type Tried struct {
	Entry  Entry
	Reason string
}

// Exhausted is the error once every entry of role's chain failed, naming each.
func Exhausted(role string, tried []Tried) error {
	s := make([]string, len(tried))
	for i, t := range tried {
		s[i] = t.Entry.String() + " (" + t.Reason + ")"
	}
	return errors.New("role " + role + ": every entry failed: " + strings.Join(s, ", "))
}

// Note is the line a fallback shows in the transcript, the log and the event.
func Note(role string, from, to Entry, reason string) string {
	return fmt.Sprintf("%s %s → using %s (role %s)", from.Agent, reason, to, role)
}
