//go:build harness

package memory

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/Zovaris/smithy/internal/layout"
	"github.com/Zovaris/smithy/internal/store"
)

// Usage is the help text of smithy memory.
const Usage = `usage: smithy memory <list|search|add|edit|pin|unpin|forget|approve|reject|export|import|import-claude> ...

Memory mode (harness build): short facts and preferences every agent smithy launches gets as a
delimited data block and through the memory_* MCP tools. Scopes: user (you, across repos) and
project (this repo: its origin remote, else its folder). Agents save project memories directly;
their user memories wait here as proposals.

  list [--scope user|project] [--all] [--json]   this project's and your memories (--all: every project)
  search "<words>" [--json]
  add "<fact>" [--scope user|project] [--topic db/choice] [--tags "a b"]
  edit <id> "<fact>" [--tags "a b"]
                                                 tags: in English and in your language, plus 2-4
                                                 synonyms ("language idioma spanish english")
  pin <id> | unpin <id>                          pinned memories go first in every agent's block
  forget <id>                                    soft delete: kept in history, no longer used
  approve <id> | reject <id>                     an agent's proposed user memory
  export [dir]                                   user.md and project.md (default ~/.smithy/memory)
  import <file.md>...                            an export, edited or from another machine
  import-claude [dir]                            Claude Code auto memory for the repo at dir (default .)`

// Main runs smithy memory.
func Main(args []string, out, errw io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(out, Usage)
		return 0
	}
	pos, flags, err := parseFlags(args[1:])
	if err != nil {
		fmt.Fprintln(errw, err)
		return 2
	}
	st, err := store.Open(store.DefaultPath())
	if err != nil {
		fmt.Fprintln(errw, "memory:", err)
		return 1
	}
	defer st.Close()
	cwd, _ := os.Getwd()
	if err := run(New(st), args[0], pos, flags, ProjectID(cwd), cwd, out); err != nil {
		fmt.Fprintln(errw, err)
		if strings.HasPrefix(err.Error(), "usage") {
			return 2
		}
		return 1
	}
	return 0
}

func parseFlags(args []string) ([]string, map[string]string, error) {
	flags := map[string]string{}
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "--") {
			pos = append(pos, a)
			continue
		}
		k, v, eq := strings.Cut(strings.TrimPrefix(a, "--"), "=")
		switch {
		case k == "json" || k == "all":
			v = "true"
		case !eq:
			if i+1 >= len(args) {
				return nil, nil, fmt.Errorf("usage: --%s needs a value", k)
			}
			i++
			v = args[i]
		}
		if k != "json" && k != "all" && k != "scope" && k != "topic" && k != "tags" {
			return nil, nil, fmt.Errorf("usage: unknown flag --%s", k)
		}
		flags[k] = v
	}
	return pos, flags, nil
}

func idArg(pos []string) (int64, error) {
	if len(pos) == 0 {
		return 0, errors.New("usage: give a memory id")
	}
	n, err := strconv.ParseInt(strings.TrimPrefix(pos[0], "#"), 10, 64)
	if err != nil || n <= 0 {
		return 0, errors.New("usage: a memory id is a number like 12")
	}
	return n, nil
}

func show(out io.Writer, ms []Memory, asJSON bool) error {
	if asJSON {
		b, err := json.MarshalIndent(ms, "", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintln(out, string(b))
		return nil
	}
	if len(ms) == 0 {
		fmt.Fprintln(out, "no memories")
	}
	for _, m := range ms {
		l := Line(m)
		if m.Pinned {
			l = "* " + l
		}
		if m.Status == Proposed {
			l += "  (proposed by " + m.Agent + ")"
		}
		if m.Scope == Project {
			l += "  · " + m.Project
		}
		fmt.Fprintln(out, l)
	}
	return nil
}

func run(s *Store, sub string, pos []string, f map[string]string, project, cwd string, out io.Writer) error {
	me := Source{User: true}
	switch sub {
	case "list":
		fl := Filter{Scope: f["scope"], Project: project}
		if f["all"] == "true" {
			fl.Project = ""
		}
		ms, err := s.List(fl)
		if err != nil {
			return err
		}
		return show(out, ms, f["json"] == "true")
	case "search":
		if len(pos) == 0 {
			return errors.New("usage: smithy memory search \"<words>\"")
		}
		ms, err := s.Search(Query{Text: strings.Join(pos, " "), Project: project, Scope: f["scope"], Limit: 20, NoUse: true}, me)
		if err != nil {
			return err
		}
		return show(out, ms, f["json"] == "true")
	case "add":
		if len(pos) != 1 {
			return errors.New(`usage: smithy memory add "<fact>" [--scope user|project]`)
		}
		sc := f["scope"]
		if sc == "" {
			sc = Project
		}
		m, how, err := s.Add(Memory{Scope: sc, Project: project, Topic: f["topic"], Body: pos[0], Tags: f["tags"]}, me)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s #%d\n", how, m.ID)
	case "edit":
		id, err := idArg(pos)
		if err != nil || len(pos) != 2 {
			return errors.New(`usage: smithy memory edit <id> "<fact>"`)
		}
		if _, err := s.Update(id, pos[1], f["tags"], me); err != nil {
			return err
		}
		fmt.Fprintf(out, "updated #%d\n", id)
	case "pin", "unpin":
		id, err := idArg(pos)
		if err != nil {
			return err
		}
		if _, err := s.Pin(id, sub == "pin"); err != nil {
			return err
		}
		fmt.Fprintf(out, "%sned #%d\n", sub, id)
		if s.PinnedOver(project, Budget) {
			fmt.Fprintln(out, "note: pinned memories take over half the block; the extra ones compete with the rest")
		}
		return nil
	case "forget", "approve", "reject":
		id, err := idArg(pos)
		if err != nil {
			return err
		}
		switch sub {
		case "forget":
			err = s.Forget(id, me)
		case "approve":
			_, err = s.Approve(id)
		default:
			err = s.Reject(id)
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s #%d\n", map[string]string{"forget": "forgot", "approve": "approved", "reject": "rejected"}[sub], id)
	case "export":
		dir := layout.Home() + string(os.PathSeparator) + "memory"
		if len(pos) > 0 {
			dir = pos[0]
		}
		files, err := s.ExportDir(dir)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, "wrote "+strings.Join(files, ", "))
	case "import":
		if len(pos) == 0 {
			return errors.New("usage: smithy memory import <file.md> [more files]")
		}
		for _, p := range pos {
			fh, err := os.Open(p)
			if err != nil {
				return err
			}
			ms, err := Parse(fh)
			fh.Close()
			if err != nil {
				return fmt.Errorf("%s: %w", p, err)
			}
			a, u, sk, err := s.Import(ms, project)
			if err != nil {
				return fmt.Errorf("%s: %w", p, err)
			}
			fmt.Fprintf(out, "%s: %d added, %d updated, %d already there\n", p, a, u, sk)
		}
	case "import-claude":
		dir := cwd
		if len(pos) > 0 {
			dir = pos[0]
		}
		if out, err := gitTop(dir); err == nil {
			dir = out
		}
		mdir := ClaudeDir(layout.UserHome(), dir)
		ms, err := ReadClaude(mdir)
		if err != nil {
			return err
		}
		if len(ms) == 0 {
			fmt.Fprintln(out, "no Claude Code memories in "+mdir)
			return nil
		}
		a, u, sk, err := s.Import(ms, ProjectID(dir))
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s: %d added, %d updated, %d already there\n", mdir, a, u, sk)
	default:
		return fmt.Errorf("usage: unknown subcommand %q; see smithy memory --help", sub)
	}
	return nil
}
