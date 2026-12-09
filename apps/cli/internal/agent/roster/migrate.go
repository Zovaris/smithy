package roster

import (
	"encoding/json"
	"slices"
	"sort"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/roles"
)

// tierRoles are the roles a migrated models.<harness>.<tier> entry gets.
var tierRoles = map[Tier][]string{
	Cheap:  {Build, Test, Explore, Docs, Watch},
	Mid:    {Plan, Build, Test, Review, Explore, Docs},
	Strong: {Orchestrate, Plan, Build, Review, Decide},
	Top:    {Decide},
}

// oldRoles maps a roles.<name> chain to its tier and the roster roles it stood for.
var oldRoles = []struct {
	key   string
	tier  Tier
	roles []string
}{
	{"main", Strong, []string{Orchestrate}},
	{"cheap", Cheap, tierRoles[Cheap]},
	{"strong", Strong, tierRoles[Strong]},
	{"decisions", Top, []string{Decide}},
}

// vendor is the provider a harness's bare model names belong to.
var vendor = map[string]string{"claude": "anthropic", "codex": "openai", "agy": "google", "copilot": "github", "grok": "xai"}

func idFor(cli, model string) (string, bool) {
	if cli == "" || cli == "unknown" || model == "" || cli == roles.Session || strings.Contains(cli, ":") {
		return "", false
	}
	if !strings.Contains(model, "/") {
		p := vendor[cli]
		if p == "" {
			p = cli
		}
		model = p + "/" + model
	}
	id := cli + ":" + model
	if _, err := ParseID(id); err != nil {
		return "", false
	}
	return id, true
}

// Migrate builds the roster equal to the old models.<harness>.<tier> and roles.* settings. ok is
// false when a roster already exists or nothing is set. Where both name a model, its tier comes
// from models.* and its roles from roles.*; the judge tier and roles.decisions become the decide role on top.
func Migrate(get Source) (Roster, bool, error) {
	if v, set := get(Key); set && strings.TrimSpace(v) != "" {
		return Roster{}, false, nil
	}
	r := Roster{Limits: DefaultLimits, Roles: builtIns(), Present: true}
	index := map[string]int{}
	add := func(id string, t Tier) int {
		if i, ok := index[id]; ok {
			return i
		}
		e, _ := ParseID(id)
		e.Tier = t
		r.Models = append(r.Models, e)
		index[id] = len(r.Models) - 1
		return index[id]
	}
	fromRoles := map[string]bool{}
	if raw, ok := get("models"); ok {
		var m map[string]map[string]any
		if err := json.Unmarshal([]byte(raw), &m); err == nil {
			hs := make([]string, 0, len(m))
			for h := range m {
				hs = append(hs, h)
			}
			sort.Strings(hs)
			for _, h := range hs {
				cli := roles.TierOwner(h)
				for _, t := range []string{"cheap", "mid", "strong", "judge"} {
					name, _ := m[h][t].(string)
					id, ok := idFor(cli, strings.TrimSpace(name))
					if !ok {
						continue
					}
					if t == "judge" {
						i := add(id, Top)
						r.Models[i].Roles = union(r.Models[i].Roles, []string{Decide})
						continue
					}
					i := add(id, Tier(t))
					r.Models[i].Roles = union(r.Models[i].Roles, tierRoles[Tier(t)])
				}
			}
		}
	}
	for _, o := range oldRoles {
		v, ok := get(roles.Key(o.key))
		if !ok {
			continue
		}
		chain, err := roles.ParseChain(v)
		if err != nil {
			continue
		}
		var ids []string
		for _, e := range chain {
			if id, ok := idFor(e.Agent, e.Model); ok && !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		for n, id := range ids {
			i := add(id, o.tier)
			if !fromRoles[id] {
				r.Models[i].Roles, fromRoles[id] = nil, true
			}
			r.Models[i].Roles = union(r.Models[i].Roles, o.roles)
			if n == 0 {
				for _, f := range ids[1:] {
					if !slices.Contains(r.Models[i].Fallback, f) {
						r.Models[i].Fallback = append(r.Models[i].Fallback, f)
					}
				}
			}
		}
	}
	if len(r.Models) == 0 {
		return Roster{}, false, nil
	}
	return r, true, r.check()
}

// Deprecated names the old model settings still set once a roster exists; before that they still work.
func Deprecated(get Source) []string {
	if v, ok := get(Key); !ok || strings.TrimSpace(v) == "" {
		return nil
	}
	var out []string
	if v, ok := get("models"); ok && strings.TrimSpace(v) != "" && v != "{}" {
		out = append(out, "models")
	}
	for _, o := range oldRoles {
		if v, ok := get(roles.Key(o.key)); ok && strings.TrimSpace(v) != "" {
			out = append(out, roles.Key(o.key))
		}
	}
	return out
}

func union(a, b []string) []string {
	for _, v := range b {
		if !slices.Contains(a, v) {
			a = append(a, v)
		}
	}
	return a
}
