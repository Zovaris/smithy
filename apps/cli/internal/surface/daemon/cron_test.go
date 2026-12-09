package daemon

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/work/workflow"
)

type sessionCalls struct {
	mu sync.Mutex
	l  []workflow.SessionCall
}

func (s *sessionCalls) all() []workflow.SessionCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]workflow.SessionCall(nil), s.l...)
}

func scheduledTest(t *testing.T) (*Server, string, *sessionCalls) {
	t.Helper()
	sv, u, _ := workflowTest(t)
	calls := &sessionCalls{}
	sv.Workflows.Env.Session = func(_ context.Context, c workflow.SessionCall) (string, error) {
		calls.mu.Lock()
		defer calls.mu.Unlock()
		calls.l = append(calls.l, c)
		return "s-9", nil
	}
	sv.Workflows.Env.SessionWait = func(context.Context, string) (string, float64, error) { return StatusDone, 0.12, nil }
	return sv, u, calls
}

func TestScheduledSaveRunNowAndNote(t *testing.T) {
	sv, u, calls := scheduledTest(t)
	body := `{"name":"brief","cron":"30 8 * * 1-5","dir":"/tmp","task":{"prompt":"Brief me","agent":"claude","model":"haiku","effort":"low","template":"briefing"}}`
	if res := do(t, "PUT", u+"/v1/cron/brief", body, auth); res.StatusCode != 200 {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("save: %d %s", res.StatusCode, b)
	}
	var l CronList
	json.NewDecoder(do(t, "GET", u+"/v1/cron", "", auth).Body).Decode(&l)
	if len(l.Tasks) != 1 || !l.Tasks[0].Enabled || l.Tasks[0].Every != "weekdays at 08:30" || len(l.Templates) < 7 {
		t.Fatalf("%+v", l)
	}
	if res := do(t, "POST", u+"/v1/cron/brief/run", "{}", auth); res.StatusCode != 202 {
		t.Fatalf("run: %d", res.StatusCode)
	}
	var d ScheduleDetail
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline) && len(d.History) == 0; time.Sleep(20 * time.Millisecond) {
		json.NewDecoder(do(t, "GET", u+"/v1/schedules/brief", "", auth).Body).Decode(&d)
	}
	if len(d.History) != 1 || d.History[0].Trigger != workflow.TriggerManual || d.History[0].CostUSD != 0.12 || len(calls.all()) != 1 || calls.all()[0].Model != "haiku" {
		t.Fatalf("%+v %+v", d.History, calls.all())
	}
	var note string
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline) && note == ""; time.Sleep(20 * time.Millisecond) {
		evs, _ := sv.st.Since(0)
		for _, e := range evs {
			if n, ok := NoteOf(e); ok && e.Kind == KindWorkflowNote && strings.Contains(n.Title, "brief") {
				note = n.Title + " " + n.Text
			}
		}
	}
	if !strings.Contains(note, "Cron brief: ok") || !strings.Contains(note, "session s-9") {
		t.Fatalf("note %q", note)
	}
}

func TestScheduledRefusesPlainSchedulesAndBadTasks(t *testing.T) {
	_, u, _ := scheduledTest(t)
	do(t, "POST", u+"/v1/schedules", `{"name":"nightly","workflow":"hello","cron":"0 9 * * *"}`, auth)
	for name, body := range map[string]string{
		"nightly": `{"name":"nightly","cron":"0 9 * * *","task":{"prompt":"x"}}`,
		"empty":   `{"name":"empty","cron":"0 9 * * *","task":{"prompt":" "}}`,
		"other":   `{"name":"x","cron":"0 9 * * *","task":{"prompt":"x"}}`,
		"merged":  `{"name":"merged","github":{"event":"pr_merged"},"task":{"prompt":"x"}}`,
	} {
		if res := do(t, "PUT", u+"/v1/cron/"+name, body, auth); res.StatusCode != 400 {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
	}
}

func TestMergedPRWebhookStartsTask(t *testing.T) {
	sv, u, calls := scheduledTest(t)
	do(t, "PUT", u+"/v1/cron/notes", `{"name":"notes","github":{"event":"pr_merged","repo":"o/r"},"task":{"prompt":"Draft notes"}}`, auth)
	t.Setenv("GITHUB_WEBHOOK_API_KEY", "s3cret")
	for _, merged := range []string{"false", "true"} {
		body := `{"action":"closed","repository":{"full_name":"o/r"},"pull_request":{"number":7,"title":"Fix","merged":` + merged + `,"html_url":"https://github.com/o/r/pull/7"}}`
		hookPost(t, u+"/v1/hooks/github", body, map[string]string{"X-Hub-Signature-256": "sha256=" + sign("s3cret", body), "X-GitHub-Event": "pull_request"})
	}
	sv.Workflows.Wait()
	if len(calls.all()) != 1 || !strings.HasSuffix(calls.all()[0].Prompt, "Merged PR: https://github.com/o/r/pull/7") {
		t.Fatalf("%+v", calls.all())
	}
}

func TestRunNowWorkflowTemplateAndPrompt(t *testing.T) {
	sv, u, calls := scheduledTest(t)
	var out RunStarted
	res := do(t, "POST", u+"/v1/run", `{"workflow":"hello","via":"cli"}`, auth)
	json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode != 202 || out.Workflow != "hello" {
		t.Fatalf("workflow: %d %+v", res.StatusCode, out)
	}
	sv.Workflows.Wait()
	res = do(t, "POST", u+"/v1/run", `{"prompt":"Say hi","save":"say-hi","agent":"claude","model":"haiku"}`, auth)
	if res.StatusCode != 202 {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("save: %d %s", res.StatusCode, b)
	}
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline) && len(calls.all()) == 0; {
		time.Sleep(20 * time.Millisecond)
	}
	if len(calls.all()) != 1 || calls.all()[0].Prompt != "Say hi" || calls.all()[0].Model != "haiku" {
		t.Fatalf("%+v", calls.all())
	}
	if _, _, err := sv.Workflows.Store.Get("say-hi"); err != nil {
		t.Fatal(err)
	}
	if res := do(t, "POST", u+"/v1/run", `{"prompt":"again","save":"say-hi"}`, auth); res.StatusCode != 409 {
		t.Fatalf("taken name: %d", res.StatusCode)
	}
	if res := do(t, "POST", u+"/v1/run", `{"workflow":"nope"}`, auth); res.StatusCode != 404 {
		t.Fatalf("unknown: %d", res.StatusCode)
	}
	sv.Workflows.Wait()
}
