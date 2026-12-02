//go:build harness

package main

import (
	"os"

	"github.com/Zovaris/smithy/internal/memory"
)

func registerMemory() {
	register("memory", harnessSummary["memory"], memory.Usage, "--scope= --topic= --tags= --json --all",
		func(args []string) int { return memory.Main(args, os.Stdout, os.Stderr) })
	for _, s := range []string{"list", "search", "add", "edit", "pin", "unpin", "forget", "approve", "reject", "export", "import", "import-claude"} {
		registerSub("memory", s, "--scope= --topic= --tags= --json --all")
	}
}
