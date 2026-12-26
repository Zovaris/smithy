package daemon

import (
	"context"
	"encoding/json"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"strconv"
	"time"
)

// chatStatus tells in a chat session's thread what the session went through: its context at half and
// at 80% (after the answer it came with), a compaction, a usage limit and the model that took over.
func chatStatus(ctx context.Context, h *connect.Hub, server string, buf map[string]string, e store.Event) {
	s := connect.Qualify(server, e.Session)
	if e.Session == "" || !h.IsChat(s) {
		return
	}
	seq := strconv.FormatInt(e.Seq, 10)
	switch e.Kind {
	case KindSessionContext:
		var c ContextReport
		if json.Unmarshal(e.Data, &c) != nil || c.Window <= 0 {
			return
		}
		pct, level := c.Used*100/c.Window, 0
		for _, l := range []int{50, 80} {
			if pct >= int64(l) {
				level = l
			}
		}
		was, _ := strconv.Atoi(buf["context|"+s])
		if buf["context|"+s] = strconv.Itoa(level); level > was {
			buf["after|"+s] = "context-" + strconv.Itoa(level) + "|Context at " + strconv.FormatInt(pct, 10) + "%."
		}
	case KindSessionCompaction:
		var c compactionRecord
		if json.Unmarshal(e.Data, &c) == nil && c.State == "done" {
			h.Reply(ctx, s, "compacted-"+seq, "Compacted: earlier messages are now a summary.")
		}
	case KindSessionNotice:
		var n struct{ Text, Fallback, Chat string }
		if json.Unmarshal(e.Data, &n) == nil && n.Fallback+n.Chat != "" {
			h.Reply(ctx, s, "notice-"+seq, line1(n.Text, 300))
		}
	case KindSessionLimits:
		var p PlanLimits
		if json.Unmarshal(e.Data, &p) != nil {
			return
		}
		for _, w := range []*PlanWindow{p.FiveHour, p.SevenDay} {
			if w == nil || w.Status != "rejected" {
				continue
			}
			said := "Usage limit reached. Write again later to go on."
			if w.ResetsAt > 0 {
				said = "Usage limit reached until " + time.Unix(w.ResetsAt, 0).Format("Mon 15:04 MST") + ". Write again after that to go on."
			}
			h.Reply(ctx, s, "limit-"+strconv.FormatInt(w.ResetsAt, 10), said)
		}
	}
}
