package linear

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
)

func specNode(body, status, team string) string {
	b, _ := json.Marshal(body)
	return `{"data":{"issue":{"id":"uuid-1","identifier":"ENG-1","title":"One","description":` + string(b) + `,"url":"u","state":{"name":"` + status + `","type":"unstarted"},"team":{"key":"` + team + `"}}}}`
}

func openSpec(t *testing.T) *Source {
	t.Helper()
	s, err := Open(auto.Settings{Mode: "labeled", Label: "auto", Statuses: []string{"Approved"}, SpecStatuses: []string{"Accepted"}, SpecReview: "Spec in review"})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

const reviewState = `{"data":{"workflowStates":{"nodes":[{"id":"s-rev","name":"Spec In Review"}]}}}`

// The text and the move are one mutation, on the issue as read right before it.
func TestWriteSetsTextAndStatusTogether(t *testing.T) {
	setup(t, map[string]string{"linear.team": "ENG"})
	node := specNode("a\r\nb ", "Accepted", "ENG")
	calls := fake(t, node, node, reviewState, node, `{"data":{"issueUpdate":{"success":true}}}`, node, `{"data":{"issueUpdate":{"success":true}}}`)
	s := openSpec(t)
	i, err := s.Read("uuid-1")
	if err != nil || i.Body != "a\r\nb " || i.Status != "Accepted" || i.ID != "ENG-1" {
		t.Fatalf("read %+v %v", i, err)
	}
	if err := s.Write(i, "a\r\nb \n\nspec", "Spec in review"); err != nil {
		t.Fatal(err)
	}
	in := (*calls)[4].Variables["input"].(map[string]any)
	if len(in) != 2 || in["description"] != "a\r\nb \n\nspec" || in["stateId"] != "s-rev" || (*calls)[4].Variables["id"] != "uuid-1" {
		t.Errorf("update = %+v", (*calls)[4].Variables)
	}
	if err := s.Write(i, "x", ""); err != nil {
		t.Fatal(err)
	}
	if in := (*calls)[6].Variables["input"].(map[string]any); len(in) != 1 || in["description"] != "x" {
		t.Errorf("without a status = %+v", in)
	}
}

func TestWriteRefusals(t *testing.T) {
	node := specNode("a", "Accepted", "ENG")
	was := auto.Issue{Key: "uuid-1", ID: "ENG-1", Body: "a", Status: "Accepted"}
	for name, c := range map[string]struct {
		answers []string
		status  string
		want    error
	}{
		"edited":         {[]string{specNode("a person's edit", "Accepted", "ENG")}, "", auto.ErrChanged},
		"moved":          {[]string{specNode("a", "Approved", "ENG")}, "", auto.ErrChanged},
		"no such status": {[]string{node, `{"data":{"workflowStates":{"nodes":[]}}}`}, "Spec in review", auto.ErrNoStatus},
		"other team":     {[]string{specNode("a", "Accepted", "SEC")}, "", nil},
		"not updated":    {[]string{node, `{"data":{"issueUpdate":{"success":false}}}`}, "", nil},
	} {
		t.Run(name, func(t *testing.T) {
			setup(t, map[string]string{"linear.team": "ENG"})
			calls := fake(t, c.answers...)
			err := openSpec(t).Write(was, "new", c.status)
			if err == nil || c.want != nil && !errors.Is(err, c.want) {
				t.Errorf("err = %v, want %v", err, c.want)
			}
			if n := len(*calls); name != "not updated" && strings.Contains((*calls)[n-1].Query, "mutation") {
				t.Error("it wrote")
			}
		})
	}
}

// Accepted (a started-type status here) is read, and offered, like the statuses that approve.
func TestPollReadsTheSpecStatuses(t *testing.T) {
	setup(t, map[string]string{"linear.team": "ENG"})
	calls := fake(t, issuesPage(stateNode("accepted", "started"), stateNode("In Progress", "started")))
	s := openSpec(t)
	got, err := s.Poll(time.Time{})
	if err != nil || len(got) != 2 || got[0].Watch || got[0].Status != "accepted" || !got[1].Watch {
		t.Fatalf("issues = %+v %v", got, err)
	}
	f, _ := json.Marshal((*calls)[0].Variables["filter"])
	if !strings.Contains(string(f), `{"name":{"eqIgnoreCase":"Accepted"}}`) {
		t.Errorf("filter = %s", f)
	}
}

// A build's report never parks the card in a status of the spec step, even the first of its type.
func TestReportNeverMovesIntoTheSpecStep(t *testing.T) {
	setup(t, map[string]string{"linear.team": "ENG"})
	issue := `{"data":{"issue":{"id":"uuid-1","team":{"key":"ENG"}}}}`
	calls := fake(t, issue, `{"data":{"workflowStates":{"nodes":[{"id":"a","name":"Accepted","type":"started","position":1},{"id":"r","name":"Spec in review","type":"started","position":2},{"id":"p","name":"In Progress","type":"started","position":3}]}}}`, `{"data":{}}`, `{"data":{}}`)
	if err := openSpec(t).Report("ENG-1", "started", ""); err != nil {
		t.Fatal(err)
	}
	if got := (*calls)[2].Variables["input"].(map[string]any)["stateId"]; got != "p" {
		t.Errorf("moved to %v, want In Progress", got)
	}
}
