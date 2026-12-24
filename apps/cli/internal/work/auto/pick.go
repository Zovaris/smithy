package auto

import (
	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/work/events"
)

func init() { agents.PickOf = PickOf }

// PickOf is the model a person chose for the workers of item of batch: auto.model, for anything auto
// mode launched. The text of an issue never counts.
func PickOf(batch, item string) (agents.Pick, bool) {
	st, err := Load()
	if err != nil {
		return agents.Pick{}, false
	}
	for _, ls := range st.Launched {
		for _, l := range ls {
			if l.item(batch, item) {
				return DefaultPick()
			}
		}
	}
	return agents.Pick{}, false
}

// DefaultPick is auto.model, the model a person chose for every build. Only the user's own settings count.
func DefaultPick() (agents.Pick, bool) {
	v, err := config.UserGet("auto.model", "")
	if err != nil || v == "" {
		return agents.Pick{}, false
	}
	p, err := agents.ParsePick(v)
	return p, err == nil
}

// item reports whether warden's item of batch is l: as launched, or as warden names it.
func (l Launch) item(batch, item string) bool {
	return batch == l.Batch && item == l.Item || item == l.Batch+"-"+l.Item
}

// merged takes in that the pull request of a launched item was merged: its issue is completed.
func (st *State) merged(e events.Event) {
	for _, ls := range st.Launched {
		for _, l := range ls {
			if l.item(e.Batch, e.Item) {
				st.keepMerged(l.Source, l.Key, e.PR)
			}
		}
	}
}
