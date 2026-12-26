// Package bots reads what a bot is: a Markdown file with a short header and its instructions. A bot
// has no code of its own; what every bot may and may not do is in the daemon.
package bots

import (
	"cmp"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/roles"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/x/fsx"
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
	Face                                string // see FaceParts, "" for the one its name gives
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
	raw, _, err := Text(name)
	if err != nil {
		return Bot{}, err
	}
	b, err := parse(raw)
	if err != nil {
		return Bot{}, fmt.Errorf("bot %s: %w", name, err)
	}
	b.Name = name
	return b, nil
}

// Path is where the file of the bot name is, or would be.
func Path(name string) string { return filepath.Join(Dir(), name+".md") }

// Text is the whole file of the bot name; ours reports that it is the one that comes with smithy.
func Text(name string) (s string, ours bool, err error) {
	if !ValidName(name) {
		return "", false, fmt.Errorf("bot %q: a name takes up to 32 lowercase letters, digits, - and _", name)
	}
	raw, err := os.ReadFile(Path(name))
	if errors.Is(err, fs.ErrNotExist) {
		if raw, err = own.ReadFile(name + ".md"); err != nil {
			return "", false, fmt.Errorf("there is no bot %s: write it in %s", name, Path(name))
		}
		return string(raw), true, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("bot %s: %w", name, err)
	}
	return string(raw), false, nil
}

// Names lists every bot: Main first, then the others by name.
func Names() []string {
	var out []string
	add := func(l []fs.DirEntry) {
		for _, e := range l {
			if n, ok := strings.CutSuffix(e.Name(), ".md"); ok && !e.IsDir() && ValidName(n) && n != Main && !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	l, _ := own.ReadDir(".")
	add(l)
	l, _ = os.ReadDir(Dir())
	add(l)
	slices.Sort(out)
	return append([]string{Main}, out...)
}

// Ships reports whether a bot name comes with smithy, replaced or not.
func Ships(name string) bool {
	_, err := own.ReadFile(name + ".md")
	return err == nil
}

// File is the text of a bot file: the header's keys that have a value, one line each, then the instructions.
func File(head [][2]string, instructions string) string {
	s := "---\n"
	for _, kv := range head {
		if v := strings.Join(strings.Fields(kv[1]), " "); v != "" {
			s += kv[0] + ": " + v + "\n"
		}
	}
	return s + "---\n" + strings.TrimSpace(instructions) + "\n"
}

// Check is the bot that text would be under name, or why it would be none. It writes nothing.
func Check(name, text string) (Bot, error) {
	if !ValidName(name) {
		return Bot{}, fmt.Errorf("bot %q: a name takes up to 32 lowercase letters, digits, - and _", name)
	}
	b, err := parse(text)
	b.Name = name
	return b, err
}

// Save writes the file of the bot name, once it reads as one.
func Save(name, text string) error {
	if _, err := Check(name, text); err != nil {
		return err
	}
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return err
	}
	return fsx.WriteAtomic(Path(name), []byte(strings.TrimRight(text, "\n")+"\n"), 0o600)
}

// Remove takes away your file of the bot name; one that comes with smithy is itself again. The file goes to
// archived/ in the same folder, since you wrote it: moved back, the bot is there again with its conversations.
func Remove(name string) error {
	if _, ours, err := Text(name); err != nil || ours {
		return cmp.Or(err, fmt.Errorf("the bot %s comes with smithy: it has no file to delete", name))
	}
	dir := filepath.Join(Dir(), "archived")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	to := filepath.Join(dir, name+".md")
	for i := 2; ; i++ {
		if _, err := os.Lstat(to); errors.Is(err, fs.ErrNotExist) {
			return os.Rename(Path(name), to)
		} else if err != nil {
			return err
		}
		to = filepath.Join(dir, fmt.Sprintf("%s.%d.md", name, i))
	}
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
	case "face":
		if err := checkFace(v); err != nil {
			return err
		}
		b.Face = v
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
		return fmt.Errorf("it does not know %q (about, role, model, effort, skills, autonomy, face)", k)
	}
	return nil
}
