// Command changes keeps CHANGELOG.md free of merge conflicts: each pull request adds one fragment,
// changes/<id>.md, and a release compiles them into CHANGELOG.md.
//
//	go run ./tools/changes check [--base REV] [--released]
//	go run ./tools/changes release vX.Y.Z [--topic "Name"] [--date YYYY-MM-DD]
//	go run ./tools/changes archive
//
// check validates every fragment and fails when the diff against the merge base with REV (or
// $CHANGES_BASE) edits the Unreleased block of CHANGELOG.md, which only a release commit may do.
// --released also fails while fragments remain. release merges the fragments into Unreleased,
// opens the version section above it, deletes the fragments and moves versions beyond the newest
// two into docs/changelogs/archive.md. archive does only that last step and can be rerun.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	dir            = "changes"
	changelog      = "CHANGELOG.md"
	unreleasedHead = "## Unreleased"
	archivePath    = "docs/changelogs/archive.md"
	keepVersions   = 2
	archiveLink    = "Older versions: [docs/changelogs/archive.md](docs/changelogs/archive.md)."
	archiveHeader  = "# Changelog archive\n\nOlder versions, newest first. The current ones are in [CHANGELOG.md](../CHANGELOG.md).\n\n"
)

var order = []string{"Highlights", "New", "Fixed", "Details"}

var (
	nameRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.md$`)
	versionRe = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)
)

// Fragment is one parsed changes/<id>.md: its bullet lines per section.
type Fragment struct {
	Name     string
	Sections map[string][]string
}

func rank(section string) int {
	for i, s := range order {
		if s == section {
			return i
		}
	}
	return -1
}

// ParseFragment checks a fragment's name and text: `### Highlights`, `### New`, `### Fixed` and
// `### Details` in that order, each at most once and holding bullets.
func ParseFragment(name, text string) (Fragment, error) {
	f := Fragment{Name: name, Sections: map[string][]string{}}
	if !nameRe.MatchString(name) || name == "README.md" {
		return f, fmt.Errorf("%s: name must be <id>.md (letters, digits, . _ -)", name)
	}
	cur, last := "", -1
	for i, line := range strings.Split(text, "\n") {
		switch {
		case strings.HasPrefix(line, "### "):
			cur = strings.TrimSpace(line[4:])
			r := rank(cur)
			if r < 0 {
				return f, fmt.Errorf("%s:%d: unknown section %q (use %s)", name, i+1, cur, strings.Join(order, ", "))
			}
			if _, dup := f.Sections[cur]; dup {
				return f, fmt.Errorf("%s:%d: section %q twice", name, i+1, cur)
			}
			if r < last {
				return f, fmt.Errorf("%s:%d: section %q out of order (%s)", name, i+1, cur, strings.Join(order, ", "))
			}
			last = r
			f.Sections[cur] = nil
		case strings.HasPrefix(line, "#"):
			return f, fmt.Errorf("%s:%d: only ### section headings are allowed", name, i+1)
		case strings.TrimSpace(line) == "":
		case cur == "":
			return f, fmt.Errorf("%s:%d: text before the first ### section", name, i+1)
		case strings.HasPrefix(line, "- "):
			f.Sections[cur] = append(f.Sections[cur], strings.TrimRight(line, " \t"))
		case (line[0] == ' ' || line[0] == '\t') && len(f.Sections[cur]) > 0:
			f.Sections[cur] = append(f.Sections[cur], strings.TrimRight(line, " \t"))
		default:
			return f, fmt.Errorf("%s:%d: lines are bullets starting with \"- \"", name, i+1)
		}
	}
	if len(f.Sections) == 0 {
		return f, fmt.Errorf("%s: no sections", name)
	}
	for s, b := range f.Sections {
		if len(b) == 0 {
			return f, fmt.Errorf("%s: section %q is empty", name, s)
		}
	}
	return f, nil
}

// unreleasedRange returns the line range [start, end) of the Unreleased block, heading included.
func unreleasedRange(lines []string) (int, int, error) {
	start := -1
	for i, l := range lines {
		if strings.TrimRight(l, " ") == unreleasedHead {
			start = i
			break
		}
	}
	if start < 0 {
		return 0, 0, errors.New(changelog + ` has no "## Unreleased" heading`)
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			end = i
			break
		}
	}
	return start, end, nil
}

func unreleasedText(cl string) string {
	lines := strings.Split(cl, "\n")
	s, e, err := unreleasedRange(lines)
	if err != nil {
		return ""
	}
	return strings.Join(lines[s:e], "\n")
}

// insert adds bullets to a section of the block (the first one, or the last for Details), creating
// the section in order when it is missing.
func insert(block []string, section string, bullets []string) []string {
	idx, firstLater := -1, -1
	for i, l := range block {
		if !strings.HasPrefix(l, "### ") {
			continue
		}
		name := strings.TrimSpace(l[4:])
		if name == section && (idx < 0 || section == "Details") {
			idx = i
		}
		if firstLater < 0 && rank(name) > rank(section) {
			firstLater = i
		}
	}
	if idx < 0 {
		at := len(block)
		if firstLater >= 0 {
			at = firstLater
		}
		add := append([]string{"### " + section, ""}, bullets...)
		add = append(add, "")
		out := append([]string{}, block[:at]...)
		for len(out) > 0 && out[len(out)-1] == "" {
			out = out[:len(out)-1]
		}
		out = append(out, "")
		out = append(out, add...)
		return append(out, block[at:]...)
	}
	end := len(block)
	for i := idx + 1; i < len(block); i++ {
		if strings.HasPrefix(block[i], "### ") {
			end = i
			break
		}
	}
	at := end
	for at > idx+1 && strings.TrimSpace(block[at-1]) == "" {
		at--
	}
	out := append([]string{}, block[:at]...)
	out = append(out, bullets...)
	return append(out, block[at:]...)
}

// Release merges the fragments (by file name) into the Unreleased block and opens the version
// section with it, leaving an empty Unreleased above.
func Release(cl string, frags []Fragment, version, topic, date string) (string, error) {
	if !versionRe.MatchString(version) {
		return "", fmt.Errorf("version %q: want vX.Y.Z", version)
	}
	lines := strings.Split(cl, "\n")
	s, e, err := unreleasedRange(lines)
	if err != nil {
		return "", err
	}
	block := append([]string{}, lines[s+1:e]...)
	sort.Slice(frags, func(i, j int) bool { return frags[i].Name < frags[j].Name })
	for _, sec := range order {
		var bullets []string
		for _, f := range frags {
			bullets = append(bullets, f.Sections[sec]...)
		}
		if len(bullets) > 0 {
			block = insert(block, sec, bullets)
		}
	}
	if strings.TrimSpace(strings.Join(block, "")) == "" {
		return "", errors.New("nothing to release: no fragments and Unreleased is empty")
	}
	for len(block) > 0 && strings.TrimSpace(block[0]) == "" {
		block = block[1:]
	}
	for len(block) > 0 && strings.TrimSpace(block[len(block)-1]) == "" {
		block = block[:len(block)-1]
	}
	heading := "## " + version + " — " + date
	if topic != "" {
		heading += " — " + topic
	}
	out := append([]string{}, lines[:s+1]...)
	out = append(out, "", heading, "")
	out = append(out, block...)
	out = append(out, "")
	out = append(out, lines[e:]...)
	return strings.Join(out, "\n"), nil
}

// Archive moves the released versions beyond the newest keep from cl to the top of archive (newest
// first, same text) and makes sure cl links to the archive. It returns both texts and how many
// versions moved; run again it changes nothing.
func Archive(cl, archive string, keep int) (string, string, int) {
	lines := strings.Split(cl, "\n")
	var starts []int
	for i, l := range lines {
		if strings.HasPrefix(l, "## v") {
			starts = append(starts, i)
		}
	}
	moved := 0
	if len(starts) > keep {
		cut := starts[keep]
		old := strings.TrimRight(strings.Join(lines[cut:], "\n"), "\n")
		moved = len(starts) - keep
		lines = lines[:cut]
		for len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		lines = append(lines, "")
		if archive == "" {
			archive = archiveHeader
		}
		if at := strings.Index(archive, "\n## v"); at < 0 {
			archive = strings.TrimRight(archive, "\n") + "\n\n" + old + "\n"
		} else {
			archive = archive[:at+1] + old + "\n\n" + archive[at+1:]
		}
	}
	cl = strings.Join(lines, "\n")
	if moved > 0 && !strings.Contains(cl, archiveLink) {
		if i := strings.Index(cl, "\n"+unreleasedHead); i >= 0 {
			cl = cl[:i+1] + archiveLink + "\n\n" + cl[i+1:]
		}
	}
	return cl, archive, moved
}

// CheckDirect fails when head edits the Unreleased block that base has, unless it is a release.
func CheckDirect(base, head string, release bool) error {
	if release || unreleasedText(base) == unreleasedText(head) {
		return nil
	}
	return fmt.Errorf("%s: the Unreleased block was edited directly; add a fragment changes/<id>.md instead (see changes/README.md)", changelog)
}

func readFragments(root string) ([]Fragment, error) {
	paths, err := filepath.Glob(filepath.Join(root, dir, "*.md"))
	if err != nil {
		return nil, err
	}
	var out []Fragment
	var bad []string
	for _, p := range paths {
		name := filepath.Base(p)
		if name == "README.md" {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		f, err := ParseFragment(name, string(b))
		if err != nil {
			bad = append(bad, err.Error())
			continue
		}
		out = append(out, f)
	}
	if len(bad) > 0 {
		return nil, errors.New(strings.Join(bad, "\n"))
	}
	return out, nil
}

func git(args ...string) (string, error) {
	out, err := exec.Command("git", args...).Output()
	return string(out), err
}

// baseChangelog is CHANGELOG.md at the merge base of rev and HEAD (at rev itself when there is none).
func baseChangelog(rev string) (string, error) {
	if mb, err := git("merge-base", rev, "HEAD"); err == nil {
		rev = strings.TrimSpace(mb)
	}
	return git("show", rev+":"+changelog)
}

func check(base string, released bool) error {
	frags, err := readFragments(".")
	if err != nil {
		return err
	}
	if released && len(frags) > 0 {
		return fmt.Errorf("%d fragment(s) left in %s/: run go run ./tools/changes release", len(frags), dir)
	}
	if base == "" {
		base = os.Getenv("CHANGES_BASE")
	}
	if base == "" {
		return nil
	}
	old, err := baseChangelog(base)
	if err != nil {
		return fmt.Errorf("base %s: %w", base, err)
	}
	head, err := os.ReadFile(changelog)
	if err != nil {
		return err
	}
	// A release commit deletes fragments or opens a version section the base lacks.
	removed, _ := git("diff", "--name-only", "--diff-filter=D", base, "HEAD", "--", dir)
	opened := newVersion(old, string(head))
	return CheckDirect(old, string(head), strings.TrimSpace(removed) != "" || opened)
}

func newVersion(base, head string) bool {
	have := map[string]bool{}
	for _, l := range strings.Split(base, "\n") {
		if strings.HasPrefix(l, "## v") {
			have[l] = true
		}
	}
	for _, l := range strings.Split(head, "\n") {
		if strings.HasPrefix(l, "## v") && !have[l] {
			return true
		}
	}
	return false
}

func release(version, topic, date string) error {
	frags, err := readFragments(".")
	if err != nil {
		return err
	}
	cl, err := os.ReadFile(changelog)
	if err != nil {
		return err
	}
	out, err := Release(string(cl), frags, version, topic, date)
	if err != nil {
		return err
	}
	if err := os.WriteFile(changelog, []byte(out), 0o644); err != nil {
		return err
	}
	for _, f := range frags {
		if err := os.Remove(filepath.Join(dir, f.Name)); err != nil {
			return err
		}
	}
	fmt.Printf("%s: %d fragment(s) compiled as %s\n", changelog, len(frags), version)
	return archive()
}

func archive() error {
	cl, err := os.ReadFile(changelog)
	if err != nil {
		return err
	}
	old, err := os.ReadFile(archivePath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	out, ar, n := Archive(string(cl), string(old), keepVersions)
	if n == 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(archivePath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(archivePath, []byte(ar), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(changelog, []byte(out), 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d version(s) moved to %s\n", changelog, n, archivePath)
	return nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: changes check [--base REV] [--released] | release vX.Y.Z [--topic T] [--date D] | archive")
	}
	var base, topic, positional string
	date := time.Now().Format("2006-01-02")
	released := false
	for i := 1; i < len(args); i++ {
		switch a := args[i]; a {
		case "--base", "--topic", "--date":
			if i+1 >= len(args) {
				return fmt.Errorf("%s needs a value", a)
			}
			i++
			switch a {
			case "--base":
				base = args[i]
			case "--topic":
				topic = args[i]
			default:
				date = args[i]
			}
		case "--released":
			released = true
		default:
			positional = a
		}
	}
	switch args[0] {
	case "check":
		return check(base, released)
	case "archive":
		return archive()
	case "release":
		return release(positional, topic, date)
	}
	return fmt.Errorf("unknown command %q", args[0])
}
