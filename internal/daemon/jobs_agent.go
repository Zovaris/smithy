//go:build harness

package daemon

import (
	"strings"
	"time"

	"github.com/Zovaris/smithy/internal/apiloop/tools"
)

// agentJobs runs one session's agent shell commands as jobs (tools.Jobs).
type agentJobs struct {
	sv      *Server
	session string
}

func (a agentJobs) Start(argv, env []string, dir, cmd string) tools.Job {
	return agentJob{a.sv.StartJob(JobSpec{Session: a.session, Agent: true, Cmd: cmd, Dir: dir, Argv: argv, Env: env})}
}

func (a agentJobs) Get(id string) tools.Job {
	if j := a.sv.job(id); j != nil && j.j.Session == a.session {
		return agentJob{j}
	}
	return nil
}

func (a agentJobs) After() time.Duration { return a.sv.jobAfter() }

type agentJob struct{ *Job }

// Status is the job's state, exit code and output so far as text.
func (j agentJob) Status() (string, int, string) {
	v := j.View(true)
	var b strings.Builder
	for _, l := range v.Lines {
		b.WriteString(l.Text + "\n")
	}
	return v.State, v.Code, b.String()
}
