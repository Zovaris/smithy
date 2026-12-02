//go:build harness

package chat

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/internal/api"
)

type jobSessions struct {
	shellSessions
	jobs    []api.Job
	stopped []string
}

func (f *jobSessions) Jobs(context.Context) ([]api.Job, error) { return f.jobs, nil }
func (f *jobSessions) Job(_ context.Context, id string) (api.Job, error) {
	for _, j := range f.jobs {
		if j.ID == id {
			j.Lines = []api.ShellLine{{Text: "compiling"}, {Text: "warning: x", Err: true}}
			return j, nil
		}
	}
	return api.Job{}, nil
}
func (f *jobSessions) StopJob(_ context.Context, id string) error {
	f.stopped = append(f.stopped, id)
	return nil
}

func TestBangAmpersandRunsInTheBackground(t *testing.T) {
	t.Parallel()
	f := &jobSessions{shellSessions: shellSessions{run: api.ShellRun{ID: "j1", Running: true}}}
	m := newChatTest(0)
	m.height = 30
	m.sess = f
	m.current = "s1"
	m.sessions = []chatSession{{id: "s1", dir: "/work/proj"}}
	m = typeIn(m, "!& make build")
	m = cpress(m, ckey("enter"))
	if len(f.ran) != 1 || f.ran[0] != [2]string{"s1", "make build"} || !f.bg[0] {
		t.Fatalf("daemon runs %v bg %v", f.ran, f.bg)
	}
	if out := screen(m); !strings.Contains(out, "$ make build") || !strings.Contains(out, "in the background as task j1") {
		t.Fatalf("running block:\n%s", out)
	}
	m = shellEv(t, m, "s1", api.ShellRun{ID: "j1", Cmd: "make build", Lines: []api.ShellLine{{Text: "built"}}, Bg: true, TookMS: 40000})
	out := screen(m)
	if strings.Count(out, "$ make build") != 1 || !strings.Contains(out, "built") || strings.Contains(out, "in the background") {
		t.Fatalf("finished block:\n%s", out)
	}
	if !strings.Contains(m.noise[len(m.noise)-1].text, "task j1 finished: make build") {
		t.Fatalf("no finish notice: %v", m.noise)
	}
	m = typeIn(m, "!ls")
	m = cpress(m, ckey("enter"))
	if len(f.bg) != 2 || f.bg[1] {
		t.Fatalf("plain !cmd sent as background: %v", f.bg)
	}
}

func TestTasksPanelListsAttachesAndStops(t *testing.T) {
	t.Parallel()
	now := time.Now().UnixMilli()
	f := &jobSessions{jobs: []api.Job{
		{ID: "j2", Session: "s1", Cmd: "go test ./...", State: api.JobRunning, Started: now},
		{ID: "j1", Session: "s1", Cmd: "npm run build", State: api.JobFailed, Code: 2, Agent: true, TookMS: 3000},
	}}
	m := newChatTest(0)
	m.width, m.height = 120, 36
	m.sess = f
	m.current = "s1"
	m = typeIn(m, "/tasks")
	m = cpress(m, ckey("enter"))
	out := screen(m)
	if m.overlay != overlayJobs || !strings.Contains(out, "Background tasks") || !strings.Contains(out, "go test ./...") || !strings.Contains(out, "exit 2") {
		t.Fatalf("list:\n%s", out)
	}
	m = cpress(m, ckey("enter"))
	if out := screen(m); !strings.Contains(out, "compiling") || !strings.Contains(out, "warning: x") || !strings.Contains(out, "j2") {
		t.Fatalf("attached:\n%s", out)
	}
	m = cpress(m, ckey("x"))
	if len(f.stopped) != 1 || f.stopped[0] != "j2" {
		t.Fatalf("stop: %v", f.stopped)
	}
	m = cpress(m, ckey("esc"))
	m = cpress(m, ckey("esc"))
	if m.overlay != overlayNone {
		t.Fatal("esc twice closes")
	}
	m = cpress(m, ckey("ctrl+t"))
	if m.overlay != overlayJobs {
		t.Fatal("ctrl+t opens the tasks")
	}
}
