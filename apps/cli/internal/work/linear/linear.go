// Package linear is the Linear issue source for smithy auto: a GraphQL client over net/http
// with the personal API key from auth.Get("linear") (env var linear.key_env, else auth.json),
// never printed.
package linear

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
)

// Endpoint is the GraphQL URL; tests point it at a fake server.
var Endpoint = "https://api.linear.app/graphql"

// Warn receives the low rate-limit and page-cap warnings.
var Warn io.Writer = os.Stderr

// warnOnce limits the rate-limit warning to one per process.
var warnOnce = &sync.Once{}

var now = time.Now

const (
	// lowRemaining is the X-RateLimit-Requests-Remaining level that triggers the warning.
	lowRemaining = 100
	// maxPages caps one poll at maxPages*50 issues.
	maxPages = 40
	// firstWindow bounds the very first poll (no last poll yet) to recently updated issues.
	firstWindow = 7 * 24 * time.Hour
	// overlap re-reads the minutes before the last poll; seen keys dedupe.
	overlap = 2 * time.Minute
)

// stateTypes are Linear's workflow state types.
var stateTypes = []string{"triage", "backlog", "unstarted", "started", "completed", "canceled"}

// RegisterSource adds Linear to auto's issue sources.
func RegisterSource() {
	auto.Sources["linear"] = func(s auto.Settings) (auto.Source, error) { return Open(s) }
}

// Filters are the linear.* settings.
type Filters struct {
	Teams, Projects, Milestones, Initiatives, States []string
	Cycle                                            string
}

// Source is the Linear source.
type Source struct {
	Settings     auto.Settings
	Filters      Filters
	key          string
	client       *http.Client
	remaining    int
	hasRemaining bool
	moved        string
}

// Open reads the linear.* settings and the key. A missing team or key is an auto.ErrNoAccess
// error naming what to set, never the key.
func Open(s auto.Settings) (*Source, error) {
	f := Filters{
		Teams:       list(strings.ToUpper(config.Get("linear.team", ""))),
		Projects:    list(config.Get("linear.project", "")),
		Milestones:  list(config.Get("linear.milestone", "")),
		Initiatives: list(config.Get("linear.initiative", "")),
		States:      list(config.Get("linear.states", "")),
		Cycle:       strings.TrimSpace(config.Get("linear.cycle", "")),
	}
	if len(f.Teams) == 0 {
		return nil, fmt.Errorf("linear: set linear.team (team keys smithy may work in, e.g. ENG): %w", auto.ErrNoAccess)
	}
	if len(f.States) == 0 {
		f.States = []string{"unstarted", "backlog"}
	}
	for _, st := range f.States {
		ok := false
		for _, x := range stateTypes {
			ok = ok || x == st
		}
		if !ok {
			return nil, fmt.Errorf("linear.states: unknown state type %q (known: %s)", st, strings.Join(stateTypes, ", "))
		}
	}
	if f.Cycle != "" && f.Cycle != "current" {
		if _, err := strconv.Atoi(f.Cycle); err != nil {
			return nil, fmt.Errorf("linear.cycle must be current or a cycle number, not %q", f.Cycle)
		}
	}
	key, _, err := auth.Get("linear")
	if err != nil {
		return nil, fmt.Errorf("linear: %s: %w", auto.Clean(err.Error()), auto.ErrNoAccess)
	}
	if key == "" {
		return nil, fmt.Errorf("linear: no API key: run smithy auth set linear (key on stdin) or set %s: %w", auth.EnvVar("linear"), auto.ErrNoAccess)
	}
	return &Source{Settings: s, Filters: f, key: key, client: &http.Client{Timeout: 30 * time.Second}}, nil
}

func list(s string) []string {
	var out []string
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// Name is "linear".
func (*Source) Name() string { return "linear" }

const issuesQuery = `query($first: Int!, $after: String, $filter: IssueFilter) {
  issues(first: $first, after: $after, filter: $filter, orderBy: updatedAt) {
    nodes { id identifier title description url state { name type } labels { nodes { name } }
      project { name } projectMilestone { name } team { key } updatedAt }
    pageInfo { hasNextPage endCursor }
  }
}`

// Remaining is the rate-limit headroom the last request reported (auto.Rater).
func (s *Source) Remaining() (int, bool) { return s.remaining, s.hasRemaining }

// named are the status names smithy auto acts on whatever their type: auto.statuses and
// auto.spec_statuses.
func (s *Source) named() []string {
	return slices.Concat(s.Settings.Statuses, s.Settings.SpecStatuses)
}

// stateFilter lets through linear.states (types) and, when set, auto.statuses and auto.spec_statuses
// (names, whatever their type).
func (s *Source) stateFilter() map[string]any {
	byType := map[string]any{"type": map[string]any{"in": s.Filters.States}}
	if !s.Settings.ByStatus() {
		return byType
	}
	or := []any{byType}
	for _, n := range s.named() {
		or = append(or, map[string]any{"name": map[string]any{"eqIgnoreCase": n}})
	}
	return map[string]any{"or": or}
}

// Filter is the IssueFilter for the settings and since, less a short overlap. With no since
// (the first poll) only issues updated in the last 7 days are read.
func (s *Source) Filter(since time.Time) map[string]any {
	in := func(v []string) map[string]any { return map[string]any{"in": v} }
	f := map[string]any{"team": map[string]any{"key": in(s.Filters.Teams)}}
	f["state"] = s.stateFilter()
	project := map[string]any{}
	if len(s.Filters.Projects) > 0 {
		project["name"] = in(s.Filters.Projects)
	}
	if len(s.Filters.Initiatives) > 0 {
		project["initiatives"] = map[string]any{"some": map[string]any{"name": in(s.Filters.Initiatives)}}
	}
	if len(project) > 0 {
		f["project"] = project
	}
	if len(s.Filters.Milestones) > 0 {
		f["projectMilestone"] = map[string]any{"name": in(s.Filters.Milestones)}
	}
	switch c := s.Filters.Cycle; {
	case c == "current":
		f["cycle"] = map[string]any{"isActive": map[string]any{"eq": true}}
	case c != "":
		n, _ := strconv.Atoi(c)
		f["cycle"] = map[string]any{"number": map[string]any{"eq": n}}
	}
	if since.IsZero() {
		since = now().Add(-firstWindow)
	} else {
		since = since.Add(-overlap)
	}
	f["updatedAt"] = map[string]any{"gt": since.UTC().Format(time.RFC3339)}
	return f
}

type node struct {
	ID, Identifier, Title, Description, URL string
	State                                   struct{ Name, Type string }
	Labels                                  struct{ Nodes []struct{ Name string } }
	Team                                    struct{ Key string }
}

// Poll lists the issues passing the filters updated after since, page by page (at most
// maxPages, stopping when the cursor does not advance). An issue from a team outside
// linear.team is dropped even if the API returns it. With auto.statuses or auto.spec_statuses set, every poll but the
// first reads issues in any state and marks those outside the state filter Watch, so auto sees an
// issue leave its status.
func (s *Source) Poll(since time.Time) ([]auto.Issue, error) {
	var out []auto.Issue
	after := ""
	filter := s.Filter(since)
	if s.Settings.ByStatus() && !since.IsZero() {
		delete(filter, "state")
	}
	for page := 1; ; page++ {
		vars := map[string]any{"first": 50, "filter": filter}
		if after != "" {
			vars["after"] = after
		}
		var data struct {
			Issues struct {
				Nodes    []node
				PageInfo struct {
					HasNextPage bool
					EndCursor   string
				}
			}
		}
		if err := s.do(issuesQuery, vars, &data); err != nil {
			return nil, err
		}
		for _, n := range data.Issues.Nodes {
			if !s.allowed(n.Team.Key) {
				continue
			}
			i := auto.Issue{Source: "linear", Key: n.ID, ID: n.Identifier, Title: n.Title, URL: n.URL, Body: n.Description, Status: n.State.Name}
			i.Watch = s.Settings.ByStatus() && !s.NewWork(n.State.Type, n.State.Name)
			for _, l := range n.Labels.Nodes {
				i.Labels = append(i.Labels, l.Name)
			}
			out = append(out, i)
		}
		next := data.Issues.PageInfo.EndCursor
		if !data.Issues.PageInfo.HasNextPage || next == "" || next == after {
			return out, nil
		}
		if page >= maxPages {
			fmt.Fprintf(Warn, "linear: stopped after %d pages; the rest are read on the next poll\n", maxPages)
			return out, nil
		}
		after = next
	}
}

func (s *Source) allowed(team string) bool {
	team = strings.ToUpper(team)
	for _, t := range s.Filters.Teams {
		if t == team {
			return true
		}
	}
	return false
}

// Moved is the status the last Report moved its issue to (auto.Mover).
func (s *Source) Moved() string { return s.moved }

// Report moves issue id (identifier or UUID) to the team's started or completed workflow
// state with the lowest position (see move), or a ready one to its review status (see review),
// attaches the PR url, then comments; the comment goes
// last so a retry after a failed move or attachment does not post it twice. Issues outside
// linear.team are refused. A completed report on an issue that is done or canceled already (Linear's own GitHub
// integration may have moved it) changes nothing.
func (s *Source) Report(id, state, pr string) error {
	s.moved = ""
	uid, team, typ, err := s.issueNow(id)
	if err != nil {
		return err
	}
	closed := typ == "completed" || typ == "canceled"
	switch {
	case state == "completed" && closed:
		return nil
	case state == "started" || state == "completed":
		s.moved, err = s.move(uid, team, state)
	case state == "ready" && !closed:
		s.moved, err = s.review(uid, team)
	}
	if err != nil {
		return err
	}
	if pr != "" {
		if err := s.attach(uid, pr); err != nil {
			return err
		}
	}
	return s.do(`mutation($input: CommentCreateInput!) { commentCreate(input: $input) { success } }`,
		map[string]any{"input": map[string]any{"issueId": uid, "body": auto.Comment(state, pr)}}, nil)
}

// issue resolves id (identifier or UUID) to its UUID and team key, refusing teams outside linear.team.
func (s *Source) issue(id string) (uid, team string, err error) {
	uid, team, _, err = s.issueNow(id)
	return uid, team, err
}

// issueNow is issue with the type of the state the issue is in.
func (s *Source) issueNow(id string) (uid, team, typ string, err error) {
	var is struct {
		Issue struct {
			ID    string
			Team  struct{ Key string }
			State struct{ Type string }
		}
	}
	if err := s.do(`query($id: String!) { issue(id: $id) { id team { key } state { type } } }`, map[string]any{"id": id}, &is); err != nil {
		return "", "", "", err
	}
	if is.Issue.ID == "" {
		return "", "", "", fmt.Errorf("linear: issue %s not found", id)
	}
	if !s.allowed(is.Issue.Team.Key) {
		return "", "", "", fmt.Errorf("linear: issue %s is in team %s, not in linear.team", id, is.Issue.Team.Key)
	}
	return is.Issue.ID, is.Issue.Team.Key, is.Issue.State.Type, nil
}

// move sets issue uid to team's workflow state of type stateType with the lowest position, one
// outside auto.statuses when there is any: work that starts or ends takes the card out of the
// status that approved it. The statuses of the spec step are never picked: that would ask for a spec
// nobody wanted. It returns the state's name, "" when that is one of auto.statuses.
func (s *Source) move(uid, team, stateType string) (string, error) {
	return s.moveTo(uid, team, stateType, "")
}

// review moves issue uid to the started status of team whose name contains "review", where a pull
// request waits to be merged. A team without one, or with one that only means something else to smithy
// (auto.statuses, the spec step), keeps the issue where it is.
func (s *Source) review(uid, team string) (string, error) {
	return s.moveTo(uid, team, "started", "review")
}

// moveTo is move among the states whose name contains part; with a part, it is no error when there is
// none.
func (s *Source) moveTo(uid, team, stateType, part string) (string, error) {
	var ws struct {
		WorkflowStates struct {
			Nodes []struct {
				ID, Name, Type string
				Position       float64
			}
		}
	}
	if err := s.do(`query($team: String!) { workflowStates(filter: { team: { key: { eq: $team } } }) { nodes { id name type position } } }`,
		map[string]any{"team": team}, &ws); err != nil {
		return "", err
	}
	sid, name, best, approved := "", "", 0.0, false
	for _, w := range ws.WorkflowStates.Nodes {
		a := s.Settings.Approved(w.Name)
		if s.Settings.InSpecStep(w.Name) || part != "" && (a || !strings.Contains(strings.ToLower(w.Name), part)) {
			continue
		}
		if w.Type == stateType && (sid == "" || approved && !a || approved == a && w.Position < best) {
			sid, name, best, approved = w.ID, w.Name, w.Position, a
		}
	}
	if sid == "" && part != "" {
		return "", nil
	}
	if sid == "" {
		return "", fmt.Errorf("linear: team %s has no %s workflow state", team, stateType)
	}
	if approved {
		name = ""
	}
	err := s.do(`mutation($id: String!, $input: IssueUpdateInput!) { issueUpdate(id: $id, input: $input) { success } }`,
		map[string]any{"id": uid, "input": map[string]any{"stateId": sid}}, nil)
	if err != nil {
		return "", err
	}
	return name, nil
}

// SetState moves issue id to its team's first workflow state of stateType (one of stateTypes) and
// returns that state's name as move does.
func (s *Source) SetState(id, stateType string) (string, error) {
	uid, team, err := s.issue(id)
	if err != nil {
		return "", err
	}
	return s.move(uid, team, stateType)
}

// SetReview moves issue id to its team's review status as a ready report does.
func (s *Source) SetReview(id string) (string, error) {
	uid, team, typ, err := s.issueNow(id)
	if err != nil || typ == "completed" || typ == "canceled" {
		return "", err
	}
	return s.review(uid, team)
}

func (s *Source) read(id string) (i auto.Issue, team string, err error) {
	var is struct{ Issue node }
	if err := s.do(`query($id: String!) { issue(id: $id) { id identifier title description url state { name type } team { key } } }`, map[string]any{"id": id}, &is); err != nil {
		return i, "", err
	}
	n := is.Issue
	if n.ID == "" {
		return i, "", fmt.Errorf("linear: issue %s not found", id)
	}
	if !s.allowed(n.Team.Key) {
		return i, "", fmt.Errorf("linear: issue %s is in team %s, not in linear.team", id, n.Team.Key)
	}
	return auto.Issue{Source: "linear", Key: n.ID, ID: n.Identifier, Title: n.Title, URL: n.URL, Body: n.Description, Status: n.State.Name}, n.Team.Key, nil
}

// Read returns issue id as it stands now (auto.Specer).
func (s *Source) Read(id string) (auto.Issue, error) {
	i, _, err := s.read(id)
	return i, err
}

// Write sets the description of issue was and, when given, its status, in one update (auto.Specer).
// Linear has no conditional update, so the issue is read again right before it: an edit since was
// was read gives auto.ErrChanged and writes nothing.
func (s *Source) Write(was auto.Issue, body, status string) error {
	input := map[string]any{"description": body}
	if status != "" {
		_, team, err := s.read(was.Key)
		if err != nil {
			return err
		}
		sid, err := s.stateID(team, status)
		if err != nil {
			return err
		}
		input["stateId"] = sid
	}
	cur, _, err := s.read(was.Key)
	if err != nil {
		return err
	}
	if cur.Body != was.Body || cur.Status != was.Status {
		return auto.ErrChanged
	}
	var res struct {
		IssueUpdate *struct{ Success bool }
	}
	if err := s.do(`mutation($id: String!, $input: IssueUpdateInput!) { issueUpdate(id: $id, input: $input) { success } }`,
		map[string]any{"id": cur.Key, "input": input}, &res); err != nil {
		return err
	}
	if res.IssueUpdate == nil || !res.IssueUpdate.Success {
		return fmt.Errorf("linear: issue %s was not updated", auto.Clean(was.ID))
	}
	return nil
}

// stateID is the id of team's workflow state named name, ignoring case.
func (s *Source) stateID(team, name string) (string, error) {
	var ws struct {
		WorkflowStates struct{ Nodes []struct{ ID, Name string } }
	}
	if err := s.do(`query($team: String!, $name: String!) { workflowStates(filter: { team: { key: { eq: $team } }, name: { eqIgnoreCase: $name } }) { nodes { id name } } }`,
		map[string]any{"team": team, "name": name}, &ws); err != nil {
		return "", err
	}
	for _, w := range ws.WorkflowStates.Nodes {
		if strings.EqualFold(w.Name, name) {
			return w.ID, nil
		}
	}
	return "", fmt.Errorf("linear: team %s: %w: %s", team, auto.ErrNoStatus, auto.Clean(name))
}

// AttachPR links url to issue id (UUID or identifier) as a "Pull request" attachment, once.
// Issues outside linear.team are refused.
func (s *Source) AttachPR(id, url string) error {
	uid, _, err := s.issue(id)
	if err != nil {
		return err
	}
	return s.attach(uid, url)
}

// attach takes a refusal for success when the link is there: Linear's GitHub integration links a pull
// request by its branch name, and attachmentLinkURL refuses a url the issue has.
func (s *Source) attach(id, url string) error {
	err := s.do(`mutation($issueId: String!, $url: String!, $title: String) { attachmentLinkURL(issueId: $issueId, url: $url, title: $title) { success } }`,
		map[string]any{"issueId": id, "url": url, "title": "Pull request"}, nil)
	if err == nil {
		return nil
	}
	var is struct {
		Issue struct {
			Attachments struct{ Nodes []struct{ URL string } }
		}
	}
	if s.do(`query($id: String!) { issue(id: $id) { attachments(first: 100) { nodes { url } } } }`, map[string]any{"id": id}, &is) != nil {
		return err
	}
	for _, a := range is.Issue.Attachments.Nodes {
		if a.URL == url {
			return nil
		}
	}
	return err
}

// Change is one issue as the board sync reads it: the fields Linear owns plus its state (Status is
// its name) and updatedAt (the sync cursor).
type Change struct {
	ID, Identifier, Title, Body, Status, StateType, UpdatedAt, URL string
	Priority                                                       int
	Labels                                                         []string
}

const changesQuery = `query($first: Int!, $after: String, $filter: IssueFilter) {
  issues(first: $first, after: $after, filter: $filter, orderBy: updatedAt) {
    nodes { id identifier title description url priority state { name type } labels { nodes { name } }
      team { key } updatedAt }
    pageInfo { hasNextPage endCursor }
  }
}`

// Changes lists issues in the linear.* filters for the board sync. With an empty cursor (the
// first sync) only issues in linear.states, auto.statuses or auto.spec_statuses are read; after that every issue updated
// at or after cursor (Linear's own updatedAt, so no clock skew), whatever its state, so edits to linked
// tasks are seen. The new cursor is the latest updatedAt read; it stays at cursor when the page
// cap cut the read short, since pages need not come oldest first.
func (s *Source) Changes(cursor string) ([]Change, string, error) {
	f := s.Filter(time.Time{})
	delete(f, "updatedAt")
	if cursor != "" {
		delete(f, "state")
		f["updatedAt"] = map[string]any{"gte": cursor}
	}
	var out []Change
	next, after := cursor, ""
	for page := 1; ; page++ {
		vars := map[string]any{"first": 50, "filter": f}
		if after != "" {
			vars["after"] = after
		}
		var data struct {
			Issues struct {
				Nodes []struct {
					ID, Identifier, Title, Description, URL, UpdatedAt string
					Priority                                           float64
					State                                              struct{ Name, Type string }
					Labels                                             struct{ Nodes []struct{ Name string } }
					Team                                               struct{ Key string }
				}
				PageInfo struct {
					HasNextPage bool
					EndCursor   string
				}
			}
		}
		if err := s.do(changesQuery, vars, &data); err != nil {
			return nil, cursor, err
		}
		for _, n := range data.Issues.Nodes {
			if !s.allowed(n.Team.Key) {
				continue
			}
			c := Change{ID: n.ID, Identifier: n.Identifier, Title: n.Title, Body: n.Description, URL: n.URL,
				Status: n.State.Name, StateType: n.State.Type, UpdatedAt: n.UpdatedAt, Priority: int(n.Priority)}
			for _, l := range n.Labels.Nodes {
				c.Labels = append(c.Labels, l.Name)
			}
			if c.UpdatedAt > next {
				next = c.UpdatedAt
			}
			out = append(out, c)
		}
		end := data.Issues.PageInfo.EndCursor
		if !data.Issues.PageInfo.HasNextPage || end == "" || end == after {
			return out, next, nil
		}
		if page >= maxPages {
			fmt.Fprintf(Warn, "linear: stopped after %d pages; the rest are read on the next sync\n", maxPages)
			return out, cursor, nil
		}
		after = end
	}
}

// NewWork reports whether an issue in the state named status counts as new work: its type is in
// linear.states or its name in auto.statuses or auto.spec_statuses.
func (s *Source) NewWork(stateType, status string) bool {
	return slices.Contains(s.Filters.States, stateType) || s.Settings.Approved(status) || s.Settings.InSpec(status)
}

// MissingStatuses lists, per name, the linear.team teams with no workflow state of that name (smithy
// doctor); a name every team has is left out.
func (s *Source) MissingStatuses(names []string) (map[string][]string, error) {
	var ws struct {
		WorkflowStates struct {
			Nodes []struct {
				Name string
				Team struct{ Key string }
			}
		}
	}
	s.client = &http.Client{Timeout: 10 * time.Second} // inside the daemon's 20 s cap on a doctor run
	var or []any
	for _, n := range names {
		or = append(or, map[string]any{"name": map[string]any{"eqIgnoreCase": n}})
	}
	if err := s.do(`query($filter: WorkflowStateFilter) { workflowStates(first: 250, filter: $filter) { nodes { name team { key } } } }`,
		map[string]any{"filter": map[string]any{"team": map[string]any{"key": map[string]any{"in": s.Filters.Teams}}, "or": or}}, &ws); err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, n := range names {
		for _, t := range s.Filters.Teams {
			has := false
			for _, w := range ws.WorkflowStates.Nodes {
				has = has || strings.EqualFold(w.Name, n) && strings.EqualFold(w.Team.Key, t)
			}
			if !has {
				out[n] = append(out[n], t)
			}
		}
	}
	return out, nil
}

// do posts one GraphQL request and decodes data into out (nil: ignored). Errors never carry
// the key, and API text in them is cleaned of escape sequences.
func (s *Source) do(query string, vars map[string]any, out any) error {
	body, _ := json.Marshal(map[string]any{"query": query, "variables": vars})
	req, err := http.NewRequest("POST", Endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("linear: %s", auto.Clean(err.Error()))
	}
	req.Header.Set("Authorization", s.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("linear: request failed: %s", auto.Clean(strings.ReplaceAll(err.Error(), s.key, "<key>")))
	}
	defer resp.Body.Close()
	r, rerr := strconv.Atoi(resp.Header.Get("X-RateLimit-Requests-Remaining"))
	if rerr == nil {
		s.remaining, s.hasRemaining = r, true
	}
	if rerr == nil && r < lowRemaining {
		warnOnce.Do(func() {
			fmt.Fprintf(Warn, "linear: rate limit low: %d requests left in this window\n", r)
		})
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	var res struct {
		Data   json.RawMessage
		Errors []struct{ Message string }
	}
	_ = json.Unmarshal(raw, &res)
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("linear: key rejected (HTTP %d): %w", resp.StatusCode, auto.ErrNoAccess)
	}
	if len(res.Errors) > 0 {
		var m []string
		for _, e := range res.Errors {
			m = append(m, auto.Clean(strings.ReplaceAll(e.Message, s.key, "<key>")))
		}
		return fmt.Errorf("linear: %s", strings.Join(m, "; "))
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("linear: HTTP %d", resp.StatusCode)
	}
	if out != nil {
		if err := json.Unmarshal(res.Data, out); err != nil {
			return fmt.Errorf("linear: bad response: %s", auto.Clean(err.Error()))
		}
	}
	return nil
}
