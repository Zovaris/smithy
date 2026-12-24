package linear

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
)

// Team is the team that gets the issues made from the project folder dir: the first key of linear.team
// there. "" means Linear is not set up (no team or no API key).
func Team(dir string) (string, error) {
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

// NewIssue is an issue to create in Team. It waits for a person: in triage when the team has it on, else
// in backlog, never in one of the statuses Avoid, and with auto.IntakeLabel. It joins the first of
// Projects the team has, so the linear.project filter lets it through.
type NewIssue struct {
	Team, Title, Body string
	Avoid, Projects   []string
}

type maker struct {
	s                    *Source
	team, state, project string
}

// Create makes i and returns its identifier (TK-12) and url. After any error it asks Linear whether the
// issue is there, so a lost answer is no failure.
func Create(i NewIssue) (id, url string, err error) {
	key, _, err := auth.Get("linear")
	if err != nil {
		return "", "", fmt.Errorf("linear: %s: %w", auto.Clean(err.Error()), auto.ErrNoAccess)
	}
	if key == "" {
		return "", "", fmt.Errorf("linear: no API key: run smithy auth set linear: %w", auto.ErrNoAccess)
	}
	in := &maker{s: &Source{key: key, client: &http.Client{Timeout: 30 * time.Second}}}
	if err := in.place(i.Team, i.Avoid); err != nil {
		return "", "", err
	}
	label, err := in.findLabel(i.Team, auto.IntakeLabel)
	if err == nil && label == "" {
		label, err = in.makeLabel(i.Team, auto.IntakeLabel)
	}
	if err != nil {
		return "", "", err
	}
	for _, name := range i.Projects {
		if in.project, err = in.findProject(i.Team, name); err != nil {
			return "", "", err
		}
		if in.project != "" {
			break
		}
	}
	return in.create(i, label)
}

const teamQuery = `query($team: String!) { teams(first: 1, filter: { key: { eq: $team } }) { nodes {
  id triageEnabled states(first: 250) { nodes { id name type position } } } } }`

// place finds the team and the state a new issue starts in.
func (in *maker) place(team string, avoid []string) error {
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
	avoided := func(name string) bool {
		return slices.ContainsFunc(avoid, func(x string) bool { return strings.EqualFold(x, name) })
	}
	for _, typ := range []string{"triage", "backlog"} {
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
	return fmt.Errorf("linear: team %s has no triage or backlog status outside auto.statuses and the spec step (auto.spec_statuses, auto.spec_review_status), and in one of those the issue would start by itself", team)
}

const labelQuery = `query($filter: IssueLabelFilter) { issueLabels(first: 1, filter: $filter) { nodes { id } } }`

// findLabel is the id of the team's or the workspace's label name, "" when there is none.
func (in *maker) findLabel(team, name string) (string, error) {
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

func (in *maker) makeLabel(team, name string) (string, error) {
	var r struct {
		IssueLabelCreate struct{ IssueLabel struct{ ID string } }
	}
	err := in.s.do(`mutation($input: IssueLabelCreateInput!) { issueLabelCreate(input: $input) { success issueLabel { id } } }`,
		map[string]any{"input": map[string]any{"name": name, "teamId": in.team, "description": "Made by a bot: smithy auto waits until a person approves it"}}, &r)
	if err == nil && r.IssueLabelCreate.IssueLabel.ID != "" {
		return r.IssueLabelCreate.IssueLabel.ID, nil
	}
	// The label may exist by now: an answer that got lost, or another run made it.
	if id, ferr := in.findLabel(team, name); ferr == nil && id != "" {
		return id, nil
	}
	if err == nil {
		err = fmt.Errorf("linear: the %s label was not created", name)
	}
	return "", err
}

func (in *maker) findProject(team, name string) (string, error) {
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

func (in *maker) create(i NewIssue, label string) (id, url string, err error) {
	key := uuid4()
	type made struct{ Identifier, URL string }
	var r struct {
		IssueCreate struct{ Issue *made }
	}
	input := map[string]any{"id": key, "teamId": in.team, "stateId": in.state, "labelIds": []string{label}, "title": i.Title, "description": i.Body}
	if in.project != "" {
		input["projectId"] = in.project
	}
	err = in.s.do(`mutation($input: IssueCreateInput!) { issueCreate(input: $input) { success issue { identifier url } } }`, map[string]any{"input": input}, &r)
	if m := r.IssueCreate.Issue; err == nil && m != nil && m.Identifier != "" {
		return m.Identifier, m.URL, nil
	}
	var have struct{ Issue *made }
	if ferr := in.s.do(`query($id: String!) { issue(id: $id) { identifier url } }`, map[string]any{"id": key}, &have); ferr == nil && have.Issue != nil && have.Issue.Identifier != "" {
		return have.Issue.Identifier, have.Issue.URL, nil
	}
	if err == nil {
		err = fmt.Errorf("linear: the issue was not created")
	}
	return "", "", err
}

// uuid4 is a random UUID v4, the form Linear takes for an id the client picks.
func uuid4() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
