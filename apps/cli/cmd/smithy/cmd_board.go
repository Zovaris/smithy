package main

import (
	"os"

	"github.com/Zovaris/smithy/apps/cli/internal/work/board"
)

func registerBoard() {
	board.RegisterSource()
	register("board", harnessSummary["board"], board.Usage, "",
		func(args []string) int { return board.Main(args, os.Stdout, os.Stderr) })
	registerSub("board", "add", "--body= --priority= --labels= --blocked-by=")
	registerSub("board", "list", "--state= --json")
	registerSub("board", "show", "--json")
	registerSub("board", "set", "--state= --title= --body= --priority= --labels= --blocked-by= --branch= --pr= --status=")
	registerSub("board", "claim", "--by= --ttl= --release")
	registerSub("board", "sync", "")
}
