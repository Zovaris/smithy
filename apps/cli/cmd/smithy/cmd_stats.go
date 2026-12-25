package main

import (
	"fmt"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/chat"
)

const statsUsage = `usage: smithy stats [url | --server <name|url>]
Opens the harness (smithy chat) on /stats: the forge's views, Overview, Agents, Incoming,
Decisions, Done, Activity, Worktrees, Plans, System and History, read from the daemon. The web UI
shows the same views under Stats. Keys: left/right or 1-9, 0 switch views; p counts the last 24
hours, 7 days or 30 days; up/down move; enter details; o open the link; r reload; esc close.`

func registerStats() {
	register("stats", "the harness on /stats: agents, incoming issues, what needs you, activity", statsUsage, "--server=",
		func(args []string) int {
			for _, a := range args {
				if a == "-h" || a == "--help" {
					fmt.Println(statsUsage)
					return 0
				}
			}
			return chat.Chat(append([]string{"--stats"}, args...))
		})
}
