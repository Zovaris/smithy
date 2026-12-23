package linear

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
)

// IntakeTeam is the team that gets the issues of ideas planned in the project folder dir: the first
// key of linear.team there. "" means Linear is not set up (no team or no API key).
func IntakeTeam(dir string) (string, error) {
	teams := list(strings.ToUpper(config.GetIn(dir, "linear.team", "")))
	if len(teams) == 0 {
		return "", nil
	}
	key, _, err := auth.Get("linear")
	if err != nil {
		return "", fmt.Errorf("linear: %s: %w", auto.Clean(err.Error()), auto.ErrNoAccess)
	}
	if key == "" {
		return "", nil
	}
	return teams[0], nil
}

// NewIssue is an issue to create. ID is a UUID v4 the caller picks and keeps: creating the same ID
// again gives the issue made the first time.
type NewIssue struct{ ID, Title, Body string }

// Intake creates issues from chat ideas in one team.
type Intake struct {
	s                    *Source
	team, state, project string
	labels               []string
}

// Place is where new issues go. With Approved, a status a person approved them for, they start there and
// have no label, or Label when Approved is "". Without either they wait: in triage when the team has it
// on, else backlog, with auto.IntakeLabel. Avoid are the statuses they must not land in by themselves.
type Place struct {
	Approved, Label string
	Avoid, Projects []string
}

// OpenIntake looks up what an issue in team needs: the state and label of p, a missing label being
// made, and the first of p.Projects the team has, so the linear.project filter lets the issue through.
func OpenIntake(team string, p Place) (*Intake, error) {
	key, _, err := auth.Get("linear")
	if err != nil {
		return nil, fmt.Errorf("linear: %s: %w", auto.Clean(err.Error()), auto.ErrNoAccess)
	}
	if key == "" {
		return nil, fmt.Errorf("linear: no API key: run smithy auth set linear: %w", auto.ErrNoAccess)
	}
	s := &Source{key: key, client: &http.Client{Timeout: 30 * time.Second}}
	in := &Intake{s: s}
	types, label := []string{"triage", "backlog"}, auto.IntakeLabel
	if p.Approved != "" {
		label = ""
	} else if p.Label != "" {
		label = p.Label
		if types = list(config.Get("linear.states", "")); len(types) == 0 {
			types = []string{"unstarted", "backlog"}
		}
	}
	if err := in.place(team, types, p); err != nil {
		return nil, err
	}
	if label != "" {
		id, err := in.findLabel(team, label)
		if err == nil && id == "" {
			id, err = in.makeLabel(team, label)
		}
		if err != nil {
			return nil, err
		}
		in.labels = []string{id}
	}
	for _, name := range p.Projects {
		if in.project, err = in.findProject(team, name); err != nil {
			return nil, err
		}
		if in.project != "" {
			break
		}
	}
	return in, nil
}

const teamQuery = `query($team: String!) { teams(first: 1, filter: { key: { eq: $team } }) { nodes {
  id triageEnabled states(first: 250) { nodes { id name type position } } } } }`

// place finds the team and the state a new issue starts in: p.Approved, else the first of types the
// team has.
func (in *Intake) place(team string, types []string, p Place) error {
	var r struct {
		Teams struct {
			Nodes []struct {
				ID            string
				TriageEnabled bool
				States        struct {
					Nodes []struct {
						ID, Name, Type string
						Position       float64
					}
				}
			}
		}
	}
	if err := in.s.do(teamQuery, map[string]any{"team": team}, &r); err != nil {
		return err
	}
	if len(r.Teams.Nodes) == 0 {
		return fmt.Errorf("linear: no team %s: %w", team, auto.ErrNoAccess)
	}
	t := r.Teams.Nodes[0]
	in.team = t.ID
	if p.Approved != "" {
		for _, w := range t.States.Nodes {
			if strings.EqualFold(w.Name, p.Approved) {
				in.state = w.ID
				return nil
			}
		}
		return fmt.Errorf("linear: team %s: %w: %s", team, auto.ErrNoStatus, auto.Clean(p.Approved))
	}
	avoided := func(name string) bool {
		return slices.ContainsFunc(p.Avoid, func(x string) bool { return strings.EqualFold(x, name) })
	}
	for _, typ := range types {
		if typ == "triage" && !t.TriageEnabled {
			continue
		}
		best := 0.0
		for _, w := range t.States.Nodes {
			if w.Type == typ && !avoided(w.Name) && (in.state == "" || w.Position < best) {
				in.state, best = w.ID, w.Position
			}
		}
		if in.state != "" {
			return nil
		}
	}
	if p.Label != "" {
		return fmt.Errorf("linear: team %s has no %s status outside the spec step (auto.spec_statuses, auto.spec_review_status)", team, strings.Join(types, " or "))
	}
	return fmt.Errorf("linear: team %s has no triage or backlog status outside auto.statuses and the spec step (auto.spec_statuses, auto.spec_review_status), and in one of those the issue would start by itself", team)
}

const labelQuery = `query($filter: IssueLabelFilter) { issueLabels(first: 1, filter: $filter) { nodes { id } } }`

// findLabel is the id of the team's or the workspace's label name, "" when there is none.
func (in *Intake) findLabel(team, name string) (string, error) {
	var r struct {
		IssueLabels struct{ Nodes []struct{ ID string } }
	}
	err := in.s.do(labelQuery, map[string]any{"filter": map[string]any{
		"name":    map[string]any{"eqIgnoreCase": name},
		"isGroup": map[string]any{"eq": false},
		"or":      []any{map[string]any{"team": map[string]any{"null": true}}, map[string]any{"team": map[string]any{"key": map[string]any{"eq": team}}}},
	}}, &r)
	if err != nil || len(r.IssueLabels.Nodes) == 0 {
		return "", err
	}
	return r.IssueLabels.Nodes[0].ID, nil
}

func (in *Intake) makeLabel(team, name string) (string, error) {
	var r struct {
		IssueLabelCreate struct{ IssueLabel struct{ ID string } }
	}
	about := "smithy auto builds issues with this label"
	if name == auto.IntakeLabel {
		about = "Planned from a chat idea: smithy auto waits until a person approves it"
	}
	err := in.s.do(`mutation($input: IssueLabelCreateInput!) { issueLabelCreate(input: $input) { success issueLabel { id } } }`,
		map[string]any{"input": map[string]any{"name": name, "teamId": in.team, "description": about}}, &r)
	if err == nil && r.IssueLabelCreate.IssueLabel.ID != "" {
		return r.IssueLabelCreate.IssueLabel.ID, nil
	}
	// The label may exist by now: an answer that got lost, or another idea made it.
	if id, ferr := in.findLabel(team, name); ferr == nil && id != "" {
		return id, nil
	}
	if err == nil {
		err = fmt.Errorf("linear: the %s label was not created", name)
	}
	return "", err
}

func (in *Intake) findProject(team, name string) (string, error) {
	var r struct {
		Projects struct{ Nodes []struct{ ID string } }
	}
	err := in.s.do(`query($filter: ProjectFilter) { projects(first: 1, filter: $filter) { nodes { id } } }`,
		map[string]any{"filter": map[string]any{"name": map[string]any{"eq": name},
			"accessibleTeams": map[string]any{"some": map[string]any{"key": map[string]any{"eq": team}}}}}, &r)
	if err != nil || len(r.Projects.Nodes) == 0 {
		return "", err
	}
	return r.Projects.Nodes[0].ID, nil
}

// Create makes i and returns its identifier (TK-12) and url. After any error it asks Linear whether
// an issue with i.ID exists, so a lost answer or a second try never makes another one.
func (in *Intake) Create(i NewIssue) (id, url string, err error) {
	type made struct{ Identifier, URL string }
	var r struct {
		IssueCreate struct{ Issue *made }
	}
	input := map[string]any{"id": i.ID, "teamId": in.team, "stateId": in.state, "labelIds": append([]string{}, in.labels...), "title": i.Title, "description": i.Body}
	if in.project != "" {
		input["projectId"] = in.project
	}
	err = in.s.do(`mutation($input: IssueCreateInput!) { issueCreate(input: $input) { success issue { identifier url } } }`, map[string]any{"input": input}, &r)
	if m := r.IssueCreate.Issue; err == nil && m != nil && m.Identifier != "" {
		return m.Identifier, m.URL, nil
	}
	var have struct{ Issue *made }
	if ferr := in.s.do(`query($id: String!) { issue(id: $id) { identifier url } }`, map[string]any{"id": i.ID}, &have); ferr == nil && have.Issue != nil && have.Issue.Identifier != "" {
		return have.Issue.Identifier, have.Issue.URL, nil
	}
	if err == nil {
		err = fmt.Errorf("linear: the issue was not created")
	}
	return "", "", err
}

// maxLinks is how many issues, and relations of each, one query reads.
const maxLinks = 25

// Links reads the state of the issues with these ids and what blocks each one (auto.Linker).
func (s *Source) Links(tracker string, ids []string) (map[string]auto.Link, error) {
	if tracker != s.Name() {
		return nil, nil
	}
	type state struct{ Type string }
	done := func(t state) string {
		switch t.Type {
		case "completed", "canceled":
			return t.Type
		}
		return ""
	}
	out := map[string]auto.Link{}
	for part := range slices.Chunk(ids, maxLinks) {
		var r struct {
			Issues struct {
				Nodes []struct {
					ID               string
					State            state
					InverseRelations struct {
						Nodes []struct {
							Type  string
							Issue struct {
								ID, Identifier string
								State          state
							}
						}
					}
				}
			}
		}
		if err := s.do(`query($first: Int!, $filter: IssueFilter) { issues(first: $first, filter: $filter) { nodes { id state { type }
  inverseRelations(first: $first) { nodes { type issue { id identifier state { type } } } } } } }`,
			map[string]any{"first": maxLinks, "filter": map[string]any{"id": map[string]any{"in": part}}}, &r); err != nil {
			return nil, err
		}
		for _, n := range r.Issues.Nodes {
			l := auto.Link{State: done(n.State)}
			for _, x := range n.InverseRelations.Nodes {
				if x.Type == "blocks" {
					l.After = append(l.After, auto.Blocker{Key: x.Issue.ID, ID: x.Issue.Identifier, State: done(x.Issue.State)})
				}
			}
			out[n.ID] = l
		}
	}
	return out, nil
}

// Block makes each issue of after blocked by the issues listed for it, by id. A relation that exists
// is left alone, so doing it again changes nothing.
func (in *Intake) Block(after map[string][]string) error {
	have, err := in.s.Links(in.s.Name(), slices.Sorted(maps.Keys(after)))
	if err != nil {
		return err
	}
	for id, blockers := range after {
		for _, b := range blockers {
			if slices.ContainsFunc(have[id].After, func(x auto.Blocker) bool { return x.Key == b }) {
				continue
			}
			if err := in.s.do(`mutation($input: IssueRelationCreateInput!) { issueRelationCreate(input: $input) { success } }`,
				map[string]any{"input": map[string]any{"issueId": b, "relatedIssueId": id, "type": "blocks"}}, nil); err != nil {
				return err
			}
		}
	}
	return nil
}
