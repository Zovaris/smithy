package proof

import (
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

func TestScanOverNoChangeIsNotClean(t *testing.T) {
	dir := newRepo(t)
	t.Chdir(dir)
	if c := ScanMain([]string{"--base", "HEAD"}); c != 3 {
		t.Fatalf("nothing changed since HEAD: exit %d, want 3 (nothing scanned)", c)
	}
	testkit.CommitFile(t, dir, "b.txt", "fine\n")
	if c := ScanMain([]string{"--base", "HEAD~1"}); c != 0 {
		t.Fatalf("one clean file: exit %d", c)
	}
}
