package skills

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestFindSaysWhereEachSkillIsAndWhoLoadsIt(t *testing.T) {
	home, top := t.TempDir(), t.TempDir()
	t.Setenv("SMITHY_HOME", filepath.Join(home, ".smithy"))
	skill := func(dir, name, text string) string {
		p := filepath.Join(dir, name, "SKILL.md")
		write(t, p, text)
		return p
	}
	agents, claude, codex := filepath.Join(home, ".agents", "skills"), filepath.Join(home, ".claude", "skills"), filepath.Join(home, ".codex", "skills")
	shared := skill(agents, "shared", "---\nname: \"other name\"\n---\nx")
	skill(claude, "mine", "---\r\nname: mine\r\n---\r\nx")
	skill(codex, "alone", "no header")
	skill(agents, ".hidden", "x")
	write(t, filepath.Join(agents, "empty", "notes.md"), "x")
	mine := skill(filepath.Join(top, ".claude", "skills"), "mine", "x")
	theirs := skill(filepath.Join(top, ".claude", "skills"), "theirs", "---\ndescription: x\n---\nx")

	found, present := Find(home, []string{top}, func(string) string { return "" })
	if !slices.Contains(present, "claude") || !slices.Contains(present, "codex") || slices.Contains(present, "pi") {
		t.Fatalf("present: %v", present)
	}
	by := map[string]Found{}
	var names []string
	for _, f := range found {
		by[f.Name] = f
		names = append(names, f.Name)
	}
	if !slices.Equal(names, []string{"alone", "mine", "shared", "theirs"}) {
		t.Fatalf("names: %v", names)
	}
	if f := by["shared"]; f.Declared != "other name" || f.Path != shared || !f.User || !slices.Contains(f.Agents, "codex") || slices.Contains(f.Agents, "claude") {
		t.Errorf("shared: %+v", f)
	}
	if f := by["mine"]; f.Declared != "" || !f.User || f.Path == mine || !slices.Equal(f.Projects, []string{top}) || !slices.Contains(f.Agents, "claude") {
		t.Errorf("mine: %+v", f)
	}
	// A codex session of smithy does not see the user's own codex folder.
	if f := by["alone"]; !f.User || slices.Contains(f.Agents, "codex") {
		t.Errorf("alone: %+v", f)
	}
	if f := by["theirs"]; f.User || f.Path != theirs || f.Declared != "" || !slices.Equal(f.Projects, []string{top}) {
		t.Errorf("theirs: %+v", f)
	}
}

func TestOnlySomeHarnessesLeaveASkillOut(t *testing.T) {
	t.Parallel()
	for h, want := range map[string]bool{"claude": true, "codex": true, "opencode": true, "pi": false, "": false} {
		if CanLeaveOut(h) != want {
			t.Errorf("%q", h)
		}
	}
}

func TestDeclaredOfAFileThatIsGone(t *testing.T) {
	t.Parallel()
	if n := declared(filepath.Join(t.TempDir(), "SKILL.md"), "x"); n != "" {
		t.Fatalf("%q", n)
	}
}
