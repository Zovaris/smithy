package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/skills"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/models"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/person"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/roles"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

const skillsInstallTimeout = 3 * time.Minute

func (sv *Server) ready() []agents.Ready {
	if sv.Ready != nil {
		return sv.Ready()
	}
	return agents.DetectReady(agents.DefaultReadyDeps())
}

// installedSkills are the Known skills FindSkill finds, then the user's own in ~/.agents/skills
// and ~/.smithy/skills: the ones the kit may link in or chat may invoke, with their SKILL.md.
func installedSkills() ([]string, map[string]string) {
	out, paths := []string{}, map[string]string{}
	for _, s := range skills.Known {
		if p, ok := skills.FindSkill(s); ok {
			out, paths[s] = append(out, s), p
		}
	}
	user := skills.UserSkills(layout.UserHome())
	for _, s := range slices.Sorted(maps.Keys(user)) {
		if _, ok := paths[s]; !ok {
			out, paths[s] = append(out, s), user[s]
		}
	}
	return out, paths
}

// skillDescs reads each SKILL.md's frontmatter description: the slash menu's one muted line.
func skillDescs(paths map[string]string) map[string]string {
	out := map[string]string{}
	for name, p := range paths {
		if d := skillDesc(p); d != "" {
			out[name] = d
		}
	}
	return out
}

// skillDesc is the description: line of a SKILL.md frontmatter, unquoted, its first sentence when long.
func skillDesc(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	body, ok := strings.CutPrefix(string(b), "---\n")
	if !ok {
		return ""
	}
	head, _, _ := strings.Cut(body, "\n---")
	for l := range strings.SplitSeq(head, "\n") {
		v, ok := strings.CutPrefix(l, "description:")
		if !ok {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if strings.HasPrefix(v, ">") || strings.HasPrefix(v, "|") {
			v = yamlBlock(head, l)
		}
		if i := strings.Index(v, ". "); i > 0 && len(v) > 120 {
			v = v[:i+1]
		}
		return text.Clean(v)
	}
	return ""
}

// yamlBlock is the YAML block under the line at: the indented lines that follow it, as one line.
func yamlBlock(head, at string) string {
	_, rest, _ := strings.Cut(head, at+"\n")
	var out []string
	for l := range strings.SplitSeq(rest, "\n") {
		if l != "" && l[0] != ' ' && l[0] != '\t' {
			break
		}
		out = append(out, strings.Fields(l)...)
	}
	return strings.Join(out, " ")
}

// agentModels is GET /v1/agents/{id}/models[?refresh=1]: the models agent id reports, cached
// for a day on this server.
func (sv *Server) agentModels(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.PathValue("id"), "acp:")
	p, api := strings.CutPrefix(id, "api:")
	if _, known := apiloop.Lookup(p); !(api && known) && !slices.Contains(agents.CLIs, id) {
		writeJSON(w, 404, map[string]string{"error": "no such agent: " + text.Clean(id)})
		return
	}
	writeJSON(w, 200, sv.models(r.Context(), id, r.URL.Query().Get("refresh") == "1"))
}

func (sv *Server) models(ctx context.Context, agent string, refresh bool) models.List {
	if sv.Models != nil {
		return sv.Models(ctx, agent, refresh)
	}
	return models.Get(ctx, models.DefaultDeps(), agent, refresh)
}

func (sv *Server) setup(w http.ResponseWriter, r *http.Request) {
	names, paths := installedSkills()
	off := agents.SkillsOff()
	names = slices.DeleteFunc(names, func(n string) bool { return slices.Contains(off, n) })
	maps.DeleteFunc(paths, func(n, _ string) bool { return slices.Contains(off, n) })
	s := Setup{Agents: sv.ready(), Skills: names, Paths: paths, Descs: skillDescs(paths), Harnesses: skills.Inventory(layout.UserHome(), os.Getenv), Effort: agents.Effort()}
	s.Default.Agent, s.Default.Model = sv.Defaults()
	s.Chosen = s.Default.Agent != ""
	if s.Default.Agent == "" {
		if i := slices.IndexFunc(s.Agents, func(a agents.Ready) bool { return a.Ready && a.Kind == "cli" }); i >= 0 {
			s.Default.Agent = s.Agents[i].Name
		}
	}
	s.Kit.MCP, s.Kit.Skills = agents.KitChoice()
	if s.Kit.Skills == nil {
		s.Kit.Skills = []string{}
	}
	you := person.Load(person.Owner)
	s.Welcome = you.Name == "" && !you.Asked && r.Header.Get("X-Smithy-Scope") != ScopeRO
	writeJSON(w, 200, s)
}

// SetDefault makes agent and model what new sessions start with, now and after a restart:
// roles.main's primary becomes the pick (fallbacks kept; roles.main itself when unset), one
// default shown and used alike. No model is the agent's remembered one, else its own default.
func (sv *Server) SetDefault(agent, model string) error {
	if agent == "" {
		return errors.New("agent: required")
	}
	if err := ValidAgent(agent); err != nil {
		return err
	}
	if strings.HasPrefix(agent, "api:") {
		model = ""
	} else if model == "" {
		model = roles.Remembered(agent)
	}
	if err := ValidModel(model); err != nil {
		return err
	}
	f := config.UserFile()
	if err := config.Set(f, "session.agent", agent); err != nil {
		return err
	}
	if model == "" {
		if _, err := config.Unset(f, "session.model"); err != nil {
			return err
		}
	} else if err := config.Set(f, "session.model", model); err != nil {
		return err
	}
	if _, _, err := roles.SessionToMain(); err != nil {
		return err
	}
	sv.mu.Lock()
	sv.lastAgent, sv.lastModel = agent, model
	sv.mu.Unlock()
	return nil
}

// ReconcileDefault runs once as the daemon starts: a roles.main whose primary disagrees with
// session.agent/session.model (a config from before the picker moved both) takes the session
// pick as its primary, so what the clients show is what starts.
func (sv *Server) ReconcileDefault() {
	log := sv.log
	if log == nil {
		log = func(s string) { fmt.Fprintln(os.Stderr, "smithy daemon: "+s) }
	}
	now, was, err := roles.SessionToMain()
	switch {
	case err != nil:
		log("new-session default: " + err.Error())
	case now != "":
		log("roles.main primary " + was + " -> session.agent/session.model, now " + now)
	}
}

func (sv *Server) setDefault(w http.ResponseWriter, r *http.Request) {
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req AgentChoice
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"agent\":…,\"model\":…}"})
		return
	}
	if err := sv.SetDefault(req.Agent, req.Model); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	a, m := sv.Defaults()
	writeJSON(w, 200, AgentChoice{Agent: a, Model: m})
}

func (sv *Server) setKit(w http.ResponseWriter, r *http.Request) {
	if !localOnly(w, r) {
		return
	}
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req KitChoice
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"mcp\":true|false,\"skills\":[…]}"})
		return
	}
	have, _ := installedSkills()
	for _, s := range req.Skills {
		if !slices.Contains(have, s) {
			writeJSON(w, 400, map[string]string{"error": "skills: " + text.Clean(s) + " is not an installed smithy skill"})
			return
		}
	}
	f := config.UserFile()
	mcp := "true"
	if !req.MCP {
		mcp = "false"
	}
	if err := config.Set(f, "kit.mcp", mcp); err != nil {
		writeJSON(w, 500, map[string]string{"error": "settings not saved"})
		return
	}
	var err error
	if len(req.Skills) == 0 {
		_, err = config.Unset(f, "kit.skills")
	} else {
		err = config.Set(f, "kit.skills", strings.Join(req.Skills, ","))
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "settings not saved"})
		return
	}
	var out KitChoice
	out.MCP, out.Skills = agents.KitChoice()
	if out.Skills == nil {
		out.Skills = []string{}
	}
	writeJSON(w, 200, out)
}

// installSkills runs `smithy skills install` (checksum-checked download of this release's
// skills) for every detected harness, or only req.harness.
func (sv *Server) installSkills(w http.ResponseWriter, r *http.Request) {
	if !localOnly(w, r) {
		return
	}
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		Harness string `json:"harness"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "body must be {\"harness\":…} (empty: every detected one)"})
		return
	}
	if req.Harness != "" && !slices.Contains(agents.CLIs, req.Harness) {
		writeJSON(w, 400, map[string]string{"error": "harness: one of " + strings.Join(agents.CLIs, ", ")})
		return
	}
	if !sv.installing.CompareAndSwap(false, true) {
		writeJSON(w, 429, map[string]string{"error": "an install is already running"})
		return
	}
	defer sv.installing.Store(false)
	run := sv.SkillsInstall
	if run == nil {
		run = runSkillsInstall
	}
	ctx, cancel := context.WithTimeout(r.Context(), skillsInstallTimeout)
	defer cancel()
	out, err := run(ctx, req.Harness)
	out = text.Clean(out)
	if len(out) > 8<<10 {
		out = out[len(out)-8<<10:]
	}
	if err != nil {
		last := strings.TrimSpace(out)
		if i := strings.LastIndexByte(last, '\n'); i >= 0 {
			last = last[i+1:]
		}
		if last == "" {
			last = err.Error()
		}
		writeJSON(w, 502, map[string]string{"error": "install failed: " + last, "output": out})
		return
	}
	writeJSON(w, 200, map[string]string{"output": out})
}

// agentInstallTimeout bounds one agent CLI install (npm and curl installs take minutes).
const agentInstallTimeout = 10 * time.Minute

// installAgent is POST /v1/setup/agents/install {"agent": name}: runs that agent CLI's one install
// command from the catalog on this machine. The app asks the user first, showing the command; the
// daemon runs only a catalog entry it can run, never text from the request.
func (sv *Server) installAgent(w http.ResponseWriter, r *http.Request) {
	if !localOnly(w, r) {
		return
	}
	if code, msg := sameOrigin(r); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	var req struct {
		Agent string `json:"agent"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": `body must be {"agent":"<name>"}`})
		return
	}
	cmd, ok := agents.InstallCommand(req.Agent)
	if !ok {
		writeJSON(w, 400, map[string]string{"error": "no install command smithy can run for " + text.Clean(req.Agent)})
		return
	}
	if !sv.installing.CompareAndSwap(false, true) {
		writeJSON(w, 429, map[string]string{"error": "an install is already running"})
		return
	}
	defer sv.installing.Store(false)
	run := sv.AgentInstall
	if run == nil {
		run = runAgentInstall
	}
	ctx, cancel := context.WithTimeout(r.Context(), agentInstallTimeout)
	defer cancel()
	out, err := run(ctx, cmd)
	if err != nil {
		writeJSON(w, 502, map[string]string{"error": "install failed: " + text.Clean(err.Error()), "output": text.Clean(out)})
		return
	}
	// A CLI installed to a folder this daemon's PATH lacks stays "missing"; say so.
	found := agents.Installed(req.Agent)
	writeJSON(w, 200, map[string]any{"ok": true, "output": text.Clean(out), "found": found})
}

// runAgentInstall runs one install command in sh, with the scrubbed environment the agents get.
func runAgentInstall(ctx context.Context, command string) (string, error) {
	if runtime.GOOS == "windows" {
		return "", errors.New("run it in a shell yourself: " + command)
	}
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Env = agents.Scrub(os.Environ())
	b, err := cmd.CombinedOutput()
	return string(b), err
}

func runSkillsInstall(ctx context.Context, harness string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	args := []string{"skills", "install"}
	if harness != "" {
		args = append(args, "--harness", harness)
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Env = agents.Scrub(os.Environ())
	b, err := cmd.CombinedOutput()
	return string(b), err
}
