package daemon

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/work/stats"
	"github.com/Zovaris/smithy/apps/cli/internal/work/tasks"
)

// planFileMax is the largest plan file the daemon sends.
const planFileMax = 1 << 20

// planPart reports whether s names one folder or file inside the plans folder: one path element,
// not hidden, so a request never climbs out of it.
func planPart(s string) bool {
	return s != "" && !strings.HasPrefix(s, ".") && !strings.ContainsAny(s, `/\`) && filepath.Base(s) == s
}

// planDir is <plans>/<repo>/<plan> when both name a folder there.
func planDir(repo, plan string) (string, bool) {
	if !planPart(repo) || !planPart(plan) {
		return "", false
	}
	d := filepath.Join(layout.PlansHome(), repo, plan)
	fi, err := os.Stat(d)
	return d, err == nil && fi.IsDir()
}

// planCards are a task list's cards, each todo task marked when a blocker is still open.
func planCards(ts []tasks.Task) []TaskCard {
	open := map[string]bool{}
	for _, t := range tasks.Unblocked(ts) {
		open[t.File] = true
	}
	out := []TaskCard{}
	for _, t := range ts {
		c := card(t)
		c.Blocked = t.Status == "todo" && !open[t.File]
		out = append(out, c)
	}
	return out
}

// headingOf is the first "# " heading in the first lines of a markdown text, or "".
func headingOf(r io.Reader) string {
	sc := bufio.NewScanner(r)
	for n := 0; sc.Scan() && n < 40; n++ {
		if l := sc.Text(); strings.HasPrefix(l, "# ") {
			return strings.TrimSpace(l[2:])
		}
	}
	return ""
}

// summary is a plan's info from its cards. A plan whose spec has no title, or
// only the folder's name, is called by its first task's.
func summary(repo, name, title string, cs []TaskCard) PlanInfo {
	if (title == "" || title == name) && len(cs) > 0 {
		title = cs[0].Title
	}
	p := PlanInfo{Repo: repo, Name: name, Title: title, Total: len(cs), Counts: map[string]int{}}
	for _, c := range cs {
		p.Counts[c.Status]++
		if c.Blocked {
			p.Blocked++
		}
	}
	return p
}

// planInfo reads one plan's summary; its cards come back for the caller that shows them.
func planInfo(repo, name, dir string) (PlanInfo, []TaskCard) {
	cs := planCards(tasks.Read(dir))
	title := ""
	if f, err := os.Open(filepath.Join(dir, "spec.md")); err == nil {
		title = headingOf(f)
		f.Close()
	}
	p := summary(repo, name, title, cs)
	if fi, err := os.Stat(dir); err == nil {
		p.Updated = fi.ModTime()
	}
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		if fi, err := e.Info(); err == nil && strings.HasSuffix(e.Name(), ".md") && fi.ModTime().After(p.Updated) {
			p.Updated = fi.ModTime()
		}
	}
	p.Updated = p.Updated.UTC().Truncate(time.Second)
	return p, cs
}

// plansIn lists every plan under home (<home>/<repo>/<plan>, a folder with a spec or a task), the
// most recently changed first.
func plansIn(home string) []PlanInfo {
	out := []PlanInfo{}
	repos, _ := os.ReadDir(home)
	for _, r := range repos {
		if !r.IsDir() || !planPart(r.Name()) {
			continue
		}
		ps, _ := os.ReadDir(filepath.Join(home, r.Name()))
		for _, p := range ps {
			dir := filepath.Join(home, r.Name(), p.Name())
			if !p.IsDir() || !planPart(p.Name()) || !isPlan(dir) {
				continue
			}
			info, _ := planInfo(r.Name(), p.Name(), dir)
			out = append(out, info)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Updated.After(out[j].Updated) })
	return out
}

func isPlan(dir string) bool {
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		if e.Name() == "spec.md" || tasks.IsTaskFile(e.Name()) {
			return true
		}
	}
	return false
}

// demoPlan is one plan of the demo world (smithy daemon --demo) and its files' text.
type demoPlan struct {
	plan Plan
	text map[string]string
}

// demoPlans are the demo world's task lists as plans: its "blocked" tasks become todo tasks
// waiting on the task before them, and its done tasks get a PR.
func demoPlans() []demoPlan {
	now := time.Now()
	var out []demoPlan
	for i, tl := range stats.Demo(now).Tasks {
		ts := append([]tasks.Task(nil), tl.Tasks...)
		for j := range ts {
			if ts[j].Status == "blocked" && j > 0 {
				ts[j].Status, ts[j].Blockers = "todo", []string{ts[j-1].NN}
			}
			if ts[j].Status == "done" {
				ts[j].PR = fmt.Sprintf("https://github.com/acme/atlas/pull/%d", 480+i*10+j)
			}
		}
		cs := planCards(ts)
		p := summary(filepath.Base(filepath.Dir(tl.Dir)), filepath.Base(tl.Dir), headingOf(strings.NewReader(tl.Text["spec.md"])), cs)
		p.Updated = now.Add(-time.Duration(i*5+2) * time.Hour).UTC().Truncate(time.Second)
		out = append(out, demoPlan{plan: Plan{Info: p, Spec: tl.Text["spec.md"], Tasks: cs}, text: tl.Text})
	}
	return out
}

func (sv *Server) demoPlan(repo, name string) (demoPlan, bool) {
	for _, d := range demoPlans() {
		if d.plan.Info.Repo == repo && d.plan.Info.Name == name {
			return d, true
		}
	}
	return demoPlan{}, false
}

// listPlans is GET /v1/plans.
func (sv *Server) listPlans(w http.ResponseWriter, r *http.Request) {
	sc, ok := sv.scoped(w, r)
	if !ok {
		return
	}
	home := layout.PlansHome()
	if sv.StatsDemo {
		l := PlanList{Home: "/home/dev/.smithy/plans", Plans: []PlanInfo{}}
		for _, d := range demoPlans() {
			l.Plans = append(l.Plans, d.plan.Info)
		}
		writeJSON(w, 200, l)
		return
	}
	ps := plansIn(home)
	if sc != nil {
		ps = sc.plans(ps)
	}
	writeJSON(w, 200, PlanList{Home: home, Plans: ps})
}

// getPlan is GET /v1/plans/{repo}/{plan}: the plan's spec and its tasks.
func (sv *Server) getPlan(w http.ResponseWriter, r *http.Request) {
	repo, name := r.PathValue("repo"), r.PathValue("plan")
	if sv.StatsDemo {
		if d, ok := sv.demoPlan(repo, name); ok {
			writeJSON(w, 200, d.plan)
			return
		}
	}
	dir, ok := planDir(repo, name)
	if !ok {
		writeJSON(w, 404, map[string]string{"error": "no plan " + repo + "/" + name})
		return
	}
	info, cs := planInfo(repo, name, dir)
	spec, _ := readPlanFile(dir, "spec.md")
	writeJSON(w, 200, Plan{Info: info, Spec: tasks.MarkEmpty(spec), Tasks: cs})
}

// getPlanFile is GET /v1/plans/{repo}/{plan}/{file}: spec.md or one task file, read-only.
func (sv *Server) getPlanFile(w http.ResponseWriter, r *http.Request) {
	repo, name, file := r.PathValue("repo"), r.PathValue("plan"), r.PathValue("file")
	missing := func() {
		writeJSON(w, 404, map[string]string{"error": "no plan file " + repo + "/" + name + "/" + file})
	}
	if !planPart(file) || (file != "spec.md" && !tasks.IsTaskFile(file)) {
		missing()
		return
	}
	if sv.StatsDemo {
		if d, ok := sv.demoPlan(repo, name); ok {
			if t, ok := d.text[file]; ok {
				writeJSON(w, 200, planFile(file, t))
			} else {
				missing()
			}
			return
		}
	}
	dir, ok := planDir(repo, name)
	if !ok {
		missing()
		return
	}
	text, err := readPlanFile(dir, file)
	if err != nil {
		missing()
		return
	}
	writeJSON(w, 200, planFile(file, text))
}

// planFile is a file's text with its title, header lines and body split out.
func planFile(name, text string) PlanFile {
	text = tasks.MarkEmpty(text)
	title, fields, body := tasks.Header(text)
	if fields == nil {
		fields = [][2]string{}
	}
	return PlanFile{Name: name, Text: text, Title: title, Fields: fields, Body: body}
}

// readPlanFile reads a regular file of dir, at most planFileMax bytes.
func readPlanFile(dir, file string) (string, error) {
	p := filepath.Join(dir, file)
	fi, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() {
		return "", os.ErrNotExist
	}
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, planFileMax))
	return string(b), err
}
