package main

import (
	"github.com/Zovaris/smithy/apps/cli/internal/work/cards"
	"github.com/Zovaris/smithy/apps/cli/internal/work/decide"
)

func registerDecide() {
	register("decide", "optional decision model: rule flags and question impact", decide.Usage,
		"--base= --rules=", decide.Main)
	cards.RaiseImpact = decide.Raise
}
