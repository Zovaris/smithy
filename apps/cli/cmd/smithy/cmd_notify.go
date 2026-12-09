package main

import (
	"os"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/notify"
)

func registerNotify() {
	register("notify", "Telegram notifications from smithy auto serve: test, status", notify.Usage, "",
		func(args []string) int { return notify.Main(args, os.Stdout, os.Stderr) })
	registerSub("notify", "test", "--all")
	registerSub("notify", "status", "")
}
