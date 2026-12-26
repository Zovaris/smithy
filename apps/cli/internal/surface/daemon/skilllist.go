package daemon

import (
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents/skills"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// maxSkillText is the largest SKILL.md the API shows.
const maxSkillText = 512 << 10

// kitAgents are the agents smithy can hand a skill to (kit.skills).
var kitAgents = []string{"claude", "codex", "opencode", "pi"}

func projectDirs() []string {
	var out []string
	for _, p := range Projects().Projects {
		out = append(out, p.Dir)
	}
	return out
}

func skillList(uses *toolUses) api.SkillList {
	found, present := skills.Find(layout.UserHome(), projectDirs(), os.Getenv)
	_, every := agents.KitChoice()
	off := agents.SkillsOff()
	out := api.SkillList{Skills: []api.SkillInfo{}, Missing: []string{}, Silent: silentAgents}
	for _, k := range skills.Known {
		if !slices.ContainsFunc(found, func(f skills.Found) bool { return f.Name == k }) {
			out.Missing = append(out.Missing, k)
		}
	}
	for _, f := range found {
		s := api.SkillInfo{Name: f.Name, About: skillDesc(f.Path), From: "user", Path: f.Path, Agents: []string{}, Fixed: []string{}, Every: f.User && slices.Contains(every, f.Name), Use: uses.skill(f.Name)}
		if slices.Contains(skills.Known, f.Name) {
			s.From = "smithy"
		} else if !f.User {
			s.From, s.Projects = "project", f.Projects
		}
		if f.Declared != "" {
			join(&s.Use, uses.skill(f.Declared))
		}
		for _, a := range f.Agents {
			if skills.CanLeaveOut(a) {
				s.Agents = append(s.Agents, a)
			} else {
				s.Fixed = append(s.Fixed, a)
			}
		}
		if s.Every {
			for _, a := range kitAgents {
				if slices.Contains(present, a) && !slices.Contains(s.Agents, a) && !slices.Contains(s.Fixed, a) {
					s.Agents = append(s.Agents, a)
				}
			}
		}
		s.On = len(s.Agents) > 0 && !slices.Contains(off, f.Name)
		s.Switch = agents.ValidSkill(f.Name) && (f.Declared == "" || agents.ValidSkill(f.Declared)) && (len(s.Agents) > 0 || f.User && len(s.Fixed) == 0)
		out.Skills = append(out.Skills, s)
	}
	return out
}

// listSkills is GET /v1/skills: every skill of smithy, the user and the known projects.
func (sv *Server) listSkills(w http.ResponseWriter, r *http.Request) {
	if configGuard(w, r) {
		writeJSON(w, 200, skillList(&sv.uses))
	}
}

func foundSkill(w http.ResponseWriter, name string) (skills.Found, bool) {
	found, _ := skills.Find(layout.UserHome(), projectDirs(), os.Getenv)
	i := slices.IndexFunc(found, func(f skills.Found) bool { return f.Name == name })
	if i < 0 {
		writeJSON(w, 404, map[string]string{"error": "no such skill: " + text.Clean(name)})
		return skills.Found{}, false
	}
	return found[i], true
}

// readSkill is GET /v1/skills/{name}: its SKILL.md. Only a skill of the list can be read.
func (sv *Server) readSkill(w http.ResponseWriter, r *http.Request) {
	if !configGuard(w, r) {
		return
	}
	s, ok := foundSkill(w, r.PathValue("name"))
	if !ok {
		return
	}
	f, err := os.Open(s.Path)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "the skill's file could not be opened"})
		return
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxSkillText))
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "the skill's file could not be read"})
		return
	}
	writeJSON(w, 200, api.SkillText{Name: s.Name, Path: s.Path, Text: strings.ToValidUTF8(string(b), "")})
}

var skillsMu sync.Mutex

// changeSkill is PUT /v1/skills/{name}. It only changes two settings, kit.skills_off and kit.skills: the
// next session gets the skill or not, and no skill file is written, moved or linked anywhere.
func (sv *Server) changeSkill(w http.ResponseWriter, r *http.Request) {
	if !settingsGuard(w, r) {
		return
	}
	var q api.SkillEdit
	if !readBody(w, r, &q, `{"on":true|false,"every":true|false}`) {
		return
	}
	f, ok := foundSkill(w, r.PathValue("name"))
	if !ok {
		return
	}
	skillsMu.Lock() // the lists are read, changed and written: two switches at once keep both
	defer skillsMu.Unlock()
	list := skillList(&sv.uses)
	s := list.Skills[slices.IndexFunc(list.Skills, func(s api.SkillInfo) bool { return s.Name == f.Name })]
	if q.On != nil && !s.Switch {
		writeJSON(w, 409, map[string]string{"error": "smithy cannot tell " + strings.Join(s.Fixed, ", ") + " to leave this skill out"})
		return
	}
	if q.Every != nil && *q.Every && (!f.User || !agents.ValidSkill(f.Name)) {
		writeJSON(w, 409, map[string]string{"error": "only a skill in one of your own folders can go to every agent"})
		return
	}
	names := []string{f.Name}
	if f.Declared != "" {
		names = append(names, f.Declared)
	}
	every := q.Every
	if q.On != nil {
		if err := setNames("kit.skills_off", agents.SkillsOff(), names, !*q.On); err != nil {
			writeJSON(w, 500, map[string]string{"error": "settings not saved"})
			return
		}
		if yes := true; *q.On && len(s.Agents) == 0 && every == nil {
			every = &yes // no agent has it by itself, so on means that smithy hands it over
		}
	}
	if every != nil {
		_, kit := agents.KitChoice()
		if err := setNames("kit.skills", kit, names[:1], *every); err != nil {
			writeJSON(w, 500, map[string]string{"error": "settings not saved"})
			return
		}
	}
	writeJSON(w, 200, skillList(&sv.uses))
}

// setNames adds names to the comma list at key, or takes them out.
func setNames(key string, have, names []string, in bool) error {
	have = slices.DeleteFunc(slices.Clone(have), func(n string) bool { return slices.Contains(names, n) })
	if in {
		have = append(have, names...)
	}
	if len(have) == 0 {
		_, err := config.Unset(config.UserFile(), key)
		return err
	}
	return config.Set(config.UserFile(), key, strings.Join(have, ","))
}
