package daemon

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// silentAgents run without telling smithy which tools they call, so no count has them.
var silentAgents = []string{"codex", "acp"}

// useDays is how many days back a use is counted by day; older ones only add to the total.
const useDays = 30

type dayUse struct{ calls, failed int }

type tally struct {
	days  map[int]dayUse
	total int
	last  time.Time
}

// toolUses counts the sessions' tool calls by the name the agent gave the tool, and the skills they read.
// It is filled from the log at the start and kept up to date with each call after that.
type toolUses struct {
	mu            sync.Mutex
	tools, skills map[string]*tally
}

// dayOf numbers the days of the local calendar.
func dayOf(t time.Time) int {
	y, m, d := t.Local().Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

func (u *toolUses) add(t ToolEvent, at time.Time) {
	if t.Name == "" {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.tools == nil {
		u.tools, u.skills = map[string]*tally{}, map[string]*tally{}
	}
	count(u.tools, t.Name, t.IsError, at)
	if s := skillOf(t); s != "" {
		count(u.skills, s, t.IsError, at)
	}
}

func count(m map[string]*tally, name string, failed bool, at time.Time) {
	c := m[name]
	if c == nil {
		c = &tally{days: map[int]dayUse{}}
		m[name] = c
	}
	c.total++
	if at.After(c.last) {
		c.last = at
	}
	day, today := dayOf(at), dayOf(time.Now())
	if day <= today-useDays {
		return
	}
	d := c.days[day]
	d.calls++
	if failed {
		d.failed++
	}
	c.days[day] = d
	for k := range c.days {
		if k <= today-useDays {
			delete(c.days, k)
		}
	}
}

// skillOf is the skill a tool call loads: the Skill tool, or a read of its SKILL.md.
func skillOf(t ToolEvent) string {
	var a struct {
		Skill    string `json:"skill"`
		Name     string `json:"name"`
		File     string `json:"file_path"`
		FilePath string `json:"filePath"`
		Path     string `json:"path"`
	}
	switch strings.ToLower(t.Name) {
	case "skill":
		if json.Unmarshal(t.Args, &a) != nil {
			return ""
		}
		return strings.TrimPrefix(or(a.Skill, a.Name), "smithy-kit:")
	case "read":
		if json.Unmarshal(t.Args, &a) != nil {
			return ""
		}
		f := filepath.ToSlash(or(a.File, or(a.FilePath, a.Path)))
		if dir, ok := strings.CutSuffix(f, "/SKILL.md"); ok {
			return dir[strings.LastIndex(dir, "/")+1:]
		}
	}
	return ""
}

func (c *tally) into(o *api.Use) {
	today := dayOf(time.Now())
	for day, d := range c.days {
		if day > today-useDays {
			o.Calls30 += d.calls
			o.Failed30 += d.failed
		}
		if day > today-7 {
			o.Calls7 += d.calls
			o.Failed7 += d.failed
		}
	}
	o.Total += c.total
	if !c.last.IsZero() && (o.Last == nil || c.last.After(*o.Last)) {
		last := c.last.UTC()
		o.Last = &last
	}
}

func join(o *api.Use, x api.Use) {
	o.Calls7, o.Failed7, o.Calls30, o.Failed30, o.Total = o.Calls7+x.Calls7, o.Failed7+x.Failed7, o.Calls30+x.Calls30, o.Failed30+x.Failed30, o.Total+x.Total
	if x.Last != nil && (o.Last == nil || x.Last.After(*o.Last)) {
		o.Last = x.Last
	}
}

// skill is how often the skill called name was used.
func (u *toolUses) skill(name string) api.Use {
	u.mu.Lock()
	defer u.mu.Unlock()
	var o api.Use
	if c := u.skills[name]; c != nil {
		c.into(&o)
	}
	return o
}

// byServer splits the counts by server and tool. Claude writes mcp__<server>__<tool>, opencode
// <Server>_<tool>, and an agent smithy runs by itself the bare name.
func (u *toolUses) byServer(servers []string, bare map[string]string) map[string]map[string]api.Use {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := map[string]map[string]api.Use{}
	for raw, c := range u.tools {
		server, tool := splitTool(raw, servers, bare)
		if server == "" {
			continue
		}
		if out[server] == nil {
			out[server] = map[string]api.Use{}
		}
		o := out[server][tool]
		c.into(&o)
		out[server][tool] = o
	}
	return out
}

func splitTool(raw string, servers []string, bare map[string]string) (server, tool string) {
	if rest, ok := strings.CutPrefix(raw, "mcp__"); ok {
		server, tool, ok = strings.Cut(rest, "__")
		if !ok || server == "" || tool == "" {
			return "", ""
		}
		return server, tool
	}
	if s, ok := bare[raw]; ok {
		return s, raw
	}
	for _, s := range servers {
		if len(raw) > len(s)+1 && raw[len(s)] == '_' && strings.EqualFold(raw[:len(s)], s) && len(s) > len(server) {
			server, tool = s, raw[len(s)+1:]
		}
	}
	return server, tool
}
