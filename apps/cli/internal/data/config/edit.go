package config

import (
	"fmt"
	"math"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var enums = map[string][]string{
	"tasks.location":               {"repo", "local", "board"},
	"tasks.commit":                 {"true", "false"},
	"tasks.ignore":                 {"gitignore", "exclude"},
	"warden.merge":                 {"ask", "auto", "manual"},
	"warden.cleanup":               {"auto", "ask"},
	"warden.mode":                  {"smelt fast", "smelt normal", "smelt full", "plain"},
	"agent.effort":                 {"low", "medium"},
	"agent.permissions":            {"default", "bypass"},
	"auto.mode":                    {"labeled", "all"},
	"git.verify_signatures":        {"off", "warn", "require"},
	"auto.sandbox":                 {"off", "native"},
	"tend.daemon":                  {"off", "watch", "fix"},
	"daemon.mode":                  {"attached", "linger", "persistent"},
	"remote.tailnet":               {"on", "off"},
	"notify.style":                 {"emoji", "plain"},
	"auto.merge":                   {"manual", "auto", "main"},
	"you.talk":                     Talks,
	"ui.theme":                     {"steel", "frost", "plum", "moss", "dune", "dusk", "rose", "flexoki", "tinta"},
	"ui.transparency":              {"auto", "on", "off"},
	"ui.images":                    {"hover", "inline"},
	"session.auto_compact_percent": AutoCompactPercents,
	"ui.home_art":                  {"random", "off", "0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13", "14", "15", "16", "17", "18", "19"},
}

var bools = map[string]bool{"auto.enabled": true, "auto.paused": true, "tend.offered": true, "you.asked": true, "auto.retry_stronger": true, "auto.sandbox_weaker_net": true, "decide.enabled": true, "guard.enabled": true, "agent.code_mode": true, "ui.reduce_motion": true, "ui.sounds": true, "ui.sounds_needs": true, "ui.sounds_done": true, "ui.sounds_failed": true, "ui.sounds_bot": true, "ui.splash": true, "ui.agent_tabs": true, "board.linear_sync": true, "session.auto_compact": true, "kit.mcp": true, "daemon.socket": true, "files.show_sensitive": true,
	"ci.none": true, "git.worktree_auto_remove": true, "remote.tailnet_ephemeral": true}

var numbers = map[string]bool{"warden.max": true, "warden.stuck_minutes": true, "ask.timeout": true, "agent.timeout": true,
	"watch.every": true, "watch.max": true, "decide.timeout": true, "auto.max_per_day": true, "session.max": true, "auto.every": true, "auto.session_hours": true,
	"auto.max_cost_per_day": true, "session.goal_max_turns": true, "session.goal_max_cost": true, "schedule.grace": true, "ui.home_art_vis": true, "ui.sounds_volume": true, "ui.transparency_level": true,
	"usage.interval": true, "usage.timeout": true}

// decimals are read with ParseFloat; the other numbers with Atoi.
var decimals = map[string]bool{"auto.max_cost_per_day": true, "session.goal_max_cost": true, "watch.every": true, "watch.max": true, "auto.session_hours": true,
	"warden.stuck_minutes": true, "agent.timeout": true, "ask.timeout": true}

// Span is what a whole number may be: from Min to Max (0: no top), and 0 too when Zero.
type Span struct {
	Min, Max int
	Zero     bool
}

// spans are the whole numbers the code only takes within limits; the settings screens step inside them.
var spans = map[string]Span{
	"session.max": {Min: 20, Max: 100}, "auto.max_per_day": {Min: 50, Max: 200, Zero: true},
	"warden.max": {Min: 1}, "auto.every": {Min: 1}, "schedule.grace": {Min: 1},
	"usage.interval": {Min: 1, Max: 1440}, "usage.timeout": {Min: 1, Max: 120},
	"ui.home_art_vis": {Max: 100}, "ui.sounds_volume": {Max: 100}, "ui.transparency_level": {Min: 40, Max: 95},
}

// SpanOf is what key's number may be; the zero Span is any number from 0.
func SpanOf(key string) Span { return spans[key] }

// check says why n is outside s, nil when it is not.
func (s Span) check(key, value string) error {
	n, err := strconv.Atoi(value)
	if err == nil && (n >= s.Min && (s.Max == 0 || n <= s.Max) || n == 0 && s.Zero) {
		return nil
	}
	switch {
	case s.Zero:
		return fmt.Errorf("%s must be 0 (no daily limit) or a whole number from %d to %d, got %q", key, s.Min, s.Max, value)
	case s.Max > 0:
		return fmt.Errorf("%s must be a whole number from %d to %d, got %q", key, s.Min, s.Max, value)
	case s.Min > 0:
		return fmt.Errorf("%s must be a whole number of at least %d, got %q", key, s.Min, value)
	}
	return fmt.Errorf("%s must be a non-negative whole number, got %q", key, value)
}

var lists = map[string]bool{"kit.skills_off": true, "route.domain": true, "watch.events": true, "tend.watch": true, "auto.sources": true, "auto.statuses": true, "auto.spec_statuses": true, "auto.sandbox_domains": true, "guard.fetch_block": true, "guard.fetch_allow": true, "notify.kinds": true,
	"linear.team": true, "linear.project": true, "linear.states": true, "you.accounts": true}

var (
	chainEntryRe = regexp.MustCompile(`^(session|api:[A-Za-z0-9._/@+-]{1,160}|acp:[a-z][a-z0-9_-]{0,63}|[a-z][a-z0-9_-]{0,63}(:[A-Za-z0-9._:/@+][A-Za-z0-9._:/@+-]{0,127})?)$`)
	providerRe   = regexp.MustCompile(`^provider\.([a-z][a-z0-9_-]{0,63})\.(url|harness|protocol|models)$`)
	modelIDRe    = regexp.MustCompile(`^[A-Za-z0-9._:/@+][A-Za-z0-9._:/@+-]{0,127}$`)
)

// ProviderProtocols are the wire protocols a custom API provider may speak.
var ProviderProtocols = []string{"openai", "anthropic"}

// ProviderNames are the custom providers the user's settings file names (provider.<name>.*),
// sorted. Only the user's file: a repo's settings never add a provider a key could be sent to.
func ProviderNames() []string {
	m, err := loadFile(UserFile())
	if err != nil {
		return nil
	}
	ps, _ := m["provider"].(map[string]any)
	var out []string
	for n, v := range ps {
		if _, ok := v.(map[string]any); ok && providerRe.MatchString("provider."+n+".url") {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// normalizeChain checks a roles.<role> value: a comma list of <agent>:<model>, <agent> or session
// (the grammar apps/cli/internal/agent/roles parses).
// RoleNames are the roles a roles.<name> setting can name, in the order the settings show them.
var RoleNames = []string{"main", "btw"}

func normalizeChain(key, value string) (string, string, error) {
	if !slices.Contains(RoleNames, strings.TrimPrefix(key, "roles.")) {
		return "", "", fmt.Errorf("%s: unknown role; the roles are %s", key, strings.Join(RoleNames, ", "))
	}
	var parts []string
	for _, p := range strings.Split(value, ",") {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		if !chainEntryRe.MatchString(p) || strings.HasPrefix(p, "session:") {
			return "", "", fmt.Errorf("%s: bad entry %q: <agent>:<model>, <agent> or session, comma separated", key, p)
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, ","), "", nil
}

// normalizeProvider checks provider.<name>.url, .protocol, .models and .harness; the provider's key is
// never a setting: it lives in smithy's auth store.
func normalizeProvider(key, value string) (string, string, error) {
	m := providerRe.FindStringSubmatch(key)
	if m == nil {
		name := strings.Split(key+"..", ".")[1]
		return "", "", fmt.Errorf("%s: a provider takes only url, protocol, models and harness settings; its key goes in smithy auth set provider-%s", key, name)
	}
	v := strings.TrimSpace(value)
	switch m[2] {
	case "protocol":
		v = strings.ToLower(v)
		if !slices.Contains(ProviderProtocols, v) {
			return "", "", fmt.Errorf("%s must be openai or anthropic, got %q", key, value)
		}
		return v, "", nil
	case "models":
		var ids []string
		for _, id := range strings.Split(v, ",") {
			if id = strings.TrimSpace(id); id == "" {
				continue
			}
			if !modelIDRe.MatchString(id) {
				return "", "", fmt.Errorf("%s: bad model %q (letters, digits and ._:/@+- only)", key, id)
			}
			ids = append(ids, id)
		}
		return strings.Join(ids, ","), "", nil
	}
	if m[2] == "harness" {
		if v != "claude" {
			return "", "", fmt.Errorf("%s: only claude takes a custom provider (docs/roster.md)", key)
		}
		return v, "", nil
	}
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		return "", "", fmt.Errorf("%s must be an http(s)://host… URL with no user or password in it", key)
	}
	if u.RawQuery != "" || u.ForceQuery || strings.Contains(v, "#") {
		return "", "", fmt.Errorf("%s takes no ?query or #fragment: a key in the URL would show in settings; set it with smithy auth set provider-%s", key, m[1])
	}
	if u.Scheme == "http" && !Loopback(u.Hostname()) {
		return "", "", fmt.Errorf("%s: plain http only on this machine (127.0.0.1, localhost); use https", key)
	}
	return v, "", nil
}

// Loopback reports whether host is this machine (localhost or a loopback IP), the only place a
// provider may be reached over plain http.
func Loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// KindOf is the input a key takes: bool, enum (with its options), number, list (comma) or text.
func KindOf(key string) (string, []string) {
	switch {
	case bools[key]:
		return "bool", []string{"true", "false"}
	case enums[key] != nil:
		return "enum", enums[key]
	case numbers[key]:
		return "number", nil
	case key == ContextLimitKey:
		return "enum", append([]string{"default"}, ContextSteps...)
	case lists[key], strings.HasPrefix(key, "roles."), key == ContextLimitProvidersKey, key == ContextLimitModelsKey:
		return "list", nil
	}
	return "text", nil
}

// Secret reports a key whose value is a secret itself; *.key_env keys hold a variable's name, not a secret.
func Secret(key string) bool {
	last := key[strings.LastIndex(key, ".")+1:]
	for _, w := range []string{"token", "secret", "password", "api_key", "apikey"} {
		if strings.Contains(strings.ToLower(last), w) {
			return true
		}
	}
	return false
}

// AutoArchiveKey archives sessions idle for that long: off, or a number of days (10d, 30).
const AutoArchiveKey = "sessions.auto_archive"

// ArchiveDays reads sessions.auto_archive: "", off (0) or a whole number of days, with or without
// a trailing d.
func ArchiveDays(v string) (int, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" || v == "off" {
		return 0, nil
	}
	n, err := strconv.Atoi(strings.TrimSuffix(v, "d"))
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s must be off or a number of days like 10d, 15d, 30d or 45, got %q", AutoArchiveKey, v)
	}
	return n, nil
}

// IdleCompactKey compacts a conversation that sat unused that long: off, or a number of minutes (30m, 15).
const IdleCompactKey = "session.idle_compact"

// IdleCompactMinutes reads session.idle_compact: off (0) or a whole number of minutes, with or
// without a trailing m; empty is the default, 30.
func IdleCompactMinutes(v string) (int, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	switch v {
	case "":
		return 30, nil
	case "off":
		return 0, nil
	}
	n, err := strconv.Atoi(strings.TrimSuffix(v, "m"))
	if err != nil || n < 1 || n > 10080 {
		return 0, fmt.Errorf("%s must be off or a number of minutes like 15m, 30m or 40, got %q", IdleCompactKey, v)
	}
	return n, nil
}

// typed checks value against the key's kind and returns its saved form.
func typed(key, value string) (string, error) {
	v := strings.TrimSpace(value)
	if key == AutoArchiveKey {
		n, err := ArchiveDays(v)
		if err != nil {
			return "", err
		}
		if n == 0 {
			return "off", nil
		}
		return strconv.Itoa(n) + "d", nil
	}
	if key == IdleCompactKey {
		if strings.TrimSpace(v) == "" {
			return "30m", nil
		}
		n, err := IdleCompactMinutes(v)
		if err != nil {
			return "", err
		}
		if n == 0 {
			return "off", nil
		}
		return strconv.Itoa(n) + "m", nil
	}
	kind, opts := KindOf(key)
	switch kind {
	case "bool":
		switch strings.ToLower(v) {
		case "true", "false":
			return strings.ToLower(v), nil
		}
		return "", fmt.Errorf("%s must be true or false, got %q", key, value)
	case "enum":
		for _, o := range opts {
			if strings.EqualFold(v, o) {
				return o, nil
			}
		}
		return "", fmt.Errorf("%s must be one of %s, got %q", key, strings.Join(opts, ", "), value)
	case "number":
		if decimals[key] {
			if f, err := strconv.ParseFloat(v, 64); err != nil || f < 0 || math.IsNaN(f) || math.IsInf(f, 0) {
				return "", fmt.Errorf("%s must be a non-negative number, got %q", key, value)
			}
			return v, nil
		}
		if err := spans[key].check(key, v); err != nil {
			return "", err
		}
		return v, nil
	case "list":
		var parts []string
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				parts = append(parts, p)
			}
		}
		return strings.Join(parts, ","), nil
	}
	return value, nil
}

// scopeFile is the file `smithy config set` writes: the user's, or with repo this repo's .smithy/config.json.
func scopeFile(repo bool) (string, error) {
	if !repo {
		return UserFile(), nil
	}
	file := RepoFile()
	if file == "" {
		return "", fmt.Errorf("not in a git repo")
	}
	return file, nil
}

// Apply validates and saves key = value in the user's or the repo's file, the path `smithy config set`
// takes; it returns the file, the saved value and a note for the user.
func Apply(repo bool, key, value string) (file, saved, note string, err error) {
	if err = ValidKey(key); err != nil {
		return
	}
	if repo && UserOnly(key) {
		err = fmt.Errorf("%s is read from your user settings only, so a repo can't send your keys elsewhere or pick who drives your agents: drop --repo", key)
		return
	}
	if !repo && RepoOnly(key) {
		err = fmt.Errorf("%s belongs to one repo and is never read from your user settings: run smithy config set --repo %s … in that repo", key, key)
		return
	}
	if file, err = scopeFile(repo); err != nil {
		return
	}
	if saved, note, err = Normalize(key, value); err != nil {
		return
	}
	if err = statusClash(key, saved); err != nil {
		return
	}
	if err = Set(file, key, saved); err == nil && !repo && Linked != nil {
		_, _, err = Linked(key)
	}
	return
}

// StatusClash refuses a status with two jobs in auto mode: one that asks for a spec or holds it for
// review must never be one that approves the build, nor may a written spec move back to where it is
// written again. Names compare ignoring case.
func StatusClash(statuses, spec []string, review string) error {
	in := func(l []string, n string) bool {
		return slices.ContainsFunc(l, func(x string) bool { return strings.EqualFold(x, n) })
	}
	for _, n := range spec {
		if in(statuses, n) {
			return fmt.Errorf("status %q is in both auto.statuses (builds) and auto.spec_statuses (writes a spec): keep it in one", n)
		}
	}
	switch {
	case review == "":
	case in(statuses, review):
		return fmt.Errorf("auto.spec_review_status %q is in auto.statuses, so a written spec would build with nobody's approval: use another status", review)
	case in(spec, review):
		return fmt.Errorf("auto.spec_review_status %q is in auto.spec_statuses, so a written spec would be written again: use another status", review)
	}
	return nil
}

// statusClash is StatusClash with key about to become value.
func statusClash(key, value string) error {
	if key != "auto.statuses" && key != "auto.spec_statuses" && key != "auto.spec_review_status" {
		return nil
	}
	get := func(k string) string {
		if k == key {
			return value
		}
		return Get(k, "")
	}
	return StatusClash(CommaList(get("auto.statuses")), CommaList(get("auto.spec_statuses")), strings.TrimSpace(get("auto.spec_review_status")))
}

// CommaList splits a comma list setting, without blanks.
func CommaList(v string) []string {
	var out []string
	for _, x := range strings.Split(v, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// Linked keeps settings that name one choice in step after key changed in the user's file
// (roles.LinkMain: roles.main and session.agent/session.model); nil does nothing.
var Linked func(key string) (now, was string, err error)

// Remove unsets key in the user's or the repo's file, the path `smithy config unset` takes.
func Remove(repo bool, key string) (string, bool, error) {
	if err := ValidKey(key); err != nil {
		return "", false, err
	}
	file, err := scopeFile(repo)
	if err != nil {
		return "", false, err
	}
	found, err := Unset(file, key)
	if err == nil && found && !repo && Linked != nil {
		_, _, err = Linked(key)
	}
	return file, found, err
}

// OwnerOnly reports a key only this machine's daemon token changes: it decides who reaches the
// daemon, where a stored key goes, what the agents' guard, sandbox and kit allow, which commands
// run, whether secrets show, how many sessions and auto runs go at once, auto merges, or where
// notifications go. The settings API and the MCP config_set tool both refuse it.
func OwnerOnly(key string) bool {
	switch key {
	case "daemon.allow", "daemon.origins", "daemon.listen", "daemon.trusted_proxies", "daemon.port", "daemon.socket", "files.show_sensitive",
		"session.max", "auto.max_per_day", "auto.merge", "agent.permissions":
		return true
	}
	if strings.HasPrefix(key, "notify.") && slices.ContainsFunc([]string{".chat", ".url", ".webhook", ".channel", ".to"}, func(s string) bool { return strings.HasSuffix(key, s) }) {
		return true
	}
	for _, p := range []string{"remote.", "guard.", "kit.", "auto.sandbox", "stack."} {
		if strings.HasPrefix(key, p) {
			return true
		}
	}
	if UserOnly(key) && !channelKey(key) && !Personal(key) || key == ChannelsKey || strings.HasPrefix(key, ChannelsKey+".") ||
		strings.HasPrefix(key, "connect.") && strings.HasSuffix(key, ".users") {
		return true
	}
	for _, k := range append(slices.Clone(Known), Setting{Key: "provider.x.url"}, Setting{Key: "usage.x"}, Setting{Key: "connect.x.users"}) {
		if strings.HasPrefix(k.Key, key+".") {
			return true
		}
	}
	return false
}

// OwnerOnlyError is the refusal for an OwnerOnly key.
func OwnerOnlyError(key string) error {
	return fmt.Errorf("%s decides who reaches this daemon or what its agents may do: this needs this machine's daemon token", key)
}
