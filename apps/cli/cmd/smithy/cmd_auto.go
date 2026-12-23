package main

import (
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/serveview"
	"github.com/Zovaris/smithy/apps/cli/internal/work/auto"
	"github.com/Zovaris/smithy/apps/cli/internal/work/linear"
)

func registerAuto() {
	linear.RegisterSource()
	register("auto", "autonomous intake: poll issue sources, take queued issues, report back, serve the loop", auto.Usage, "", autoMain)
	registerSub("auto", "poll", "--source=")
	registerSub("auto", "take", "--max=")
	registerSub("auto", "report", "--pr= --needs-person")
	registerSub("auto", "status", "--json")
	registerSub("auto", "serve", "--agent= --once --max-hours=")
}

var serveMain = auto.ServeMain

func autoMain(args []string) int {
	if len(args) > 0 && args[0] == "serve" {
		kit.Version = version
		return serveMain(args[1:], serveview.RunServeView)
	}
	return auto.Main(args)
}
