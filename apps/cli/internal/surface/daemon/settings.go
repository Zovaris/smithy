package daemon

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/models"
	authstore "github.com/Zovaris/smithy/apps/cli/internal/data/auth"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/connect"
	"github.com/Zovaris/smithy/apps/cli/internal/work/proof"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

func loadSettings() (Settings, error) {
	out := Settings{Settings: []SettingRow{}, Keys: []KeyRow{}, Prompt: PromptStatus()}
	eff := config.Snapshot()
	for _, k := range config.Known {
		v, src, err := eff(k.Key)
		if err != nil {
			v, src = "", "unset"
		}
		r := SettingRow{Key: k.Key, Label: config.Label(k.Key), Value: text.Clean(v), Src: src, Default: k.Default, Meaning: k.Meaning, Secret: config.Secret(k.Key)}
		if r.Secret && r.Value != "" {
			r.Value = "****"
		}
		r.Kind, r.Options = config.KindOf(k.Key)
		r.Group = config.GroupOf(k.Key)
		out.Settings = append(out.Settings, r)
	}
	lines, err := authstore.List()
	if err != nil {
		return out, err
	}
	for _, l := range lines {
		svc, rest, _ := strings.Cut(l, " ")
		masked, _, _ := strings.Cut(rest, " ")
		out.Keys = append(out.Keys, KeyRow{Service: svc, Masked: masked})
	}
	sort.Slice(out.Keys, func(i, j int) bool { return out.Keys[i].Service < out.Keys[j].Service })
	names := config.ProviderNames()
	for _, k := range out.Keys {
		if name, ok := strings.CutPrefix(k.Service, "provider-"); ok && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		svc := "provider-" + name
		for _, f := range []struct{ field, label, meaning string }{
			{"url", " base URL", "base URL of custom provider " + name + " (key: smithy auth set " + svc + ")"},
			{"protocol", " protocol", "openai or anthropic: provider " + name + " runs as the API agent api:" + name + "/<model>; unset, it is a claude CLI gateway"},
			{"models", " models", "models of provider " + name + " to offer when its /models endpoint lists none"},
		} {
			key := "provider." + name + "." + f.field
			v, src, err := eff(key)
			if err != nil {
				v, src = "", "unset"
			}
			if f.field != "url" && v == "" {
				continue
			}
			out.Settings = append(out.Settings, SettingRow{Key: key, Label: name + f.label, Value: text.Clean(v), Src: src, Meaning: f.meaning, Kind: "text", Group: config.GroupOf(key)})
		}
	}
	paused, _, err := eff("auto.paused")
	out.Serve = err != nil || paused != "true"
	return out, nil
}

// settingsGuard lets only this machine's daemon token touch keys and providers, from no other origin.
func settingsGuard(w http.ResponseWriter, r *http.Request) bool {
	if !localOnly(w, r) {
		return false
	}
	return configGuard(w, r)
}

// configGuard lets any caller the API let in read settings (secrets masked) and change them from
// no other origin; an ro device was already refused its writes (ADR 0022 amendment).
func configGuard(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet {
		return true
	}
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return false
	}
	return true
}

func ownerSettingGuard(w http.ResponseWriter, r *http.Request, key string) bool {
	if config.OwnerOnly(key) && r.Header.Get("X-Smithy-Who") != "local" {
		writeJSON(w, 403, map[string]string{"error": config.OwnerOnlyError(key).Error()})
		return false
	}
	return true
}

func (sv *Server) listSettings(w http.ResponseWriter, r *http.Request) {
	if !configGuard(w, r) {
		return
	}
	s, err := loadSettings()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	writeJSON(w, 200, s)
}

func readBody(w http.ResponseWriter, r *http.Request, v any, shape string) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(v); err != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be " + shape})
		return false
	}
	return true
}

// putSetting saves a key in the user's file (the daemon has no repo of its own); secrets go through /v1/keys.
func (sv *Server) putSetting(w http.ResponseWriter, r *http.Request) {
	if !configGuard(w, r) {
		return
	}
	key := r.PathValue("key")
	if config.Secret(key) {
		writeJSON(w, 400, map[string]string{"error": key + " is a secret: store it with PUT /v1/keys/{service}"})
		return
	}
	if !ownerSettingGuard(w, r, key) {
		return
	}
	var req struct{ Value string }
	if !readBody(w, r, &req, `{"value":…}`) {
		return
	}
	_, saved, note, err := config.Apply(false, key, req.Value)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	writeJSON(w, 200, map[string]string{"key": key, "value": saved, "note": note})
}

func (sv *Server) deleteSetting(w http.ResponseWriter, r *http.Request) {
	if !configGuard(w, r) {
		return
	}
	key := r.PathValue("key")
	if config.Secret(key) {
		writeJSON(w, 400, map[string]string{"error": key + " is a secret: remove it with DELETE /v1/keys/{service}"})
		return
	}
	if !ownerSettingGuard(w, r, key) {
		return
	}
	_, found, err := config.Remove(false, key)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	writeJSON(w, 200, map[string]bool{"found": found})
}

func (sv *Server) putKey(w http.ResponseWriter, r *http.Request) {
	if !settingsGuard(w, r) {
		return
	}
	var req struct{ Key string }
	if !readBody(w, r, &req, `{"key":…}`) {
		return
	}
	if err := authstore.Set(r.PathValue("service"), req.Key); err != nil {
		writeJSON(w, 400, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	writeJSON(w, 200, map[string]string{"masked": authstore.Mask(strings.TrimSpace(req.Key))})
}

// testProvider is POST /v1/providers/{name}/test: asks the API provider's models endpoint for its
// list, the one call that proves the URL, protocol and key without spending a token.
func (sv *Server) testProvider(w http.ResponseWriter, r *http.Request) {
	if !settingsGuard(w, r) {
		return
	}
	name := r.PathValue("name")
	if _, ok := apiloop.Lookup(name); !ok {
		writeJSON(w, 404, map[string]string{"error": "no such API provider: " + text.Clean(name)})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	ms, err := models.Probe(ctx, models.DefaultDeps(), name)
	res := api.ProviderTestResult{Models: []string{}}
	if err != nil {
		res.Error = text.Clean(proof.Redact(err.Error()))
	} else {
		res.OK = true
		for _, m := range ms {
			res.Models = append(res.Models, m.ID)
		}
	}
	writeJSON(w, 200, res)
}

func (sv *Server) deleteKey(w http.ResponseWriter, r *http.Request) {
	if !settingsGuard(w, r) {
		return
	}
	found, err := authstore.Remove(r.PathValue("service"))
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	writeJSON(w, 200, map[string]bool{"found": found})
}

// putServe turns serve mode on or off: off sets auto.paused, so serve launches nothing new.
func (sv *Server) putServe(w http.ResponseWriter, r *http.Request) {
	if !settingsGuard(w, r) {
		return
	}
	var req struct {
		On *bool `json:"on"`
	}
	if !readBody(w, r, &req, `{"on":true|false}`) {
		return
	}
	if req.On == nil {
		writeJSON(w, 400, map[string]string{"error": `body must be {"on":true|false}`})
		return
	}
	paused := "true"
	if *req.On {
		paused = "false"
	}
	if _, _, _, err := config.Apply(false, "auto.paused", paused); err != nil {
		writeJSON(w, 500, map[string]string{"error": text.Clean(err.Error())})
		return
	}
	writeJSON(w, 200, map[string]bool{"on": *req.On})
}

// doctorBusy keeps doctor runs to one at a time.
var doctorBusy sync.Mutex

// runDoctor runs this binary's `smithy doctor` with a 20 s cap.
func runDoctor(ctx context.Context) []string {
	exe, err := os.Executable()
	if err != nil {
		return []string{"doctor: " + text.Clean(err.Error())}
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, exe, "doctor").CombinedOutput()
	var lines []string
	for _, l := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		lines = append(lines, text.Clean(l))
	}
	if err != nil {
		lines = append(lines, "doctor: "+text.Clean(err.Error()))
	}
	return lines
}

func (sv *Server) doctor(w http.ResponseWriter, r *http.Request) {
	if !settingsGuard(w, r) {
		return
	}
	if !doctorBusy.TryLock() {
		writeJSON(w, 409, map[string]string{"error": "smithy doctor is already running; try again when it ends"})
		return
	}
	defer doctorBusy.Unlock()
	run := sv.Doctor
	if run == nil {
		run = runDoctor
	}
	writeJSON(w, 200, map[string][]string{"lines": run(r.Context())})
}

// listChannels is GET /v1/connect/channels: the channels of the current config, on or off.
func (sv *Server) listChannels(w http.ResponseWriter, r *http.Request) {
	sts, err := connect.List()
	out := api.ChannelList{Channels: []api.Channel{}}
	if err != nil {
		out.Error = text.Clean(err.Error())
	}
	for _, s := range sts {
		c := api.Channel{Key: s.Key(), Name: text.Clean(s.Name), App: text.Clean(s.App), Bot: s.Bot, Channel: text.Clean(s.ID),
			Mode: text.Clean(s.Mode), Trigger: text.Clean(s.Trigger), Project: text.Clean(s.Project), Prompt: s.Prompt,
			Users: append([]string{}, s.Users...), Kinds: append([]string{}, s.Kinds...), From: s.From, Error: text.Clean(s.Err)}
		out.Channels = append(out.Channels, c)
	}
	writeJSON(w, 200, out)
}

// connectTest sends a test message to each chat channel of the current config (so a settings
// change is tried without a restart), or to the one {"channel"} names.
func (sv *Server) connectTest(w http.ResponseWriter, r *http.Request) {
	if !settingsGuard(w, r) {
		return
	}
	var req struct{ Channel string }
	if !readBody(w, r, &req, `{"channel":"<name or key>"} or {}`) {
		return
	}
	build := sv.Connectors
	if build == nil {
		build = connect.FromConfig
	}
	cs, err := build()
	out := ConnectTestResult{Results: []string{}}
	if err != nil {
		out.Error = text.Clean(err.Error())
	}
	if len(cs) == 0 && out.Error == "" {
		out.Error = "no chat connector is set up (connect.<telegram|slack|discord>.notify or .chat, or connect.channels, and its bot token)"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	for _, l := range (&connect.Hub{Conns: cs}).Test(ctx, req.Channel) {
		out.Results = append(out.Results, text.Clean(l))
	}
	if req.Channel != "" {
		switch {
		case len(out.Results) > 0:
			out.Error = "" // the other channels' problems
		case len(cs) > 0:
			out.Error = "no working channel " + text.Clean(req.Channel) + strings.TrimSuffix(": "+out.Error, ": ")
		}
	}
	writeJSON(w, 200, out)
}
