package agents

import (
	"os"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/roster"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

func noteUse(o Options, rc int) {
	if o.Bg || o.Model == "" || roster.Tier(o.Model).Rank() >= 0 {
		return
	}
	cli := ResolveCLI(os.Getenv, installed)
	id, ok := roster.IDFor(cli, o.Model)
	if !ok {
		return
	}
	role, _ := rosterRole(o.Role, o.Model)
	if role == "" {
		role = roster.Build
	}
	st, err := store.Open(store.DefaultPath())
	if err != nil {
		return
	}
	defer st.Close()
	r, _, err := roster.Current()
	if err != nil {
		return
	}
	roster.Notify(os.Stderr, st, r, id, role, rc == 0)
}
