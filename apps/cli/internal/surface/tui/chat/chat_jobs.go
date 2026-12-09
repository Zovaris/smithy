package chat

import (
	"context"
	"fmt"
	"image/color"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

var _ jobsAPI = (*api.Client)(nil)

// jobsAPI is the daemon's background tasks: commands it keeps running past the chat.
type jobsAPI interface {
	Jobs(ctx context.Context) ([]api.Job, error)
	Job(ctx context.Context, id string) (api.Job, error)
	StopJob(ctx context.Context, id string) error
}

// jobsPanel is /tasks: the list, or one task's output when attached.
type jobsPanel struct {
	sel    int
	list   []api.Job
	attach string
	out    api.Job
	err    string
	seq    int // which open of the panel a refresh belongs to
}

type jobsMsg struct {
	seq  int
	list []api.Job
	one  *api.Job
	err  error
}

type jobsTickMsg struct{ seq int }

// jobsEvery is how often an open /tasks refreshes.
const jobsEvery = time.Second

func (m chatView) openJobs() (chatView, tea.Cmd) {
	if _, ok := m.sess.(jobsAPI); !ok {
		m.system("background tasks need the daemon")
		return m, nil
	}
	m.jobs = jobsPanel{seq: m.jobs.seq + 1}
	m.overlay = overlayJobs
	return m, m.loadJobs()
}

// loadJobs fetches the list, and the attached task with its output.
func (m chatView) loadJobs() tea.Cmd {
	ja, _ := m.sess.(jobsAPI)
	if ja == nil {
		return nil
	}
	seq, id := m.jobs.seq, m.jobs.attach
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		list, err := ja.Jobs(ctx)
		msg := jobsMsg{seq: seq, list: list, err: err}
		if id != "" && err == nil {
			j, err := ja.Job(ctx, id)
			msg.one, msg.err = &j, err
		}
		return msg
	}
}

func (m chatView) jobsLoaded(msg jobsMsg) (chatView, tea.Cmd) {
	if msg.seq != m.jobs.seq || m.overlay != overlayJobs {
		return m, nil
	}
	m.jobs.err = ""
	if msg.err != nil {
		m.jobs.err = msg.err.Error()
	} else {
		m.jobs.list = msg.list
		m.jobs.sel = min(m.jobs.sel, max(len(msg.list)-1, 0))
	}
	if msg.one != nil && msg.one.ID == m.jobs.attach {
		m.jobs.out = *msg.one
	}
	seq := m.jobs.seq
	return m, tea.Tick(jobsEvery, func(time.Time) tea.Msg { return jobsTickMsg{seq: seq} })
}

func (m chatView) jobsKey(msg tea.KeyPressMsg) (chatView, tea.Cmd) {
	k := msg.String()
	if m.jobs.attach != "" {
		switch k {
		case "esc", "q", "left":
			m.jobs.attach, m.jobs.out = "", api.Job{}
		case "x":
			return m, m.stopJob(m.jobs.attach)
		}
		return m, nil
	}
	n := len(m.jobs.list)
	switch k {
	case "esc", "q":
		m.overlay = overlayNone
		m.jobs.seq++
	case "up":
		m.jobs.sel = wrapStep(m.jobs.sel, -1, max(n, 1))
	case "down":
		m.jobs.sel = wrapStep(m.jobs.sel, 1, max(n, 1))
	case "enter", "right":
		if n > 0 {
			m.jobs.attach = m.jobs.list[m.jobs.sel].ID
			m.jobs.out = m.jobs.list[m.jobs.sel]
			m.jobs.seq++
			return m, m.loadJobs()
		}
	case "x":
		if n > 0 {
			return m, m.stopJob(m.jobs.list[m.jobs.sel].ID)
		}
	}
	return m, nil
}

func (m chatView) stopJob(id string) tea.Cmd {
	ja, _ := m.sess.(jobsAPI)
	if ja == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := daemonCtx()
		defer cancel()
		if err := ja.StopJob(ctx, id); err != nil {
			return sessionErrMsg{what: "stop task " + id, err: err}
		}
		return nil
	}
}

// jobGlyph is a task's state mark and color.
func (m chatView) jobGlyph(state string) (string, color.Color) {
	t := m.th
	switch state {
	case api.JobRunning:
		return t.Spinner(m.frame), t.Warn
	case api.JobDone:
		return t.G.Pass, t.Ok
	case api.JobStopped:
		return t.G.Off, t.Dim
	}
	return t.G.Fail, t.Err
}

// jobAge is how long a task ran, or has run so far.
func jobAge(j api.Job) string {
	if j.State == api.JobRunning {
		return shellTook(time.Since(time.UnixMilli(j.Started)).Truncate(time.Second))
	}
	return shellTook(time.Duration(j.TookMS) * time.Millisecond)
}

func jobStatus(j api.Job) string {
	switch {
	case j.State == api.JobRunning:
		return "running"
	case j.State == api.JobStopped:
		return "stopped"
	case j.Err != "":
		return j.Err
	}
	return fmt.Sprintf("exit %d", j.Code)
}

func (m chatView) jobsBox(screen []string, w, h int) []string {
	bw, bh := m.boxSize(w, h)
	t := m.th
	if id := m.jobs.attach; id != "" {
		j := m.jobs.out
		g, c := m.jobGlyph(j.State)
		var items []boxItem
		lines := j.Lines
		if room := bh - 6; len(lines) > room {
			lines = lines[len(lines)-room:]
		}
		for _, l := range lines {
			col := t.Muted
			if l.Err {
				col = t.Err
			}
			items = append(items, boxItem{label: kit.Clean(l.Text), color: col, static: true})
		}
		if len(items) == 0 {
			items = append(items, boxItem{label: "(no output yet)", static: true})
		}
		title := fmt.Sprintf("%s %s · %s · %s · %s", t.Fg(c).Render(g), id, kit.Short(kit.Clean(j.Cmd), 40), jobStatus(j), jobAge(j))
		foot := "  " + keyHints(t, "x", "stop", "esc", "back")
		return m.overBox(screen, m.floatBox(bw, bh, title, "", items, -1, foot), w)
	}
	var items []boxItem
	for _, j := range m.jobs.list {
		g, c := m.jobGlyph(j.State)
		who := "you"
		if j.Agent {
			who = "agent"
		}
		hint := strings.Join([]string{j.ID, who, jobStatus(j), jobAge(j)}, " "+t.G.Dot+" ")
		items = append(items, boxItem{glyph: g, color: c, label: kit.Clean(j.Cmd), hint: hint})
	}
	if len(items) == 0 {
		label := "No background tasks. !&cmd starts one; a !cmd past shell.background_after moves here."
		if m.jobs.err != "" {
			label = "could not list tasks: " + m.jobs.err
		}
		items = append(items, boxItem{label: label, static: true})
	}
	foot := "  " + keyHints(t, "↑↓", "select", "enter", "output", "x", "stop", "esc", "close")
	return m.overBox(screen, m.floatBox(bw, bh, "Background tasks", "", items, m.jobs.sel, foot), w)
}

// jobFinished tells the user a background `!cmd` ended.
func (m *chatView) jobFinished(r api.ShellRun) {
	st := "exit " + fmt.Sprint(r.Code)
	if r.Err != "" {
		st = r.Err
	}
	m.status(fmt.Sprintf("task %s finished: %s · %s", r.ID, kit.Short(kit.Clean(r.Cmd), 40), st))
}
