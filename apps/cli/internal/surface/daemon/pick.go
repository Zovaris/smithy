package daemon

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/models"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// This file finds the model a person means ("OpenCode with DeepSeek Flash 4.1 on max") among the ones the
// agents that are ready on this machine report. It never guesses: one match counts, anything else is
// said with the closest ones.

const (
	maxClosest = 5
	pickWait   = 90 * time.Second // for every agent to list its models
)

// found is what the words matched: Pick when it was one model, else Say, what to tell the person. Note is a
// remark about the effort that goes with a Pick.
type found struct {
	Pick      *agents.Pick
	Note, Say string
}

// candidate is one model of one ready agent.
type candidate struct {
	agent string // as agents.Ready names it
	m     models.Model
	toks  []string // of everything it is called by
}

func (c candidate) pick() agents.Pick {
	if strings.HasPrefix(c.agent, "api:") {
		return agents.Pick{Agent: c.agent + "/" + c.m.ID}
	}
	return agents.Pick{Agent: c.agent, Model: c.m.ID}
}

// findModel matches q against the models of the ready agents. When q names no agent, prefer (a session's
// or a pick's agent) wins over another one that has the model too.
func (sv *Server) findModel(ctx context.Context, q api.ModelReq, prefer string) found {
	want := tokens(q.Model)
	list, only, say := agentsNamed(sv.ready(), q.Agent)
	switch {
	case say != "":
		return found{Say: say}
	case len(want) > 0:
	case squeeze(q.Agent) != "" && only == "" && len(list) == 1 && !strings.HasPrefix(list[0], "api:"):
		e, note := effortFor(list[0], q.Effort) // with the model it has by itself
		return found{Pick: &agents.Pick{Agent: list[0], Effort: e}, Note: note}
	default:
		return found{Say: "No model was named."}
	}
	ctx, cancel := context.WithTimeout(ctx, pickWait)
	defer cancel()
	all := sv.candidates(ctx, list, only, false)
	hits := matching(all, want, prefer)
	if len(hits) == 0 { // a model newer than the cached lists
		all = sv.candidates(ctx, list, only, true)
		hits = matching(all, want, prefer)
	}
	name := "\"" + strings.TrimSpace(line1(q.Agent, 40)+" "+line1(q.Model, 80)) + "\""
	switch len(hits) {
	case 1:
		p := hits[0].pick()
		e, note := effortFor(p.Agent, q.Effort)
		p.Effort = e
		return found{Pick: &p, Note: note}
	case 0:
		near := closest(all, want)
		if len(near) == 0 {
			return found{Say: "No agent on this machine has a model like " + name + "."}
		}
		return found{Say: "No model here is called " + name + ". The closest: " + named(near) + "."}
	}
	return found{Say: name + " can be " + text.Plural(len(hits), "model", "models") + " here: " + named(hits) + "."}
}

// effortFor is the effort p's agent runs with when a person asks for asked, and what to say about it.
func effortFor(agent, asked string) (effort, note string) {
	if asked = strings.ToLower(line1(asked, 20)); asked == "" {
		return "", ""
	}
	if !agents.EffortFlags[agent] {
		return "", agents.DisplayName(agent) + " takes no effort from smithy, so it keeps its own instead of " + asked + "."
	}
	e, capped := agents.ClampEffort(asked)
	if capped {
		note = "Effort " + asked + " is above what smithy allows, so it uses " + e + "."
	}
	return e, note
}

// named lists what the hits are, as a person can say them back.
func named(cs []candidate) string {
	var out []string
	for _, c := range cs[:min(len(cs), maxClosest)] {
		out = append(out, agents.DisplayName(c.agent)+" "+c.m.ID)
	}
	s := strings.Join(out, ", ")
	if more := len(cs) - len(out); more > 0 {
		s += " and " + text.Plural(more, "other", "others")
	}
	return s
}

func squeeze(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// agentsNamed are the ready agents said names, all of them for "". When it names a provider that an agent
// reaches (OpenRouter in OpenCode), only is what the ids of its models start with.
func agentsNamed(all []agents.Ready, said string) (list []string, only, say string) {
	var ready, shown, off []string
	want := strings.TrimSuffix(squeeze(said), "cli")
	for _, a := range all {
		display := cmp.Or(a.Display, agents.DisplayName(a.Name))
		is := want != "" && slices.Contains([]string{squeeze(strings.TrimPrefix(a.Name, "api:")), squeeze(display), squeeze(strings.TrimSuffix(display, " API"))}, want)
		switch {
		case a.Ready:
			ready, shown = append(ready, a.Name), append(shown, display)
			if is {
				list = append(list, a.Name)
			}
		case is:
			off = append(off, display)
		}
	}
	switch {
	case len(ready) == 0:
		return nil, "", "No agent is ready on this machine."
	case want == "":
		return ready, "", ""
	case len(list) > 0:
		return list, "", ""
	case len(off) > 0:
		return nil, "", off[0] + " is not ready on this machine. Ready: " + strings.Join(shown, ", ") + "."
	}
	return ready, want, ""
}

// candidates are the models of the agents in list, each once. An id that can reach no command line is
// left out.
func (sv *Server) candidates(ctx context.Context, list []string, only string, refresh bool) []candidate {
	got := make([]models.List, len(list))
	var wg sync.WaitGroup
	for i, a := range list {
		wg.Go(func() { got[i] = sv.models(ctx, a, refresh) })
	}
	wg.Wait()
	var out []candidate
	for i, l := range got {
		ids := map[string]bool{}
		for _, m := range l.Models {
			ids[m.ID] = true
		}
		for _, m := range l.Models {
			c := candidate{agent: list[i], m: m}
			provider, _, _ := strings.Cut(m.ID, "/")
			if only != "" && squeeze(provider) != only {
				continue
			}
			p := c.pick()
			back, err := agents.ParsePick(p.String())
			if m.ID == "default" || err != nil || back != p || ValidModel(p.Model) != nil {
				continue
			}
			alias := m.Alias
			if ids[alias] {
				alias = "" // that model is listed by itself
			}
			c.toks = tokens(m.ID + " / " + m.Name + " / " + alias)
			out = append(out, c)
		}
	}
	return out
}

// matching are the candidates that hold every word of want. A model whose name is just those words wins
// over one with more to its name, and the agent prefer over the others.
func matching(all []candidate, want []string, prefer string) []candidate {
	var hits []candidate
	for _, c := range all {
		if !slices.ContainsFunc(want, func(w string) bool { return !slices.Contains(c.toks, w) }) {
			hits = append(hits, c)
		}
	}
	narrow := func(keep func(candidate) bool) {
		if in := slices.DeleteFunc(slices.Clone(hits), func(c candidate) bool { return !keep(c) }); len(in) > 0 {
			hits = in
		}
	}
	if strings.HasPrefix(prefer, "api:") {
		prefer, _, _ = strings.Cut(prefer, "/")
	}
	narrow(func(c candidate) bool { return c.agent == strings.TrimPrefix(prefer, "acp:") })
	exact := func(skip []string) bool {
		n := len(hits)
		narrow(func(c candidate) bool {
			for _, s := range []string{c.m.ID, c.m.ID[strings.LastIndex(c.m.ID, "/")+1:], c.m.Name} {
				if sameWords(tokens(s), want, skip) {
					return true
				}
			}
			return false
		})
		return len(hits) < n
	}
	if !exact(nil) {
		exact([]string{"claude", "latest"}) // "Opus 5.6" is claude-opus-5-6
	}
	return hits
}

func sameWords(a, b, skip []string) bool {
	set := func(in []string) []string {
		out := slices.DeleteFunc(slices.Clone(in), func(w string) bool { return slices.Contains(skip, w) })
		slices.Sort(out)
		return slices.Compact(out)
	}
	x := set(a)
	return len(x) > 0 && slices.Equal(x, set(b))
}

// closest are the candidates that share the most words with want.
func closest(all []candidate, want []string) []candidate {
	score := func(c candidate) (n int) {
		for _, w := range want {
			if slices.Contains(c.toks, w) {
				n++
			}
		}
		return n
	}
	out := slices.DeleteFunc(slices.Clone(all), func(c candidate) bool { return score(c) == 0 })
	slices.SortStableFunc(out, func(a, b candidate) int {
		return cmp.Or(cmp.Compare(score(b), score(a)), cmp.Compare(len(a.toks), len(b.toks)))
	})
	return out[:min(len(out), maxClosest)]
}

// tokens are the words and version numbers in s, in lower case: "claude-opus-5-6", "Opus 5.6" and "opus v5.6"
// all have opus and 5.6, and 5.0 is 5.
func tokens(s string) []string {
	type tok struct {
		s          string
		start, end int
		num        bool
	}
	var ts []tok
	rs := []rune(strings.ToLower(s))
	for i := 0; i < len(rs); {
		num := unicode.IsDigit(rs[i])
		if !num && !unicode.IsLetter(rs[i]) {
			i++
			continue
		}
		j := i + 1
		for j < len(rs) && (num && (unicode.IsDigit(rs[j]) || rs[j] == '.' && j+1 < len(rs) && unicode.IsDigit(rs[j+1])) || !num && unicode.IsLetter(rs[j])) {
			j++
		}
		ts = append(ts, tok{string(rs[i:j]), i, j, num})
		i = j
	}
	var out []string
	for i := 0; i < len(ts); i++ {
		t := ts[i]
		if t.s == "v" && i+1 < len(ts) && ts[i+1].num && ts[i+1].start == t.end {
			continue
		}
		if t.num && len(t.s) <= 2 && i+1 < len(ts) {
			n := ts[i+1]
			unit := i+2 < len(ts) && !ts[i+2].num && ts[i+2].start == n.end // the 30 of 3-30b
			if n.num && len(n.s) <= 2 && n.start == t.end+1 && strings.ContainsRune("-_ ", rs[t.end]) && !unit {
				t.s += "." + n.s
				i++
			}
		}
		if t.num {
			for strings.HasSuffix(t.s, ".0") {
				t.s = strings.TrimSuffix(t.s, ".0")
			}
		}
		out = append(out, t.s)
	}
	return out
}
