package chat

import (
	"fmt"
	"strings"
	"time"
)

// tps is an output rate in tokens per second; est marks one estimated from streamed text.
type tps struct {
	rate float64
	est  bool
}

// tokPerSec is the output rate over el: the reported output tokens when the harness gave any,
// else the streamed characters at about four per token (est). el counts in whole seconds so a
// live rate moves once a second; under one second, or with no output, the rate is unknown.
func tokPerSec(outTokens int64, chars int, el time.Duration) tps {
	secs := float64(el / time.Second)
	if secs < 1 {
		return tps{}
	}
	if outTokens > 0 {
		return tps{rate: float64(outTokens) / secs}
	}
	if chars > 0 {
		return tps{rate: float64(chars) / 4 / secs, est: true}
	}
	return tps{}
}

// String is "38 tok/s", "~38 tok/s" for an estimate, "" when unknown.
func (r tps) String() string {
	if r.rate < 1 {
		return ""
	}
	p := ""
	if r.est {
		p = "~"
	}
	return fmt.Sprintf("%s%.0f tok/s", p, r.rate)
}

// tpsStats is a session's finished turns: the last rate and the running sum for the average.
type tpsStats struct {
	last tps
	sum  float64
	n    int
	est  bool
}

func (s *tpsStats) add(r tps) {
	if r.rate < 1 {
		return
	}
	s.last, s.sum, s.n = r, s.sum+r.rate, s.n+1
	s.est = s.est || r.est
}

func (s tpsStats) avg() tps {
	if s.n == 0 {
		return tps{}
	}
	return tps{rate: s.sum / float64(s.n), est: s.est}
}

// liveTPS is session id's output rate in the turn running now.
func (m chatView) liveTPS(id string) tps {
	for _, s := range m.sessions {
		if s.id == id && !s.turn.IsZero() {
			return tokPerSec(m.turnOut[id], m.streamed[id], m.since(s.turn))
		}
	}
	return tps{}
}

// endTurnTPS records the finished turn's rate in session id's stats and starts the count over.
func (m *chatView) endTurnTPS(id string) {
	r := m.liveTPS(id)
	if m.tpsOf == nil {
		m.tpsOf = map[string]tpsStats{}
	}
	st := m.tpsOf[id]
	st.add(r)
	m.tpsOf[id] = st
	delete(m.streamed, id)
	delete(m.turnOut, id)
}

// tpsSummary is the work block's "38 tok/s last · 35 avg"; "" before a measured turn.
func (m chatView) tpsSummary(id string) string {
	st, ok := m.tpsOf[id]
	if !ok || st.n == 0 {
		return ""
	}
	a := st.avg().String()
	if i := strings.Index(a, " tok/s"); i >= 0 {
		a = a[:i]
	}
	return st.last.String() + " last · " + a + " avg"
}
