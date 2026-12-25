package mcp

import (
	"slices"
	"strings"
	"sync"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/memory"
)

// Listed is one of smithy's own tools as a person reads it: its group and who gets it.
type Listed struct {
	Name, Description, Group, Who string
}

// Catalog lists every tool `smithy mcp` can offer. It is made from the same constructors as the server,
// so a new tool or a changed description shows here by itself; nothing is called, so nothing is connected.
var Catalog = sync.OnceValue(func() []Listed {
	var out []Listed
	add := func(group, who string, ts ...Tool) {
		for _, t := range ts {
			out = append(out, Listed{t.Name, t.Description, group, who})
		}
	}
	add("Memory", "", MemoryTools(nil, "", memory.Source{}, false)...)
	add("Files and questions", "", SearchTool(""), AskTool("", 0, nil), SecretTool(nil))
	add("Board", "", BoardTools(nil, "")...)
	add("Child agents", "", Tools(TaskCommands(nil, Caller{}))...)
	add("Background work", "sessions", TaskTools(nil)...)
	add("Other sessions", "sessions", BusTools("", nil)...)
	add("Other sessions", "sessions", PersonTool(nil))
	add("Chats", "bots", append(ChatTools(nil), ModeTool(nil))...)
	add("Settings", "", ConfigTools(false)...)
	for i, t := range out {
		if t.Name == "time" {
			out[i].Group = "Settings"
		}
	}
	return out
})

// BuiltinNames are the names in Catalog, sorted: each has a switch, mcp.tools.<name>.
func BuiltinNames() []string {
	var out []string
	for _, t := range Catalog() {
		out = append(out, t.Name)
	}
	slices.SortFunc(out, strings.Compare)
	return out
}
