//go:build harness

package chat

import (
	"fmt"
	"image/color"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Zovaris/smithy/internal/tui/kit"
)

// Every list that opens over the chat is one modal: floatBox centered by overBox, the query row
// on top, ↑↓ enter esc in the key row. Pickers only build their boxItems.

// noteItems turns the open overlay's note into rows that are read, never selected.
func (m chatView) noteItems() []boxItem {
	if m.setupNote == "" {
		return nil
	}
	items := []boxItem{{group: "NOTE"}}
	for _, l := range strings.Split(m.setupNote, "\n") {
		items = append(items, boxItem{glyph: m.th.G.Dot, color: m.th.Info, label: l, static: true})
	}
	return items
}

// pickerBox is the first-run screen and the ctrl+l / /agent / /model picker.
func (m chatView) pickerBox(screen []string, w, h int) []string {
	t := m.th
	bw, bh := m.boxSize(w, h)
	if (m.setupSt != nil || m.modelTo != nil) && m.setupStep == stepModel {
		return m.modelBox(screen, w, h)
	}
	if m.setupStep == stepEffort {
		return m.effortBox(screen, w, h)
	}
	if m.setupStep == stepTheme {
		return m.themeBox(screen, w, h)
	}
	title := "Pick an agent"
	esc := "close"
	var items []boxItem
	if m.overlay == overlaySetup {
		title, esc = "Welcome to smithy", "later"
		if m.welcome == welcomeAgents {
			title = "1/4  agents"
		}
		items = append(items, boxItem{group: "The agents on this machine. Pick the one new sessions start with; ctrl+l changes it later."})
	}
	if m.setupSt == nil {
		items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: "reading the agents…", static: true})
	} else {
		kind := ""
		for _, a := range m.setupSt.Agents {
			if a.Kind != kind {
				kind = a.Kind
				label := "AGENT CLIS"
				if kind == "api" {
					label = "API KEYS"
				}
				items = append(items, boxItem{group: label})
			}
			it := boxItem{glyph: t.G.Pass, color: t.Ok, label: a.Name, hint: kit.Short(a.Detail, 40), key: "ready"}
			if !a.Ready {
				it.glyph, it.color, it.key = t.G.Fail, t.Err, "missing"
				if a.Fix != "" {
					it.hint = a.Fix
				}
			}
			if d := m.setupSt.Default.Agent; m.setupSt.Chosen && (d == a.Name || strings.HasPrefix(d, a.Name+"/")) {
				it.key = t.G.On + " default"
			}
			items = append(items, it)
		}
	}
	items = append(items, m.noteItems()...)
	foot := "  " + keyHints(t, "↑↓", "move", "enter", "pick", "m", "model", "esc", esc)
	return m.overBox(screen, m.floatBox(bw, bh, "", title, items, m.setupSel, foot), w)
}

// modelBox is the model list for m.modelFor: the filter is the query row.
func (m chatView) modelBox(screen []string, w, h int) []string {
	t := m.th
	bw, bh := m.boxSize(w, h)
	scope := "new sessions"
	if m.modelSess != "" {
		scope = "this session"
	}
	step := ""
	if m.welcome == welcomeModel {
		step = "2/4  "
	}
	title := "Model for " + m.modelFor
	if len(m.modelAgents) > 1 {
		title = "Models"
	}
	if m.modelTo != nil {
		title, scope = "Models", configLabel(m.modelTo.key)
	}
	items := []boxItem{{group: step + title + " · " + scope}}
	list := m.modelRows()
	last := ""
	for _, r := range list {
		if len(m.modelAgents) > 1 && r.agent != last {
			items = append(items, boxItem{group: "Model for " + r.agent})
			last = r.agent
		}
		it := boxItem{glyph: t.G.Dot, color: t.Muted, label: r.m.ID}
		window := "window unknown"
		if capacity := r.m.Window(r.agent); capacity > 0 {
			window = kTokUp(capacity) + " window"
		}
		switch {
		case r.extra:
			it.hint = extraHints[r.m.ID]
		case r.other:
			it.label, it.hint = "Other: "+r.m.ID, "use this ID with "+r.agent+" · "+window
		case r.m.ID == "":
			it.label, it.hint = "agent default", "whatever "+r.agent+" starts with"
		default:
			parts := []string{window}
			if r.m.Name != "" && r.m.Name != r.m.ID {
				parts = append(parts, r.m.Name)
			}
			if r.m.Alias != "" {
				parts = append(parts, "alias → "+r.m.Alias)
			}
			if r.m.InPerM != nil && r.m.OutPerM != nil {
				parts = append(parts, fmt.Sprintf("$%.2f/$%.2f per M", *r.m.InPerM, *r.m.OutPerM))
			}
			it.hint = strings.Join(parts, "  ")
			if r.m.Default {
				it.key, it.color = t.G.On+" default", t.Accent
			}
		}
		if len(m.modelAgents) > 1 && !r.extra {
			if it.key == "" {
				it.key = r.agent
			} else {
				it.key = r.agent + " · " + it.key
			}
		}
		items = append(items, it)
	}
	if len(list) == 0 && strings.TrimSpace(m.modelIn) != "" {
		items = append(items, boxItem{label: "No matching models", static: true})
	}
	for _, agent := range m.modelAgents {
		if !modelMatches(agent, strings.Fields(strings.ToLower(m.modelIn))) {
			continue
		}
		l, loaded := m.modelLists[agent]
		label := ""
		switch {
		case !loaded:
			label = "Loading models for " + agent + "…"
		case l.Error != "":
			label = "Could not load models for " + agent + " · " + kit.Clean(l.Error)
			if len(l.Models) > 0 {
				label = "Could not refresh models for " + agent + " · " + kit.Clean(l.Error)
			}
		case len(l.Models) == 0 && len(m.modelAgents) == 1:
			label = "Type a model ID to select it manually."
		}
		if label != "" {
			items = append(items, boxItem{label: label, static: true})
		}
	}
	if len(m.modelAgents) == 1 && len(m.modelLists[m.modelFor].Models) == 0 && m.modelLists[m.modelFor].Error != "" && m.modelIn == "" {
		items = append(items, boxItem{label: "Type a model ID to select it manually.", static: true})
	}
	items = append(items, m.noteItems()...)
	foot := "  " + keyHints(t, "↑↓", "move", "enter", map[bool]string{true: "add", false: "save"}[m.modelTo != nil && m.modelTo.chain], "ctrl+r", "refresh", "esc", "cancel")
	if m.welcome == welcomeModel {
		foot = "  " + keyHints(t, "↑↓", "move", "enter", "save", "/", "type a command", "esc", "skip")
	}
	return m.overBox(screen, m.floatBox(bw, bh, m.modelIn, title+" · search or enter an ID", items, m.modelSel, foot), w)
}

// skillsBox is /skills: what goes into every session, then what each harness has installed.
func (m chatView) skillsBox(screen []string, w, h int) []string {
	t := m.th
	bw, bh := m.boxSize(w, h)
	var items []boxItem
	if s := m.setupSt; s == nil {
		items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: "reading…", static: true})
	} else {
		check := func(on bool) (string, color.Color) {
			if on {
				return "[x]", t.Ok
			}
			return "[ ]", t.Dim
		}
		items = append(items, boxItem{group: "INJECTED INTO EVERY SESSION"})
		g, c := check(s.Kit.MCP)
		items = append(items, boxItem{glyph: g, color: c, label: "smithy MCP server", hint: "board, cards and decisions as tools"})
		for _, sk := range s.Skills {
			g, c := check(slices.Contains(s.Kit.Skills, sk))
			hint := "skill"
			if p := s.Paths[sk]; p != "" {
				hint += " · " + skillDir(p)
			}
			items = append(items, boxItem{glyph: g, color: c, label: sk, hint: hint})
		}
		if len(s.Skills) == 0 {
			items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: "no smithy skills installed: press i", static: true})
		}
		items = append(items, boxItem{group: "INSTALLED PER HARNESS"})
		for _, hs := range s.Harnesses {
			if !hs.Present {
				items = append(items, boxItem{glyph: t.G.Dot, color: t.Dim, label: hs.Harness, hint: "not installed", static: true})
				continue
			}
			g, c := t.G.Pass, t.Ok
			if len(hs.Missing) > 0 {
				g, c = t.G.Wait, t.Warn
			}
			mcp := "no MCP servers"
			if len(hs.MCP) > 0 {
				mcp = "MCP " + strings.Join(hs.MCP, ", ")
			}
			if hs.MCPError != "" {
				mcp = hs.MCPError
			}
			hint := fmt.Sprintf("smithy %d/%d", len(hs.Smithy), len(hs.Smithy)+len(hs.Missing))
			if len(hs.Other) > 0 {
				hint += fmt.Sprintf(" %s %d other skills", t.G.Dot, len(hs.Other))
			}
			items = append(items, boxItem{glyph: g, color: c, label: hs.Harness, hint: hint + " " + t.G.Dot + " " + mcp, static: true})
		}
	}
	items = append(items, m.noteItems()...)
	foot := "  " + keyHints(t, "↑↓", "move", "space", "toggle", "i", "install/update smithy skills", "esc", "close")
	return m.overBox(screen, m.floatBox(bw, bh, "", "Skills and MCP", items, m.setupSel, foot), w)
}

// agentsBox is tab: the sessions that pass the filters, with what each does now. Only the rows
// around the selection are built, so thousands of sessions draw as fast as a few.
func (m chatView) agentsBox(screen []string, w, h int) []string {
	t := m.th
	bw, bh := m.boxSize(w, h)
	running, active := 0, 0
	for _, s := range m.sessions {
		if s.state == "running" {
			running++
		}
		if !s.archived {
			active++
		}
	}
	list := m.listed()
	sum := fmt.Sprintf("Sessions · %d running · %d session%s", running, active, plural(active))
	if f := m.sessFilterLabel(); f != "" {
		sum += " · " + f
	}
	if len(list) > 0 {
		sum += fmt.Sprintf(" · %d of %d", min(m.agentSel, len(list)-1)+1, len(list))
	}
	query := ""
	if m.sessSearch {
		query = "/" + m.sessQuery + "▏"
	}
	group := "THIS PROJECT"
	if m.showArchived {
		group = "ARCHIVED IN THIS PROJECT"
	}
	body := max(bh-8, 1)
	lo := scrollStart(m.agentSel, len(list), body)
	hi := min(lo+body, len(list))
	var items []boxItem
	if lo == 0 || m.here(list[lo]) {
		items = append(items, boxItem{group: group})
	}
	parent := m.parents()
	shownOther := lo > 0 && !m.here(list[lo])
	if shownOther {
		items = append(items, boxItem{group: "OTHER PROJECTS"})
	}
	for _, s := range list[lo:hi] {
		if !m.here(s) && !shownOther {
			shownOther = true
			items = append(items, boxItem{group: "OTHER PROJECTS"})
		}
		g, c := m.sessionGlyph(s.state)
		title := s.title
		if title == "" {
			title = s.id
		}
		when := s.state
		if !s.since.IsZero() && s.state == "running" {
			if when = shortDur(time.Since(s.since).Truncate(time.Minute)); when == "0s" {
				when = "now"
			}
		}
		var parts []string
		where := ""
		if !m.here(s) {
			where = filepath.Base(s.dir)
		}
		for _, x := range []string{where, s.agent, s.model, s.id} {
			if x != "" {
				parts = append(parts, x)
			}
		}
		if s.links != nil && (len(s.links.PRs) > 0 || len(s.links.Issues) > 0) {
			parts = append(parts, linksHint(*s.links, " "+t.G.Dot+" "))
		} else if len(s.prs) > 0 {
			nums := make([]string, len(s.prs))
			for i, u := range s.prs {
				nums[i] = "#" + u[strings.LastIndex(u, "/")+1:]
			}
			parts = append(parts, "PR "+strings.Join(nums, " "))
		}
		now := s.now
		if now == "" {
			now = s.kind
		}
		if now != "" {
			parts = append(parts, now)
		}
		if s.id == m.current && m.current != "" {
			title = t.G.Prompt + " " + title
		}
		if d := depthIn(parent, s.id); d > 0 {
			title = strings.Repeat("  ", d-1) + "└ " + title
		}
		items = append(items, boxItem{glyph: g, color: c, label: title, hint: strings.Join(parts, " "+t.G.Dot+" "), key: when})
	}
	shelf := 0
	for _, s := range m.sessions {
		if s.archived == m.showArchived {
			shelf++
		}
	}
	switch {
	case len(list) == 0 && m.sessFilterLabel() != "":
		items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: map[bool]string{true: "no session matches: esc clears the filters", false: "no session here matches: a looks in every project, esc clears the filters"}[m.allProj], static: true})
	case len(list) == 0 && m.showArchived:
		items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: "nothing archived here: x on a session archives it", static: true})
	case len(list) == 0:
		items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: "no sessions in this folder yet: type a message to start one", static: true})
	}
	if other := shelf - len(list); other > 0 && hi == len(list) && m.sessFilterLabel() == "" {
		items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: fmt.Sprintf("%d in other projects", other), hint: "a shows them", static: true})
	}
	if n := len(m.staleIDs()); n > 0 && !m.showArchived && hi == len(list) {
		hint := "o shows them " + t.G.Dot + " X archives them"
		if m.showStale {
			hint = "listed above " + t.G.Dot + " o folds them " + t.G.Dot + " X archives them"
		}
		items = append(items, boxItem{glyph: t.G.Dot, color: t.Muted, label: fmt.Sprintf("%d older finished or failed", n), hint: hint, static: true})
	}
	archive, shelfHint := "archive", "archived"
	if m.showArchived {
		archive, shelfHint = "unarchive", "active"
	}
	foot := "  " + keyHints(t, "↑↓", "move", "/", "search", "f", "status", "g", "agent", "x", archive, "v", shelfHint, "a", projHint(m.allProj), "enter", "open", "s", "stop", "n", "new")
	return m.overBox(screen, m.floatBox(bw, bh, query, sum, items, m.agentSel-lo, foot), w)
}
