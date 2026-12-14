package daemon

import (
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

func jobSession(t *testing.T) (*Server, string, string) {
	t.Helper()
	sv, url, _ := sessionTest(t, func(ctx context.Context, msg string, h []Exchange, e Emit) (string, error) { return "ok", nil })
	_, m := post(t, url+"/v1/sessions", `{"agent":"claude","dir":"`+t.TempDir()+`","message":"hi"}`)
	id := m["id"].(string)
	waitStatus(t, sv, id, StatusDone)
	return sv, url, id
}

func getJob(t *testing.T, url, id string) api.Job {
	t.Helper()
	res := do(t, "GET", url+"/v1/jobs/"+id, "", auth)
	defer res.Body.Close()
	var j api.Job
	b, _ := io.ReadAll(res.Body)
	if err := json.Unmarshal(b, &j); err != nil || res.StatusCode != 200 {
		t.Fatalf("GET job %s: %d %s", id, res.StatusCode, b)
	}
	return j
}

func waitJob(t *testing.T, url, id string) api.Job {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if j := getJob(t, url, id); j.State != api.JobRunning {
			return j
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("job %s still running", id)
	return api.Job{}
}

func shellEvents(t *testing.T, sv *Server, session string) []ShellRun {
	t.Helper()
	evs, err := sv.st.Since(0)
	if err != nil {
		t.Fatal(err)
	}
	var out []ShellRun
	for _, e := range evs {
		if e.Kind == KindSessionShell && e.Session == session {
			var r ShellRun
			json.Unmarshal(e.Data, &r)
			out = append(out, r)
		}
	}
	return out
}

func TestShellInBackgroundIsADaemonJob(t *testing.T) {
	sv, url, id := jobSession(t)
	code, m := post(t, url+"/v1/sessions/"+id+"/shell", `{"cmd":"echo a; sleep 0.3; echo b","background":true}`)
	if code != 202 || m["running"] != true || m["id"] == "" {
		t.Fatalf("background start: %d %v", code, m)
	}
	jid := m["id"].(string)
	res := do(t, "GET", url+"/v1/jobs", "", auth)
	var list []api.Job
	json.NewDecoder(res.Body).Decode(&list)
	res.Body.Close()
	if len(list) != 1 || list[0].ID != jid || list[0].Session != id || list[0].Cmd != "echo a; sleep 0.3; echo b" {
		t.Fatalf("list: %+v", list)
	}
	j := waitJob(t, url, jid)
	if j.State != api.JobDone || j.Code != 0 || len(j.Lines) != 2 || j.Lines[1].Text != "b" {
		t.Fatalf("finished job: %+v", j)
	}
	runs := shellEvents(t, sv, id)
	if len(runs) != 1 || runs[0].ID != jid || !runs[0].Bg || runs[0].Running || len(runs[0].Lines) != 2 {
		t.Fatalf("transcript: %+v", runs)
	}
}

func TestShellAutoBackgroundsPastTheThreshold(t *testing.T) {
	sv, url, id := jobSession(t)
	sv.JobAfter = 100 * time.Millisecond
	code, m := post(t, url+"/v1/sessions/"+id+"/shell", `{"cmd":"echo quick"}`)
	if code != 200 || m["running"] == true || m["bg"] == true {
		t.Fatalf("a quick command answers in place: %d %v", code, m)
	}
	start := time.Now()
	code, m = post(t, url+"/v1/sessions/"+id+"/shell", `{"cmd":"sleep 0.5; echo slow; exit 4"}`)
	if code != 202 || m["running"] != true || time.Since(start) > 400*time.Millisecond {
		t.Fatalf("slow command: %d %v after %s", code, m, time.Since(start))
	}
	j := waitJob(t, url, m["id"].(string))
	if j.State != api.JobFailed || j.Code != 4 {
		t.Fatalf("exit code: %+v", j)
	}
	runs := shellEvents(t, sv, id)
	if len(runs) != 2 || runs[0].Bg || !runs[1].Bg || runs[1].Code != 4 {
		t.Fatalf("transcript: %+v", runs)
	}
}

func TestStopJob(t *testing.T) {
	_, url, id := jobSession(t)
	_, m := post(t, url+"/v1/sessions/"+id+"/shell", `{"cmd":"echo started; sleep 30","background":true}`)
	jid := m["id"].(string)
	if code, _ := post(t, url+"/v1/jobs/nope/stop", `{}`); code != 404 {
		t.Fatalf("unknown job: %d", code)
	}
	start := time.Now()
	if code, m := post(t, url+"/v1/jobs/"+jid+"/stop", `{}`); code != 200 {
		t.Fatalf("stop: %d %v", code, m)
	}
	j := waitJob(t, url, jid)
	if j.State != api.JobStopped || time.Since(start) > 5*time.Second {
		t.Fatalf("stopped: %+v", j)
	}
	if res := do(t, "POST", url+"/v1/jobs/"+jid+"/stop", `{}`, map[string]string{LoginHeader: "me@example.com"}); res.StatusCode != 403 {
		t.Fatalf("a tailnet login cannot stop a job: %d", res.StatusCode)
	}
}

func TestJobsOnTheLiveChannel(t *testing.T) {
	sv, url, id := jobSession(t)
	_ = sv
	c, err := liveDial(t, url, "?ticket="+ticketFor(t, url, auth), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_, m := post(t, url+"/v1/sessions/"+id+"/shell", `{"cmd":"echo one; sleep 0.2; echo two","background":true}`)
	jid := m["id"].(string)
	_ = c.WriteText([]byte(`{"id":1,"method":"subscribe","params":{"topics":["jobs","job/` + jid + `"],"since":{"jobs":0,"job/` + jid + `":0}}}`))
	var states []string
	var lines []string
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && !(len(states) > 0 && states[len(states)-1] == api.JobDone && len(lines) >= 2) {
		msg := liveNext(t, c)
		switch msg.Topic {
		case TopicJobs:
			var j api.Job
			if json.Unmarshal(msg.Data, &j) == nil && j.ID == jid {
				states = append(states, j.State)
			}
		case "job/" + jid:
			var o api.JobOutput
			json.Unmarshal(msg.Data, &o)
			for _, l := range o.Lines {
				lines = append(lines, l.Text)
			}
		}
	}
	if len(states) == 0 || states[len(states)-1] != api.JobDone || strings.Join(lines, ",") != "one,two" {
		t.Fatalf("states %v lines %v", states, lines)
	}
}

func TestJobSnapshot(t *testing.T) {
	t.Parallel()
	sv, _ := newTest(t, filepath.Join(t.TempDir(), "s.db"))
	j := sv.StartJob(JobSpec{Cmd: "echo hi", Dir: t.TempDir()})
	<-j.Done()
	d, ok := sv.jobSnapshot(TopicJobs)
	if list, _ := d.([]api.Job); !ok || len(list) != 1 || list[0].Lines != nil {
		t.Fatalf("jobs snapshot: %v %v", d, ok)
	}
	d, ok = sv.jobSnapshot("job/" + j.ID())
	if o, _ := d.(api.JobOutput); !ok || len(o.Lines) != 1 || o.Lines[0].Text != "hi" {
		t.Fatalf("output snapshot: %v %v", d, ok)
	}
}

func TestAgentJobsStayOutOfTheTranscript(t *testing.T) {
	sv, url, id := jobSession(t)
	aj := agentJobs{sv: sv, session: id}
	j := aj.Start([]string{"sh", "-c", "echo from agent"}, nil, t.TempDir(), "echo from agent")
	<-j.Done()
	if st, code, out := j.Status(); st != api.JobDone || code != 0 || out != "from agent\n" {
		t.Fatalf("status %q %d %q", st, code, out)
	}
	if (agentJobs{sv: sv, session: "other"}).Get(j.ID()) != nil || aj.Get(j.ID()) == nil {
		t.Fatal("a session reaches only its own jobs")
	}
	if g := getJob(t, url, j.ID()); !g.Agent || g.Session != id {
		t.Fatalf("listed: %+v", g)
	}
	if runs := shellEvents(t, sv, id); len(runs) != 0 {
		t.Fatalf("agent job in the transcript: %+v", runs)
	}
}
