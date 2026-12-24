package skills

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
)

// Found is one skill by name, with every place that has it.
type Found struct {
	Name string
	// Declared is the name in its frontmatter, when that is another one: codex knows it by that.
	Declared string
	// Path is the SKILL.md a person reads: smithy's own or the user's before a project's.
	Path string
	// User is whether a folder of the user has it; Projects are the project folders that do.
	User     bool
	Projects []string
	// Agents are the harnesses here that load it by themselves in a session smithy starts.
	Agents []string
}

// switchable are the harnesses smithy can tell to leave a skill out (see agents.Inject).
var switchable = []string{"claude", "codex", "opencode"}

// CanLeaveOut reports whether smithy can tell harness h to leave a skill out.
func CanLeaveOut(h string) bool { return slices.Contains(switchable, h) }

func declared(path, folder string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	body, ok := strings.CutPrefix(strings.ReplaceAll(string(b), "\r\n", "\n"), "---\n")
	if !ok {
		return ""
	}
	head, _, _ := strings.Cut(body, "\n---")
	for l := range strings.SplitSeq(head, "\n") {
		if v, ok := strings.CutPrefix(l, "name:"); ok {
			if v = strings.Trim(strings.TrimSpace(v), `"'`); v != folder {
				return v
			}
			return ""
		}
	}
	return ""
}

// Find lists the skills of the user and of the projects in tops, by name, and the harnesses present here.
func Find(home string, tops []string, getenv func(string) string) (found []Found, present []string) {
	at := map[string]*Found{}
	see := func(dir, harness, top string) {
		es, _ := os.ReadDir(dir)
		for _, e := range es {
			f := filepath.Join(dir, e.Name(), "SKILL.md")
			if strings.HasPrefix(e.Name(), ".") || !isFile(f) {
				continue
			}
			x := at[e.Name()]
			if x == nil {
				x = &Found{Name: e.Name(), Path: f}
				at[e.Name()] = x
			}
			if top == "" {
				if !x.User {
					x.User, x.Path = true, f
				}
			} else if !slices.Contains(x.Projects, top) {
				x.Projects = append(x.Projects, top)
			}
			if harness != "" && !slices.Contains(x.Agents, harness) {
				x.Agents = append(x.Agents, harness)
			}
		}
	}
	for _, d := range []string{filepath.Join(home, ".agents", "skills"), filepath.Join(layout.Home(), "skills")} {
		see(d, "", "")
	}
	for _, h := range installHarnesses {
		if _, err := os.Stat(harnessMarker(h, home, getenv)); err != nil {
			continue
		}
		present = append(present, h)
		for _, d := range HarnessSkillDirs(harnessName(h), "", home, getenv) {
			// A codex session of smithy has a CODEX_HOME of its own, without the user's folder there.
			if h == "codex" && filepath.Base(filepath.Dir(d)) == ".codex" {
				see(d, "", "")
				continue
			}
			see(d, h, "")
		}
		for _, top := range tops {
			for _, d := range HarnessSkillDirs(harnessName(h), top, home, getenv) {
				if strings.HasPrefix(d, filepath.Clean(top)+string(filepath.Separator)) && top != home {
					see(d, h, top)
				}
			}
		}
	}
	for _, x := range at {
		x.Declared = declared(x.Path, x.Name)
		found = append(found, *x)
	}
	slices.SortFunc(found, func(a, b Found) int { return strings.Compare(a.Name, b.Name) })
	return found, present
}
