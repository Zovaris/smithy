// Package bots reads what a bot is: a Markdown file with a short header and its instructions. A bot
// has no code of its own; what every bot may and may not do is in the daemon.
package bots

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/roles"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"
)

// Main is the bot that answers where a channel names none.
const Main = "smithy"

// Whether a bot merges what it built by itself or asks. A bot that says neither follows auto.merge.
const (
	Auto   = "auto"
	Manual = "manual"
)

// MaxInstructions is the longest a bot's instructions can be, in characters.
const MaxInstructions = 20000

// Bot is one bot. Role (of the roster) or Model says which model it runs on, neither for the default.
type Bot struct {
	Name, About, Role, Effort, Autonomy string
	Model                               roles.Entry
	Skills                              []string
	Instructions                        string
}

// own are the bots that come with smithy; a file of the same name in Dir replaces one.
//
//go:embed *.md
var own embed.FS

var (
	nameRe  = lazyre.Lazy(`^[a-z0-9][a-z0-9_-]{0,31}$`)
	skillRe = lazyre.Lazy(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$`)
)

// ValidName reports whether name can be a bot's.
func ValidName(name string) bool { return nameRe.MatchString(name) }

// Dir is where the user's bots are, one <name>.md each.
func Dir() string { return filepath.Join(layout.Home(), "bots") }

// Load reads the bot name ("" for Main).
func Load(name string) (Bot, error) {
	if name == "" {
		name = Main
	}
	if !ValidName(name) {
		return Bot{}, fmt.Errorf("bot %q: a name takes up to 32 lowercase letters, digits, - and _", name)
	}
	path := filepath.Join(Dir(), name+".md")
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if raw, err = own.ReadFile(name + ".md"); err != nil {
			return Bot{}, fmt.Errorf("there is no bot %s: write it in %s", name, path)
		}
	}
	if err != nil {
		return Bot{}, fmt.Errorf("bot %s: %w", name, err)
	}
	b, err := parse(string(raw))
	if err != nil {
		return Bot{}, fmt.Errorf("bot %s: %w", name, err)
	}
	b.Name = name
	return b, nil
}

// parse reads a bot file: "key: value" lines between two --- lines, which may be left out, then the
// instructions. A key it does not know is an error, so a typo never passes for a setting.
func parse(s string) (Bot, error) {
	var b Bot
	s = strings.ReplaceAll(strings.TrimPrefix(s, "\ufeff"), "\r\n", "\n")
	if rest, ok := strings.CutPrefix(s, "---\n"); ok {
		head, body, ok := strings.Cut("\n"+rest, "\n---\n")
		if !ok {
			return b, errors.New("the header has no closing ---")
		}
		s = body
		for _, l := range strings.Split(head, "\n") {
			if l = strings.TrimSpace(l); l == "" || strings.HasPrefix(l, "#") {
				continue
			}
			k, v, ok := strings.Cut(l, ":")
			if !ok {
				return b, fmt.Errorf("%q is not key: value", l)
			}
			if err := b.set(strings.TrimSpace(k), strings.TrimSpace(v)); err != nil {
				return b, err
			}
		}
	}
	b.Instructions = strings.TrimSpace(s)
	switch {
	case b.Role != "" && b.Model.Agent != "":
		return b, errors.New("role and model both pick the model: keep one")
	case b.Instructions == "":
		return b, errors.New("it has no instructions")
	case utf8.RuneCountInString(b.Instructions) > MaxInstructions:
		return b, fmt.Errorf("its instructions are over %d characters", MaxInstructions)
	}
	return b, nil
}

func (b *Bot) set(k, v string) (err error) {
	if v == "" {
		return nil
	}
	switch k {
	case "about":
		b.About = v
	case "role":
		b.Role = v
	case "effort":
		b.Effort = v
	case "model":
		if b.Model, err = roles.Parse(v); err == nil && b.Model.Agent == roles.Session {
			err = errors.New("model: session means nothing here; leave model out for the default one")
		}
		return err
	case "autonomy":
		if v != Auto && v != Manual {
			return errors.New("autonomy must be auto or manual")
		}
		b.Autonomy = v
	case "skills":
		for _, n := range strings.Split(v, ",") {
			if n = strings.TrimSpace(n); n == "" {
				continue
			}
			if !skillRe.MatchString(n) {
				return fmt.Errorf("skills: %q is no skill name", n)
			}
			b.Skills = append(b.Skills, n)
		}
	default:
		return fmt.Errorf("it does not know %q (about, role, model, effort, skills, autonomy)", k)
	}
	return nil
}
