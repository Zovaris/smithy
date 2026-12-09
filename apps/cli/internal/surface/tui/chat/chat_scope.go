package chat

import (
	"context"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// The views scoped to a project (Sessions, Board, Plans, Stats, Decisions, Memory, Automations)
// show this project until allProj is on; A in each switches, and the header says which. Usage is
// the other way round: every project until usageProj narrows it.

// scopeCtx narrows a project-scoped read to this project unless every project is shown.
func (m chatView) scopeCtx(ctx context.Context) context.Context {
	if m.allProj || m.projDir == "" {
		return ctx
	}
	return api.InProject(ctx, m.projDir)
}

// scopeTag is a scoped view's header note: its scope and the key that switches it.
func (m chatView) scopeTag() string {
	if m.allProj || m.projDir == "" {
		return "all projects   A this project"
	}
	return "this project · " + projectName(m.projDir) + "   A all projects"
}

// usageTag is /usage's header note: every project, or this one when filtered.
func (m chatView) usageTag() string {
	if m.usageProj && m.projDir != "" {
		return "this project · " + projectName(m.projDir) + "   A all projects"
	}
	return "all projects   A this project"
}

// scopeKey handles A in a scoped view: it switches the scope and reloads the view.
func (m chatView) scopeKey(k string) (tea.Model, tea.Cmd, bool) {
	if k != "A" {
		return m, nil, false
	}
	switch m.overlay {
	case overlayUsage:
		m.usageProj = !m.usageProj
		n, cmd := m.openUsage()
		return n, cmd, true
	case overlayStats:
		if m.forge.open {
			return m, nil, false
		}
		m.allProj = !m.allProj
		m.forge.seq++
		return m, m.loadStats(), true
	case overlayPlans:
		if m.plans.plan != nil || m.plans.file != nil {
			return m, nil, false
		}
		m.allProj = !m.allProj
		n, cmd := m.openPlans()
		return n, cmd, true
	case overlayBoard:
		m.allProj = !m.allProj
		n, cmd := m.openBoard("")
		return n, cmd, true
	case overlayMemory:
		if m.mem.searching || m.mem.edit != nil || m.mem.forget {
			return m, nil, false
		}
		m.allProj = !m.allProj
		m.mem.view = nil
		return m, m.memoryDo("", nil), true
	case overlayWorkflows:
		m.allProj = !m.allProj
		return m, m.loadWorkflows(), true
	case overlayScheduled:
		if m.schedSt.searching || m.schedSt.form != nil {
			return m, nil, false
		}
		m.allProj = !m.allProj
		return m, m.loadCron(), true
	case overlayAsk:
		if len(m.pending) == 0 || m.card.sel == len(m.pending[0].Options) {
			return m, nil, false
		}
		m.allProj = !m.allProj
		m.openAsk()
		return m, nil, true
	}
	return m, nil, false
}

// herePending is how many waiting decisions belong to this project; a decision with no session
// (a warden or workflow question) belongs to every project.
func (m chatView) herePending() int {
	n := 0
	for _, d := range m.pending {
		if m.decisionHere(d) {
			n++
		}
	}
	return n
}

func (m chatView) decisionHere(d api.Decision) bool {
	if d.Session == "" {
		return true
	}
	if i := m.sessionAt(d.Session); i >= 0 {
		return m.hereDir(m.sessions[i].dir)
	}
	return false
}

// sortPending puts this project's decisions first unless every project is shown.
func (m *chatView) sortPending() {
	if m.allProj {
		return
	}
	slices.SortStableFunc(m.pending, func(a, b api.Decision) int {
		ha, hb := m.decisionHere(a), m.decisionHere(b)
		switch {
		case ha == hb:
			return 0
		case ha:
			return -1
		}
		return 1
	})
}

// askScope is the decisions card's scope note.
func (m chatView) askScope() string {
	if m.allProj || m.projDir == "" {
		return "all projects   A this project first"
	}
	s := "this project · " + projectName(m.projDir)
	if o := len(m.pending) - m.herePending(); o > 0 {
		s += fmt.Sprintf(" · %d in other projects", o)
	}
	return s + "   A all projects"
}

// apiAll and apiInProject reach the api package where a local variable named api hides it.
const apiAll = api.AllProjects

var apiInProject = api.InProject
