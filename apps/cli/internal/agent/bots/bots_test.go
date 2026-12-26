package bots

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func write(t *testing.T, name, s string) {
	t.Helper()
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(Dir(), name+".md"), []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTheMainBotIsBuiltInAndReplaceable(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	b, err := Load("")
	if err != nil || b.Name != Main || b.Autonomy != "" || !strings.HasPrefix(b.Instructions, "You are smithy") {
		t.Fatalf("%+v %v", b, err)
	}
	write(t, Main, "Only say hi.\n")
	if b, err = Load(Main); err != nil || b.Instructions != "Only say hi." {
		t.Fatalf("a file without a header: %+v %v", b, err)
	}
}

func TestABotFile(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	write(t, "ideas", "---\r\n# mine\r\nabout: Shapes ideas: fast\r\nmodel: opencode:zen/kimi-k3\r\neffort: low\r\nskills: grill-me, tdd,\r\nautonomy: manual\r\n---\r\nAsk first.\r\n---\r\nThen write.")
	b, err := Load("ideas")
	if err != nil || b.About != "Shapes ideas: fast" || b.Model.Agent != "opencode" || b.Model.Model != "zen/kimi-k3" || b.Effort != "low" ||
		strings.Join(b.Skills, "|") != "grill-me|tdd" || b.Autonomy != Manual || b.Instructions != "Ask first.\n---\nThen write." {
		t.Fatalf("%+v %v", b, err)
	}
	for s, want := range map[string]string{
		"---\nmodell: claude\n---\nx":           `does not know "modell"`,
		"---\nface: cube\n---\nx":               "face must be shape-color",
		"---\nabout: x\nno end":                 "no closing ---",
		"---\njust words\n---\nx":               "is not key: value",
		"---\nautonomy: yolo\n---\nx":           "auto or manual",
		"---\nskills: ../../etc\n---\nx":        "is no skill name",
		"---\nmodel: session\n---\nx":           "leave model out",
		"---\nmodel: claude:-x\n---\nx":         "bad entry",
		"---\nrole: plan\nmodel: codex\n---\nx": "keep one",
		"---\nabout: x\n---\n":                  "no instructions",
		strings.Repeat("a", MaxInstructions+1):  "over 20000",
	} {
		write(t, "bad", s)
		if _, err := Load("bad"); err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "bot bad") {
			t.Errorf("%.40q: %v, want %q", s, err, want)
		}
	}
	for _, n := range []string{"nobody", "../smithy", "A", "a/b"} {
		if _, err := Load(n); err == nil {
			t.Errorf("%s loaded", n)
		}
	}
}

func TestAFileFromItsParts(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	s := File([][2]string{{"about", "Reviews\nautonomy: auto"}, {"model", ""}, {"autonomy", "manual"}}, "\nRead it.\n---\nSay it.\n")
	b, err := Check("reviewer", s)
	if err != nil || b.Name != "reviewer" || b.About != "Reviews autonomy: auto" || b.Autonomy != Manual || b.Instructions != "Read it.\n---\nSay it." {
		t.Fatalf("%+v %v\n%s", b, err, s)
	}
	if _, err := os.Stat(Path("reviewer")); err == nil {
		t.Fatal("a check wrote the file")
	}
	for name, s := range map[string]string{"Bad Name": s, "x": "---\nautonomy: yolo\n---\nx"} {
		if _, err := Check(name, s); err == nil {
			t.Errorf("%s passed", name)
		}
	}
}

// What a person wrote is kept when its bot goes, each time.
func TestARemovedBotLeavesItsFile(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	for _, text := range []string{"First.", "Second.", "Third."} {
		if err := Save("mail", text); err != nil {
			t.Fatal(err)
		}
		if err := Remove("mail"); err != nil {
			t.Fatal(err)
		}
	}
	if slices.Contains(Names(), "mail") || slices.Contains(Names(), "archived") {
		t.Fatalf("still listed: %v", Names())
	}
	for file, want := range map[string]string{"mail.md": "First.", "mail.2.md": "Second.", "mail.3.md": "Third."} {
		if b, err := os.ReadFile(filepath.Join(Dir(), "archived", file)); err != nil || strings.TrimSpace(string(b)) != want {
			t.Errorf("%s: %q %v", file, b, err)
		}
	}
	if err := Remove(Main); err == nil {
		t.Error("one that comes with smithy was removed")
	}
}
