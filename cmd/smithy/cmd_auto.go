package main

import (
	"github.com/Zovaris/smithy/internal/auto"
	"github.com/Zovaris/smithy/internal/linear"
	"github.com/Zovaris/smithy/internal/tui/kit"
	"github.com/Zovaris/smithy/internal/tui/serveview"
)

func registerAuto() {
	linear.RegisterSource()
	register("auto", "autonomous intake: poll issue sources, take queued issues, report back, serve the loop", auto.Usage, "", autoMain)
	registerSub("auto", "poll", "--source=")
	registerSub("auto", "take", "--max=")
	registerSub("auto", "report", "--pr=")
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
