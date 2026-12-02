package tools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

// Jobs runs shell commands as background tasks the smithy daemon owns, so a long command outlives
// the tool call and shows in /tasks.
type Jobs interface {
	Start(argv, env []string, dir, cmd string) Job
	// Get is the job with id, nil when there is none.
	Get(id string) Job
	// After is how long a shell call waits before the command moves to the background; 0 never.
	After() time.Duration
}

// Job is one background task.
type Job interface {
	ID() string
	Done() <-chan struct{}
	// Status is the job's state (running, done, failed, stopped), exit code and output so far.
	Status() (state string, code int, out string)
	Stop()
}

type jobsKey struct{}

// WithJobs makes the shell tool run commands as jobs and the job tool reach them.
func WithJobs(ctx context.Context, j Jobs) context.Context {
	return context.WithValue(ctx, jobsKey{}, j)
}

func jobsFrom(ctx context.Context) Jobs {
	j, _ := ctx.Value(jobsKey{}).(Jobs)
	return j
}

// shellJob runs a shell call as a job: in place up to the call's timeout, or the background
// threshold when that is shorter, after which the command keeps running as a background task.
func (s *Set) shellJob(ctx context.Context, jobs Jobs, argv []string, a args, d time.Duration) (string, error) {
	j := jobs.Start(argv, scrubEnv(os.Environ()), s.Cwd, a.Command)
	if a.Background {
		return fmt.Sprintf("started background task %s; read its output or stop it with the job tool", j.ID()), nil
	}
	after := jobs.After()
	moves := after > 0 && after < d
	if moves {
		d = after
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-j.Done():
		_, code, out := j.Status()
		text, err := s.overflow([]byte(out))
		if err != nil {
			return "", err
		}
		if code != 0 {
			return "", fmt.Errorf("%s[exit status %d]", text, code)
		}
		return text, nil
	case <-ctx.Done():
		j.Stop()
		return "", ctx.Err()
	case <-t.C:
	}
	_, _, out := j.Status()
	if !moves {
		j.Stop()
		return "", fmt.Errorf("%stimed out after %s", out, d)
	}
	return fmt.Sprintf("%s\n[still running after %s: moved to background task %s; read its output or stop it with the job tool]", out, d, j.ID()), nil
}

// job is the job tool: a background task's state and output, after waiting up to wait seconds
// for it to end, or stopping it.
func (s *Set) job(ctx context.Context, a args) (string, error) {
	jobs := jobsFrom(ctx)
	if jobs == nil {
		return "", errors.New("background tasks need the smithy daemon")
	}
	j := jobs.Get(a.ID)
	if j == nil {
		return "", fmt.Errorf("no background task %q", a.ID)
	}
	switch {
	case a.Stop:
		j.Stop()
		<-j.Done()
	case a.Wait > 0:
		t := time.NewTimer(min(time.Duration(a.Wait)*time.Second, MaxTimeout))
		defer t.Stop()
		select {
		case <-j.Done():
		case <-t.C:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	state, code, out := j.Status()
	head := j.ID() + " " + state
	if state != "running" && state != "stopped" {
		head += fmt.Sprintf(", exit %d", code)
	}
	text, err := s.overflow([]byte(out))
	if err != nil {
		return "", err
	}
	return head + "\n" + text, nil
}
