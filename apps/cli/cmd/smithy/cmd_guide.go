package main

import (
	"embed"
	"fmt"
	"os"
	"sort"
	"strings"
)

//go:embed guide/*.md
var guideFS embed.FS

// guideTopics maps a smithy guide topic to its file, a copy of use-smithy's reference of the same name.
var guideTopics = map[string]string{
	"delegate": "DELEGATE.md",
	"settings": "SETTINGS.md",
}

func guideNames() string {
	names := make([]string, 0, len(guideTopics))
	for n := range guideTopics {
		names = append(names, n)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

const guideUsage = `usage: smithy guide [<topic>]
Prints a use-smithy guide as this binary knows it, so its commands and flags match the installed
smithy. Topics: delegate (spawn, await, answer: who may spawn, the brief, the result shape) and
settings (read freely, change on request). With no topic, lists them.`

func guideMain(args []string) int {
	if len(args) == 0 {
		fmt.Println("topics: " + guideNames())
		return 0
	}
	if args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Println(guideUsage)
		return 0
	}
	file, ok := guideTopics[strings.ToLower(args[0])]
	if !ok || len(args) > 1 {
		fmt.Fprintf(os.Stderr, "smithy guide: unknown topic %q (topics: %s)\n", strings.Join(args, " "), guideNames())
		return 2
	}
	b, err := guideFS.ReadFile("guide/" + file)
	if err != nil {
		fmt.Fprintln(os.Stderr, "smithy guide:", err)
		return 1
	}
	if _, err := os.Stdout.Write(b); err != nil {
		return 1
	}
	return 0
}

func registerGuide() {
	register("guide", "print a use-smithy guide: delegate, settings", guideUsage, "delegate settings", guideMain)
}
