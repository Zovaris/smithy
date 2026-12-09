package daemon

import (
	"encoding/json"
	"net/http"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/roster"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// RosterView is the user's roster (built-in roles filled in), the names the Roster screen offers and
// smithy's notes (a migration, deprecated keys).
type RosterView struct {
	Roster   json.RawMessage `json:"roster"`
	BuiltIns []string        `json:"builtins"`
	Tiers    []roster.Tier   `json:"tiers"`
	Notes    []string        `json:"notes"`
}

func (sv *Server) getRoster(w http.ResponseWriter, r *http.Request) {
	if !configGuard(w, r) {
		return
	}
	ro, notes, err := roster.Current()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	if ro.Roles == nil {
		ro, _ = roster.Load(func(string) (string, bool) { return "", false })
	}
	full := struct {
		Limits roster.Limits          `json:"limits"`
		Models []roster.Entry         `json:"models"`
		Roles  map[string]roster.Role `json:"roles"`
	}{ro.Limits, ro.Models, ro.Roles}
	if full.Models == nil {
		full.Models = []roster.Entry{}
	}
	b, _ := json.Marshal(full)
	if notes == nil {
		notes = []string{}
	}
	writeJSON(w, 200, RosterView{Roster: b, BuiltIns: roster.BuiltIns, Tiers: roster.Tiers, Notes: notes})
}

// putRoster validates and saves the whole roster, the check `smithy roster` and `smithy config set
// roster` run; roster is an owner-only key, so only this machine's daemon token changes it.
func (sv *Server) putRoster(w http.ResponseWriter, r *http.Request) {
	if !configGuard(w, r) || !ownerSettingGuard(w, r, roster.Key) {
		return
	}
	var req struct {
		Roster json.RawMessage `json:"roster"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&req); err != nil || len(req.Roster) == 0 {
		writeJSON(w, 400, map[string]string{"error": `body must be {"roster":{…}}`})
		return
	}
	ro, err := roster.Load(func(string) (string, bool) { return string(req.Roster), true })
	if err == nil {
		err = roster.Save(ro)
	}
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	writeJSON(w, 200, map[string]bool{"saved": true})
}
