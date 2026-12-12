// Package roster is the user's models and the work each may do: every model has one tier
// (cheap < mid < strong < top) and a set of roles, and work is resolved by role and minimum tier on any
// harness. It lives in config.json under roster; built-in roles exist without any config.
package roster

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"
)

// Tier is a model's one ordinal axis.
type Tier string

const (
	Cheap  Tier = "cheap"
	Mid    Tier = "mid"
	Strong Tier = "strong"
	Top    Tier = "top"
)

// Tiers are the tiers, cheapest first. A top model only ever serves the decide role.
var Tiers = []Tier{Cheap, Mid, Strong, Top}

// Rank is t's place in Tiers, -1 when t is no tier.
func (t Tier) Rank() int { return slices.Index(Tiers, t) }

// ParseTier reads a tier name.
func ParseTier(s string) (Tier, error) {
	t := Tier(strings.TrimSpace(s))
	if t.Rank() < 0 {
		return "", fmt.Errorf("unknown tier %q (cheap, mid, strong, top)", s)
	}
	return t, nil
}

const (
	Orchestrate = "orchestrate"
	Plan        = "plan"
	Build       = "build"
	Test        = "test"
	Review      = "review"
	Explore     = "explore"
	Docs        = "docs"
	Decide      = "decide"
	Watch       = "watch"
)

// BuiltIns are the roles that exist without config, in the order lists show them.
var BuiltIns = []string{Orchestrate, Plan, Build, Test, Review, Explore, Docs, Decide, Watch}

// Role is what a role may spawn, the tools it may use (empty: the harness's own) and what it is for.
type Role struct {
	Spawn []string `json:"spawn"`
	Tools []string `json:"tools,omitempty"`
	About string   `json:"about,omitempty"`
}

func builtIns() map[string]Role {
	return map[string]Role{
		Orchestrate: {Spawn: []string{Plan, Build, Test, Review, Explore, Docs, Decide, Watch}, About: "splits work and hands it out"},
		Plan:        {Spawn: []string{Explore}, About: "writes specs and task files"},
		Build:       {Spawn: []string{Explore, Test}, About: "writes code test-first"},
		Test:        {Spawn: []string{Explore}, About: "writes and runs tests"},
		Review:      {Spawn: []string{Explore}, About: "reviews diffs against the criteria"},
		Explore:     {Spawn: []string{}, About: "reads and searches, read-only"},
		Docs:        {Spawn: []string{Explore}, About: "writes docs"},
		Decide:      {Spawn: []string{}, About: "settles decisions (smithy consult)"},
		Watch:       {Spawn: []string{}, About: "waits on events and interprets them"},
	}
}

// IsBuiltIn reports whether name is a built-in role.
func IsBuiltIn(name string) bool { return slices.Contains(BuiltIns, name) }

// Limits cap the agent tree.
type Limits struct {
	MaxDepth   int `json:"max_depth"`
	MaxRunning int `json:"max_running"`
}

// DefaultLimits are the limits with nothing set.
var DefaultLimits = Limits{MaxDepth: 3, MaxRunning: 20}

// MinDepth and TopDepth bound limits.max_depth.
const (
	MinDepth = 1
	TopDepth = 5
)

// Entry is one model of the roster. ID is <harness>:<provider>/<model>[#effort]; Harness,
// Provider, Model and Effort are read from it.
type Entry struct {
	ID       string   `json:"id"`
	Tier     Tier     `json:"tier"`
	Roles    []string `json:"roles,omitempty"`
	Fallback []string `json:"fallback,omitempty"`
	Harness  string   `json:"-"`
	Provider string   `json:"-"`
	Model    string   `json:"-"`
	Effort   string   `json:"-"`
}

// CLIModel is the model name the entry's CLI takes: provider/model for opencode, which routes by
// provider, the model alone for the others.
func (e Entry) CLIModel() string {
	if e.Harness == "opencode" {
		return e.Provider + "/" + e.Model
	}
	return e.Model
}

// Roster is the whole setting. Present is false when config.json has no roster (built-ins only).
type Roster struct {
	Limits  Limits          `json:"limits"`
	Models  []Entry         `json:"models"`
	Roles   map[string]Role `json:"roles"`
	Present bool            `json:"-"`
}

var (
	idRe   = lazyre.Lazy(`^([a-z][a-z0-9_-]{0,63}):([A-Za-z0-9._-]{1,64})/([A-Za-z0-9._:/@+-]{1,128}?)(?:#([a-z]{1,16}))?$`)
	roleRe = lazyre.Lazy(`^[a-z][a-z0-9-]{0,31}$`)
)

// ParseID reads <harness>:<provider>/<model>[#effort] into an Entry with those fields set.
func ParseID(id string) (Entry, error) {
	m := idRe.FindStringSubmatch(id)
	if m == nil || strings.HasSuffix(id, "#") || strings.HasPrefix(m[3], "-") {
		return Entry{}, fmt.Errorf("bad model id %q: <harness>:<provider>/<model>[#effort]", id)
	}
	return Entry{ID: id, Harness: m[1], Provider: m[2], Model: m[3], Effort: m[4]}, nil
}

// Source reads one setting: its value and whether it is set. An object comes back as JSON.
type Source func(key string) (string, bool)

// Key is the setting that holds the roster.
const Key = "roster"

type rawRoster struct {
	Limits *Limits         `json:"limits"`
	Models []Entry         `json:"models"`
	Roles  map[string]Role `json:"roles"`
}

func decode(raw string) (rawRoster, error) {
	var r rawRoster
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&r); err != nil {
		return r, fmt.Errorf("roster: %v", err)
	}
	if d.More() {
		return r, errors.New("roster: trailing data")
	}
	return r, nil
}

// Validate checks a roster value: known fields and tiers, well-formed ids and role names, roles
// and fallbacks that exist, limits in range.
func Validate(raw string) error {
	_, err := parse(raw)
	return err
}

func parse(raw string) (Roster, error) {
	if !bytes.HasPrefix(bytes.TrimSpace([]byte(raw)), []byte("{")) {
		return Roster{}, errors.New("roster: must be a JSON object")
	}
	rr, err := decode(raw)
	if err != nil {
		return Roster{}, err
	}
	r := Roster{Limits: DefaultLimits, Roles: builtIns(), Present: true}
	if rr.Limits != nil {
		r.Limits = *rr.Limits
	}
	for n, role := range rr.Roles {
		if !roleRe.MatchString(n) {
			return Roster{}, fmt.Errorf("roster: bad role name %q: lowercase letters, digits and -", n)
		}
		if role.Spawn == nil {
			role.Spawn = []string{}
		}
		r.Roles[n] = role
	}
	for _, e := range rr.Models {
		p, err := ParseID(e.ID)
		if err != nil {
			return Roster{}, fmt.Errorf("roster: %v", err)
		}
		p.Tier, p.Roles, p.Fallback = e.Tier, e.Roles, e.Fallback
		r.Models = append(r.Models, p)
	}
	return r, r.check()
}

func (r Roster) check() error {
	if r.Limits.MaxDepth < MinDepth || r.Limits.MaxDepth > TopDepth {
		return fmt.Errorf("roster: limits.max_depth must be %d-%d (default %d), got %d", MinDepth, TopDepth, DefaultLimits.MaxDepth, r.Limits.MaxDepth)
	}
	if r.Limits.MaxRunning < 0 {
		return fmt.Errorf("roster: limits.max_running must be 0 or more, got %d", r.Limits.MaxRunning)
	}
	for n, role := range r.Roles {
		for _, s := range role.Spawn {
			if _, ok := r.Roles[s]; !ok {
				return fmt.Errorf("roster: role %s spawns unknown role %q", n, s)
			}
		}
	}
	seen := map[string]bool{}
	for _, e := range r.Models {
		if seen[e.ID] {
			return fmt.Errorf("roster: model %s listed twice", e.ID)
		}
		seen[e.ID] = true
		if e.Tier.Rank() < 0 {
			return fmt.Errorf("roster: model %s: unknown tier %q (cheap, mid, strong, top)", e.ID, e.Tier)
		}
		for _, n := range e.Roles {
			if _, ok := r.Roles[n]; !ok {
				return fmt.Errorf("roster: model %s: unknown role %q", e.ID, n)
			}
		}
	}
	for _, e := range r.Models {
		for _, f := range e.Fallback {
			if !seen[f] || f == e.ID {
				return fmt.Errorf("roster: model %s: fallback %q is not another roster model", e.ID, f)
			}
		}
	}
	return nil
}

// Load reads the roster from get; with none set it is the built-in roles alone (Present false).
func Load(get Source) (Roster, error) {
	raw, ok := get(Key)
	if !ok || strings.TrimSpace(raw) == "" {
		return Roster{Limits: DefaultLimits, Roles: builtIns()}, nil
	}
	return parse(raw)
}

// JSON is the roster as config.json stores it: built-in roles only when edited.
func (r Roster) JSON() ([]byte, error) {
	out := rawRoster{Limits: &r.Limits, Models: r.Models, Roles: map[string]Role{}}
	if out.Models == nil {
		out.Models = []Entry{}
	}
	def := builtIns()
	for n, role := range r.Roles {
		if d, ok := def[n]; ok && slices.Equal(d.Spawn, role.Spawn) && slices.Equal(d.Tools, role.Tools) && d.About == role.About {
			continue
		}
		out.Roles[n] = role
	}
	return json.Marshal(out)
}

// SetRole adds or edits a role.
func (r *Roster) SetRole(name string, role Role) error {
	if !roleRe.MatchString(name) {
		return fmt.Errorf("bad role name %q: lowercase letters, digits and -", name)
	}
	if role.Spawn == nil {
		role.Spawn = []string{}
	}
	if r.Roles == nil {
		r.Roles = builtIns()
	}
	old, had := r.Roles[name]
	r.Roles[name] = role
	if err := r.check(); err != nil {
		if had {
			r.Roles[name] = old
		} else {
			delete(r.Roles, name)
		}
		return err
	}
	return nil
}

// RemoveRole removes a custom role no model or role still names; built-ins stay.
func (r *Roster) RemoveRole(name string) error {
	if IsBuiltIn(name) {
		return fmt.Errorf("%s is a built-in role: edit it, it can't be removed", name)
	}
	if _, ok := r.Roles[name]; !ok {
		return fmt.Errorf("no role %q", name)
	}
	for _, e := range r.Models {
		if slices.Contains(e.Roles, name) {
			return fmt.Errorf("model %s still has role %s", e.ID, name)
		}
	}
	for n, role := range r.Roles {
		if slices.Contains(role.Spawn, name) {
			return fmt.Errorf("role %s still spawns %s", n, name)
		}
	}
	delete(r.Roles, name)
	return nil
}

// Find is the entry with id.
func (r Roster) Find(id string) (Entry, bool) {
	for _, e := range r.Models {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}

// Chain is e then its fallbacks, in order, for a run of role: top models only for decide.
func (r Roster) Chain(e Entry, role string) []Entry {
	c := []Entry{e}
	for _, id := range e.Fallback {
		if f, ok := r.Find(id); ok && (f.Tier != Top || role == Decide) {
			c = append(c, f)
		}
	}
	return c
}

// RoleNames are the roster's roles: built-ins first, then custom ones by name.
func (r Roster) RoleNames() []string {
	out := slices.Clone(BuiltIns)
	var custom []string
	for n := range r.Roles {
		if !IsBuiltIn(n) {
			custom = append(custom, n)
		}
	}
	sort.Strings(custom)
	return append(out, custom...)
}

func contains(s []string, v string) bool { return slices.Contains(s, v) }
