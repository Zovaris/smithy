package chat

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
	"github.com/charmbracelet/x/ansi"
)

// knownSettings lists every known setting as the daemon does, with what was set.
type knownSettings struct{ fakeSettings }

func (f *knownSettings) Settings(context.Context) (api.Settings, error) {
	var out api.Settings
	for _, k := range config.Known {
		r := api.SettingRow{Key: k.Key, Label: config.Label(k.Key), Value: k.Default, Default: k.Default, Meaning: k.Meaning, Src: "default", Group: config.GroupOf(k.Key)}
		r.Kind, r.Options = config.KindOf(k.Key)
		for _, s := range f.set {
			if s[0] == k.Key {
				r.Value, r.Src = s[1], "user"
			}
		}
		out.Settings = append(out.Settings, r)
	}
	return out, nil
}

// The generic /config list covers auto.statuses: it shows, explains itself and edits as text, names
// with spaces included. SMITHY_RENDER_DIR keeps the screens as evidence.
func TestConfigEditsAutoStatuses(t *testing.T) {
	f := &knownSettings{}
	m := newChatTest(0)
	m.width, m.height = 140, 40
	m.cfg = f
	m = cpress(typeIn(m, "/config"), ckey("enter"))
	m = cpress(typeIn(m, "auto.statuses"), ckey("down")) // auto.mode's meaning names it too, and comes first
	keep := func(name string) string {
		out := ansi.Strip(screen(m))
		if d := os.Getenv("SMITHY_RENDER_DIR"); d != "" {
			if err := os.WriteFile(d+"/"+name, []byte(out), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return out
	}
	if out := keep("tui-auto-statuses.txt"); !strings.Contains(out, "Statuses that opt an issue in") || !strings.Contains(out, "comma list of status names") {
		t.Fatalf("the setting does not show with its meaning:\n%s", out)
	}
	m = cpress(m, ckey("enter"))
	m = typeIn(m, "Approved, Ready for Dev")
	keep("tui-auto-statuses-editing.txt")
	m = cpress(m, ckey("enter"))
	if len(f.set) != 1 || f.set[0] != [2]string{"auto.statuses", "Approved, Ready for Dev"} {
		t.Fatalf("saved %v", f.set)
	}
	if out := keep("tui-auto-statuses-saved.txt"); !strings.Contains(out, "Approved, Ready for Dev") {
		t.Fatalf("the saved value does not show:\n%s", out)
	}
}
