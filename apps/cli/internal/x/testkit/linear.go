package testkit

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Linear is a fake Linear with one team, TK, that keeps the issues created on it. Like the real one
// it refuses an id it already has.
type Linear struct {
	mu sync.Mutex
	// Triage is the team's triageEnabled. States are its workflow states as "name/type".
	Triage bool
	States []string
	// Labels are its label names; Projects its project names.
	Labels, Projects []string
	// Fault, when set, sees each issueCreate (counted from 1) and may break it: "error" refuses it,
	// "lost" makes the issue but answers with an error.
	Fault func(n int) string

	issues  []LinearIssue
	creates int
	other   []string
}

// LinearIssue is one issue created on the fake.
type LinearIssue struct {
	ID, Identifier, URL, Title, Body, State, StateType, Project string
	Labels                                                      []string
	// Links are the PRs attached to it, Comments its comments.
	Links, Comments []string
	// BlockedBy are the ids of the issues that block it.
	BlockedBy []string

	edits int // moves its updatedAt
}

// Issues are the issues created so far.
func (l *Linear) Issues() []LinearIssue {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.issues)
}

// Creates counts the issueCreate calls, failed ones too.
func (l *Linear) Creates() int { l.mu.Lock(); defer l.mu.Unlock(); return l.creates }

// Unknown are the queries the fake did not know.
func (l *Linear) Unknown() []string { l.mu.Lock(); defer l.mu.Unlock(); return slices.Clone(l.other) }

func (l *Linear) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var q struct {
		Query     string
		Variables struct {
			ID, Team, Name, IssueID, URL string
			Input                        struct {
				ID, TeamID, StateID, Title, Name, ProjectID, IssueID, RelatedIssueID, Type, Body string
				Description                                                                      *string
				LabelIDs                                                                         []string
			}
			Filter struct {
				Name struct{ Eq, EqIgnoreCase string }
				ID   struct{ In []string }
			}
		}
	}
	_ = json.NewDecoder(r.Body).Decode(&q)
	type m = map[string]any
	data := func(v m) { _ = json.NewEncoder(w).Encode(m{"data": v}) }
	fail := func(msg string) { _ = json.NewEncoder(w).Encode(m{"errors": []m{{"message": msg}}}) }
	ids := func(names []string, match func(string) bool) []m {
		out := []m{}
		for _, n := range names {
			if match(n) {
				out = append(out, m{"id": n})
			}
		}
		return out
	}
	find := func(id string) (LinearIssue, bool) {
		i := slices.IndexFunc(l.issues, func(x LinearIssue) bool { return x.ID == id || x.Identifier == id })
		if i < 0 {
			return LinearIssue{}, false
		}
		return l.issues[i], true
	}
	node := func(is LinearIssue) m {
		ls := []m{}
		for _, n := range is.Labels {
			ls = append(ls, m{"name": n})
		}
		blockers := []m{}
		for _, b := range is.BlockedBy {
			if x, ok := find(b); ok {
				blockers = append(blockers, m{"type": "blocks", "issue": m{"id": x.ID, "identifier": x.Identifier, "state": m{"type": x.StateType}}})
			}
		}
		return m{"id": is.ID, "identifier": is.Identifier, "title": is.Title, "description": is.Body, "url": is.URL,
			"state": m{"name": is.State, "type": is.StateType}, "labels": m{"nodes": ls}, "team": m{"key": "TK"},
			"inverseRelations": m{"nodes": blockers},
			"updatedAt":        time.Date(2026, 12, 23, 10, is.edits, 0, 0, time.UTC).Format("2006-01-02T15:04:05.000Z")}
	}
	states := func(name string) []m {
		out := []m{}
		for i, s := range l.States {
			n, typ, _ := strings.Cut(s, "/")
			if name == "" || strings.EqualFold(n, name) {
				out = append(out, m{"id": s, "name": n, "type": typ, "position": i, "team": m{"key": "TK"}})
			}
		}
		return out
	}
	in := q.Variables.Input
	switch {
	case strings.Contains(q.Query, "issueCreate("):
		l.creates++
		fault := ""
		if l.Fault != nil {
			fault = l.Fault(l.creates)
		}
		if _, dup := find(in.ID); dup {
			fail("Entity already exists")
			return
		}
		if fault == "error" || in.TeamID != "team-TK" {
			fail("cannot create the issue")
			return
		}
		name, typ, _ := strings.Cut(in.StateID, "/")
		key := "TK-" + strconv.Itoa(len(l.issues)+1)
		body := ""
		if in.Description != nil {
			body = *in.Description
		}
		is := LinearIssue{ID: in.ID, Identifier: key, URL: "https://linear.app/acme/issue/" + key + "/a-slug", Title: in.Title, Body: body,
			State: name, StateType: typ, Project: in.ProjectID, Labels: in.LabelIDs}
		l.issues = append(l.issues, is)
		if fault == "lost" {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		data(m{"issueCreate": m{"success": true, "issue": m{"identifier": is.Identifier, "url": is.URL}}})
	case strings.Contains(q.Query, "issueRelationCreate("):
		if in.Type != "blocks" {
			fail("only blocks is known")
			return
		}
		l.edit(in.RelatedIssueID, func(is *LinearIssue) { is.BlockedBy = append(is.BlockedBy, in.IssueID) })
		data(m{"issueRelationCreate": m{"success": true}})
	case strings.Contains(q.Query, "issueLabelCreate("):
		l.Labels = append(l.Labels, in.Name)
		data(m{"issueLabelCreate": m{"success": true, "issueLabel": m{"id": in.Name}}})
	case strings.Contains(q.Query, "issueLabels("):
		data(m{"issueLabels": m{"nodes": ids(l.Labels, func(n string) bool { return strings.EqualFold(n, q.Variables.Filter.Name.EqIgnoreCase) })}})
	case strings.Contains(q.Query, "projects("):
		data(m{"projects": m{"nodes": ids(l.Projects, func(n string) bool { return n == q.Variables.Filter.Name.Eq })}})
	case strings.Contains(q.Query, "teams("):
		if q.Variables.Team != "TK" {
			data(m{"teams": m{"nodes": []m{}}})
			return
		}
		data(m{"teams": m{"nodes": []m{{"id": "team-TK", "triageEnabled": l.Triage, "states": m{"nodes": states("")}}}}})
	case strings.Contains(q.Query, "workflowStates("):
		data(m{"workflowStates": m{"nodes": states(q.Variables.Name)}})
	case strings.Contains(q.Query, "issueUpdate("):
		l.edit(q.Variables.ID, func(is *LinearIssue) {
			if in.Description != nil {
				is.Body = *in.Description
			}
			if in.StateID != "" {
				is.State, is.StateType, _ = strings.Cut(in.StateID, "/")
			}
		})
		data(m{"issueUpdate": m{"success": true}})
	case strings.Contains(q.Query, "commentCreate("):
		l.edit(in.IssueID, func(is *LinearIssue) { is.Comments = append(is.Comments, in.Body) })
		data(m{"commentCreate": m{"success": true}})
	case strings.Contains(q.Query, "attachmentLinkURL("):
		l.edit(q.Variables.IssueID, func(is *LinearIssue) { is.Links = append(is.Links, q.Variables.URL) })
		data(m{"attachmentLinkURL": m{"success": true}})
	case strings.Contains(q.Query, "issue(id"):
		is, ok := find(q.Variables.ID)
		if !ok {
			fail("Entity not found: Issue")
			return
		}
		data(m{"issue": node(is)})
	case strings.Contains(q.Query, "issues("):
		nodes := []m{}
		for _, is := range l.issues {
			if in := q.Variables.Filter.ID.In; len(in) == 0 || slices.Contains(in, is.ID) {
				nodes = append(nodes, node(is))
			}
		}
		data(m{"issues": m{"nodes": nodes, "pageInfo": m{"hasNextPage": false}}})
	default:
		l.other = append(l.other, q.Query)
		fail("unknown query")
	}
}

// Edit changes the issue identifier as a person would in Linear.
func (l *Linear) Edit(identifier string, f func(*LinearIssue)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.edit(identifier, f)
}

func (l *Linear) edit(id string, f func(*LinearIssue)) {
	for i := range l.issues {
		if is := &l.issues[i]; is.Identifier == id || is.ID == id {
			f(is)
			is.edits++
		}
	}
}
