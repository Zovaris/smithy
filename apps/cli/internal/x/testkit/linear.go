package testkit

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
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
			ID, Team string
			Input    struct {
				ID, TeamID, StateID, Title, Description, Name, ProjectID string
				LabelIDs                                                 []string
			}
			Filter struct {
				Name struct{ Eq string }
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
		is := LinearIssue{ID: in.ID, Identifier: key, URL: "https://linear.app/acme/issue/" + key + "/a-slug", Title: in.Title, Body: in.Description,
			State: name, StateType: typ, Project: in.ProjectID, Labels: in.LabelIDs}
		l.issues = append(l.issues, is)
		if fault == "lost" {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		data(m{"issueCreate": m{"success": true, "issue": m{"identifier": is.Identifier, "url": is.URL}}})
	case strings.Contains(q.Query, "issueLabelCreate("):
		l.Labels = append(l.Labels, in.Name)
		data(m{"issueLabelCreate": m{"success": true, "issueLabel": m{"id": in.Name}}})
	case strings.Contains(q.Query, "issueLabels("):
		data(m{"issueLabels": m{"nodes": ids(l.Labels, func(n string) bool { return strings.EqualFold(n, "intake") })}})
	case strings.Contains(q.Query, "projects("):
		data(m{"projects": m{"nodes": ids(l.Projects, func(n string) bool { return n == q.Variables.Filter.Name.Eq })}})
	case strings.Contains(q.Query, "teams("):
		if q.Variables.Team != "TK" {
			data(m{"teams": m{"nodes": []m{}}})
			return
		}
		var sts []m
		for i, s := range l.States {
			name, typ, _ := strings.Cut(s, "/")
			sts = append(sts, m{"id": s, "name": name, "type": typ, "position": i})
		}
		data(m{"teams": m{"nodes": []m{{"id": "team-TK", "triageEnabled": l.Triage, "states": m{"nodes": sts}}}}})
	case strings.Contains(q.Query, "issue(id"):
		is, ok := find(q.Variables.ID)
		if !ok {
			fail("Entity not found: Issue")
			return
		}
		data(m{"issue": m{"id": is.ID, "identifier": is.Identifier, "url": is.URL, "team": m{"key": "TK"}}})
	case strings.Contains(q.Query, "issues("):
		nodes := []m{}
		for i, is := range l.issues {
			var ls []m
			for _, n := range is.Labels {
				ls = append(ls, m{"name": n})
			}
			nodes = append(nodes, m{"id": is.ID, "identifier": is.Identifier, "title": is.Title, "description": is.Body, "url": is.URL,
				"state": m{"name": is.State, "type": is.StateType}, "labels": m{"nodes": ls}, "team": m{"key": "TK"},
				"updatedAt": "2026-12-23T10:00:0" + strconv.Itoa(i%10) + ".000Z"})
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
	for i := range l.issues {
		if l.issues[i].Identifier == identifier {
			f(&l.issues[i])
		}
	}
}
