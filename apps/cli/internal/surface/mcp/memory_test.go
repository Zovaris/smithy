package mcp

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/memory"
	"github.com/Zovaris/smithy/apps/cli/internal/data/store"
)

func TestMemoryToolsAskForBilingualTagsAndRephrasings(t *testing.T) {
	t.Parallel()
	st, err := store.Open(filepath.Join(t.TempDir(), "smithy.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	want := map[string][]string{
		"memory_add":    {"English and in the user's language", "synonyms"},
		"memory_update": {"English and in the user's language", "synonyms"},
		"memory_search": {"2-3", "other language"},
	}
	for _, tool := range MemoryTools(memory.New(st), "p", memory.Source{Agent: "a"}, false) {
		for _, w := range want[tool.Name] {
			if !strings.Contains(tool.Description, w) {
				t.Errorf("%s description lacks %q: %s", tool.Name, w, tool.Description)
			}
		}
	}
	if !strings.Contains(memory.Usage, "English and in your language") {
		t.Error("smithy memory help lacks the bilingual tags hint")
	}
}
