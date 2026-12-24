package main

import (
	"os"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
)

func registerWorkflow() {
	register("workflow", harnessSummary["workflow"], daemon.WorkflowUsage, "--json --limit= --input=",
		func(args []string) int { return daemon.WorkflowMain(args, os.Stdout, os.Stderr) })
	for _, s := range []string{"list", "show", "run", "history", "add", "validate", "example"} {
		registerSub("workflow", s, "--json --limit= --input=")
	}
	register("cron", harnessSummary["cron"], daemon.CronUsage, "--json --limit= --input= --workflow= --cron= --webhook --github= --label= --watch= --dir= --description= --prompt= --agent= --model= --effort= --when= --repo= --tz= --channel= --as=",
		func(args []string) int { return daemon.CronMain(args, os.Stdout, os.Stderr) })
	for _, s := range []string{"list", "show", "add", "enable", "disable", "run", "rm", "remove", "history", "hook"} {
		registerSub("cron", s, "--json --limit= --input= --workflow= --cron= --webhook --github= --label= --watch= --dir= --description= --prompt= --agent= --model= --effort= --when= --repo= --tz= --channel= --as=")
	}
	register("run", harnessSummary["run"], daemon.RunUsage, "--input= --save= --dir= --agent= --model= --effort=",
		func(args []string) int { return daemon.RunMain(args, os.Stdout, os.Stderr) })
}
