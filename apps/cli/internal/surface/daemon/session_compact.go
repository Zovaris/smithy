package daemon

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/limits"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

type compactionRecord struct {
	State   string `json:"state"`
	Detail  string `json:"detail,omitempty"`
	Summary string `json:"summary,omitempty"`
	Through int    `json:"through,omitempty"`
}

const (
	compactKeepExchanges = 8
	compactChunkBudget   = 40 << 10
	compactMaxChunks     = 128
	compactMaxSummary    = 8 << 10
)

// CompactSession asks the current session to summarize older turns between turns. The transcript
// remains intact; only the context supplied to future turns is shortened.
func (sv *Server) CompactSession(id string) error {
	sv.mu.Lock()
	l := sv.sessions[id]
	if l == nil {
		sv.mu.Unlock()
		return errNoSession
	}
	if l.compaction.State == "queued" || l.compaction.State == "running" {
		sv.mu.Unlock()
		return nil
	}
	if completedHistoryEnd(l.history)-l.compaction.Through <= compactKeepExchanges {
		sv.mu.Unlock()
		return fmt.Errorf("%w: not enough conversation to compact yet", errBadRequest)
	}
	queued := l.compaction
	queued.State, queued.Detail = "queued", ""
	if err := sv.writeCompactionLocked(id, queued); err != nil {
		sv.mu.Unlock()
		return err
	}
	l.compactRequested = true
	if l.compactWake != nil {
		select {
		case l.compactWake <- struct{}{}:
		default:
		}
	}
	if l.runner == nil || l.stopped {
		rf := sv.Runners
		if rf == nil {
			rf = DefaultRunner
		}
		agent, model, dir := l.s.Agent, l.s.Model, l.s.Dir
		sv.mu.Unlock()
		fresh, err := rf(agent, model, dir, filepath.Join(SessionsDir(), id))
		if err != nil {
			sv.finishCompaction(id, compactionRecord{State: "failed", Detail: text.Clean(err.Error())})
			return nil
		}
		sv.setBus(fresh, id)
		sv.mu.Lock()
		if l.runner == nil || l.stopped {
			ctx, cancel := context.WithCancel(sv.ctx())
			l.runner, l.inbox, l.cancel, l.stopped, l.done = fresh, make(chan string, MaxQueued), cancel, false, make(chan struct{})
			if l.compactWake == nil {
				l.compactWake = make(chan struct{}, 1)
			}
			go sv.loop(ctx, l, l.inbox, fresh, l.done)
		} else {
			fresh.Close()
		}
	}
	sv.mu.Unlock()
	return nil
}

func (sv *Server) writeCompactionLocked(id string, c compactionRecord) error {
	if l := sv.sessions[id]; l != nil && c.Summary == "" && l.compaction.Summary != "" {
		c.Summary, c.Through = l.compaction.Summary, l.compaction.Through
	}
	if _, err := sv.appendLocked(KindSessionCompaction, id, c); err != nil {
		return err
	}
	if l := sv.sessions[id]; l != nil {
		l.compaction = c
		l.compactRequested = c.State == "queued"
	}
	return nil
}

func (sv *Server) finishCompaction(id string, c compactionRecord) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	_ = sv.writeCompactionLocked(id, c)
}

func (sv *Server) takeCompactRequest(l *live) bool {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	requested := l.compactRequested
	l.compactRequested = false
	return requested
}

func (sv *Server) maybeAutoCompact(l *live) {
	sv.mu.Lock()
	if l.stopped || l.compaction.State == "queued" || l.compaction.State == "running" || l.compaction.State == "failed" ||
		completedHistoryEnd(l.history)-l.compaction.Through <= compactKeepExchanges {
		sv.mu.Unlock()
		return
	}
	snapshot, session := l.context, l.s
	sv.mu.Unlock()
	var report ContextReport
	if snapshot != nil && snapshot.Model == contextModel(session) {
		report = *snapshot
		capContext(session, &report)
	} else {
		sv.mu.Lock()
		history := sv.effectiveHistoryLocked(l)
		sv.mu.Unlock()
		report = sessionContext(session, history)
	}
	// A context limit the user set is kept even with auto-compaction off: it is a cap, not a hint.
	if config.Get("session.auto_compact", "false") != "true" && report.LimitFrom == "" {
		return
	}
	percent, err := strconv.ParseInt(config.Get("session.auto_compact_percent", "90"), 10, 64)
	if err == nil && percent > 0 && percent < 100 && report.Window > 0 && report.Used >= (report.Window*percent+99)/100 {
		_ = sv.CompactSession(l.s.ID)
	}
}

// idleTimer arms the idle compaction timer for the wait between two turns: the loop calls it
// after each turn, compaction or wake, so any activity from either side starts the wait again. It
// returns a nil channel when session.idle_compact is off or there is nothing new to compact (a
// conversation just compacted stays as it is until new exchanges arrive).
func (sv *Server) idleTimer(l *live) (<-chan time.Time, func()) {
	if !sv.idleCompactable(l) {
		return nil, func() {}
	}
	mins, err := config.IdleCompactMinutes(config.Get(config.IdleCompactKey, "30m"))
	if err != nil || mins == 0 {
		return nil, func() {}
	}
	d := time.Duration(mins) * time.Minute
	if sv.IdleAfter != nil {
		return sv.IdleAfter(d), func() {}
	}
	t := time.NewTimer(d)
	return t.C, func() { t.Stop() }
}

func (sv *Server) idleCompactable(l *live) bool {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	return !l.stopped && !l.s.Archived && l.s.Status != StatusWorking && l.s.Status != StatusNeedsYou &&
		l.compaction.State != "queued" && l.compaction.State != "running" && l.compaction.State != "failed" &&
		completedHistoryEnd(l.history)-l.compaction.Through > compactKeepExchanges
}

// idleCompact compacts a session whose idle timer fired, unless a question now waits on the user
// or nothing new arrived since the last compaction.
func (sv *Server) idleCompact(l *live) {
	if !sv.idleCompactable(l) {
		return
	}
	_ = sv.CompactSession(l.s.ID)
}

func completedHistoryEnd(history []Exchange) int {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "agent" {
			return i + 1
		}
	}
	return 0
}

func (sv *Server) effectiveHistoryLocked(l *live) []Exchange {
	if l.compaction.Summary == "" {
		return slices.Clone(l.history)
	}
	through := min(l.compaction.Through, len(l.history))
	out := []Exchange{{Role: "summary", Text: l.compaction.Summary}}
	out = append(out, l.history[through:]...)
	return out
}

func exchangeBytes(h []Exchange) int {
	n := 0
	for _, x := range h {
		n += len(x.Role) + len(x.Text) + 32
	}
	return n
}

func compactInChunks(ctx context.Context, c interface {
	Compact(context.Context, []Exchange, Emit) (string, error)
}, history []Exchange, e Emit) (string, error) {
	summary := ""
	if len(history) > 0 && history[0].Role == "summary" {
		summary = history[0].Text
		history = history[1:]
	}
	// Reserve room for the rolling summary and split long exchanges at rune boundaries.
	budget := compactChunkBudget
	switch r := c.(type) {
	case *apiRunner:
		budget = max(budget, min(256<<10, int(limits.Context(r.chat.Name, r.chat.Model))*3/4))
	case *cliRunner:
		if r.agent == "codex" {
			budget = max(budget, min(256<<10, int(limits.Context("codex", r.model))*3/4))
		}
	}
	limit := budget - compactMaxSummary - exchangeBytes([]Exchange{{Role: "summary"}})
	var chunks [][]Exchange
	var chunk []Exchange
	size := 0
	for _, x := range history {
		overhead := len(x.Role) + 32
		for {
			room := limit - overhead
			end := min(room, len(x.Text))
			for end < len(x.Text) && !utf8.RuneStart(x.Text[end]) {
				end--
			}
			if size+overhead+end > limit {
				chunks = append(chunks, chunk)
				chunk, size = nil, 0
			}
			chunk = append(chunk, Exchange{Role: x.Role, Text: x.Text[:end]})
			size += overhead + end
			x.Text = x.Text[end:]
			if x.Text == "" {
				break
			}
		}
	}
	if len(chunk) > 0 {
		chunks = append(chunks, chunk)
	}
	if len(chunks) > compactMaxChunks {
		return "", errors.New("older conversation exceeds the safe summary limit; prior context remains")
	}
	for _, chunk := range chunks {
		input := chunk
		if summary != "" {
			input = append([]Exchange{{Role: "summary", Text: summary}}, chunk...)
		}
		inputBytes := exchangeBytes(input)
		if inputBytes > budget {
			return "", errors.New("summary input exceeds the safe context limit; prior context remains")
		}
		out, err := c.Compact(ctx, input, e)
		if err != nil {
			return "", err
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return "", errors.New("the agent returned an empty summary")
		}
		if len(out) > compactMaxSummary || !utf8.ValidString(out) || len(out) >= inputBytes {
			return "", errors.New("summary was invalid, too large or not smaller; prior context remains")
		}
		summary = out
	}
	return summary, nil
}

func (sv *Server) doCompact(ctx context.Context, l *live, r Runner) {
	sv.mu.Lock()
	if ctx.Err() != nil || l.stopped {
		sv.mu.Unlock()
		return
	}
	generation := l.done
	h := slices.Clone(l.history)
	eligible := completedHistoryEnd(h)
	start := eligible - compactKeepExchanges
	through := l.compaction.Through
	if through < 0 || through > eligible {
		through = 0
	}
	if start < through {
		start = through
	}
	old := make([]Exchange, 0, start-through+1)
	if l.compaction.Summary != "" {
		old = append(old, Exchange{Role: "summary", Text: l.compaction.Summary})
	}
	old = append(old, h[through:start]...)
	running := l.compaction
	running.State, running.Detail = "running", ""
	if err := sv.writeCompactionLocked(l.s.ID, running); err != nil {
		sv.mu.Unlock()
		return
	}
	sv.mu.Unlock()
	fail := func(detail string) {
		sv.mu.Lock()
		defer sv.mu.Unlock()
		if l.done == generation && l.compaction.State == "running" {
			_ = sv.writeCompactionLocked(l.s.ID, compactionRecord{State: "failed", Detail: detail})
		}
	}
	if len(old) < 2 || start <= through {
		fail("no completed older conversation is available to summarize")
		return
	}
	c, ok := r.(interface {
		Compact(context.Context, []Exchange, Emit) (string, error)
	})
	if !ok {
		fail("this agent does not support safe compaction")
		return
	}
	summary, err := compactInChunks(ctx, c, old, &emitter{sv: sv, id: l.s.ID})
	if err != nil {
		fail(line1(text.Clean(err.Error()), 200))
		return
	}
	sv.mu.Lock()
	if ctx.Err() != nil || l.done != generation || l.stopped {
		sv.mu.Unlock()
		return
	}
	through = min(start, completedHistoryEnd(l.history))
	record := compactionRecord{State: "done", Summary: summary, Through: through}
	if err := sv.writeCompactionLocked(l.s.ID, record); err != nil {
		sv.mu.Unlock()
		return
	}
	effective := sv.effectiveHistoryLocked(l)
	report := sessionContext(l.s, effective)
	if previous := l.context; previous != nil && previous.Model == report.Model {
		report.Used += max(0, previous.Used-previous.System-previous.History-previous.Tools-previous.Skills)
	}
	sv.mu.Unlock()
	if reset, ok := r.(interface{ ResetContext([]Exchange) }); ok {
		reset.ResetContext(effective)
	}
	if api, ok := r.(*apiRunner); ok {
		api.describeContext(&report)
	}
	sv.mu.Lock()
	if l.done == generation && !l.stopped {
		sv.writeContextLocked(l, report)
	}
	sv.mu.Unlock()
}
