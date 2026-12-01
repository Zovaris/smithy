//go:build harness

package daemon

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Zovaris/smithy/internal/config"
	"github.com/Zovaris/smithy/internal/text"
)

type compactionRecord struct {
	State   string `json:"state"`
	Detail  string `json:"detail,omitempty"`
	Summary string `json:"summary,omitempty"`
	Through int    `json:"through,omitempty"`
}

const (
	compactKeepExchanges = 8
	compactChunkBudget   = MaxTranscript - (8 << 10)
	compactMaxChunks     = 8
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
	if config.Get("session.auto_compact", "false") != "true" {
		return
	}
	budget, err := strconv.Atoi(config.Get("session.auto_compact_bytes", "32768"))
	if err != nil || budget <= 0 {
		return
	}
	sv.mu.Lock()
	if l.compaction.State == "queued" || l.compaction.State == "running" || l.compaction.State == "failed" {
		sv.mu.Unlock()
		return
	}
	h := sv.effectiveHistoryLocked(l)
	eligible := completedHistoryEnd(l.history)
	canAdvance := eligible-l.compaction.Through > compactKeepExchanges
	sv.mu.Unlock()
	if canAdvance && exchangeBytes(h) >= budget {
		_ = sv.CompactSession(l.s.ID)
	}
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
	var chunks [][]Exchange
	for len(history) > 0 {
		limit := compactChunkBudget
		if summary != "" {
			limit -= len(summary) + len("summary\n")
		}
		if limit <= 0 {
			return "", errors.New("existing summary leaves no room for more history; prior context remains")
		}
		end, n := 0, 0
		for end < len(history) {
			size := exchangeBytes(history[end : end+1])
			if size > limit {
				break
			}
			if end > 0 && n+size > limit {
				break
			}
			n += size
			end++
		}
		if end == 0 {
			return "", errors.New("an older exchange exceeds the safe summary input limit; prior context remains")
		}
		chunks = append(chunks, slices.Clone(history[:end]))
		history = history[end:]
		if len(chunks) > compactMaxChunks {
			return "", errors.New("older conversation exceeds the safe summary limit; prior context remains")
		}
	}
	for _, chunk := range chunks {
		input := chunk
		if summary != "" {
			input = append([]Exchange{{Role: "summary", Text: summary}}, chunk...)
		}
		inputBytes := exchangeBytes(input)
		if inputBytes > compactChunkBudget {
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
	sv.mu.Unlock()
	if reset, ok := r.(interface{ ResetContext([]Exchange) }); ok {
		reset.ResetContext(effective)
	}
}
