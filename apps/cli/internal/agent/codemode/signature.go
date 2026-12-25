package codemode

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/apiloop"
)

// Signature is how a tool is called, in one line: its name and the type of its arguments.
func Signature(name string, input json.RawMessage) string {
	return name + "(args: " + tsType(input) + ")"
}

// Misfit says what of args input does not take, "" when they fit. It looks at the names alone: whether a value
// is right is the tool's own to say.
func Misfit(input json.RawMessage, args map[string]any) string {
	var s struct {
		schema
		More any `json:"additionalProperties"`
	}
	if json.Unmarshal(input, &s) != nil || len(s.Properties) == 0 {
		return ""
	}
	var miss, extra, out []string
	for _, r := range s.Required {
		if p := s.Properties[r]; p != nil && p.Default != nil {
			continue // the tool fills it in
		}
		if _, ok := args[r]; !ok {
			miss = append(miss, r)
		}
	}
	for a := range args {
		if _, ok := s.Properties[a]; !ok && (s.More == nil || s.More == false) {
			extra = append(extra, a)
		}
	}
	slices.Sort(extra)
	if len(miss) > 0 {
		out = append(out, "it needs "+strings.Join(miss, ", "))
	}
	if len(extra) > 0 {
		out = append(out, "it does not take "+strings.Join(extra, ", "))
	}
	return strings.Join(out, " and ")
}

// noSuch answers a call to a tool that is not there: those whose name shares a word with it, the closest first and
// with its signature, or every name.
func noSuch(name string, specs []apiloop.ToolSpec) error {
	words := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == '_' || r == '-' || r == '.' })
	}
	type near struct {
		spec apiloop.ToolSpec
		n    int
	}
	var ns []near
	names := make([]string, len(specs))
	want := words(name)
	for i, s := range specs {
		names[i] = s.Name
		n := 0
		for _, w := range words(s.Name) {
			if slices.ContainsFunc(want, func(x string) bool { return strings.HasPrefix(w, x) || strings.HasPrefix(x, w) }) {
				n++
			}
		}
		if n > 0 {
			ns = append(ns, near{s, n})
		}
	}
	if len(ns) == 0 {
		return fmt.Errorf("there is no tool %q. There are: %s", name, strings.Join(names, ", "))
	}
	slices.SortStableFunc(ns, func(a, b near) int { return b.n - a.n })
	said := fmt.Sprintf("there is no tool %q. The closest is tools.%s", name, Signature(ns[0].spec.Name, ns[0].spec.Schema))
	for i, x := range ns[1:min(len(ns), 4)] {
		said += map[bool]string{true: ". Also: ", false: ", "}[i == 0] + x.spec.Name
	}
	return fmt.Errorf("%s", said)
}

// ran is what a program called before it stopped, in order, with how many times.
type ran []struct {
	name string
	n    int
}

func (r *ran) add(name string) {
	for i := range *r {
		if (*r)[i].name == name {
			(*r)[i].n++
			return
		}
	}
	*r = append(*r, struct {
		name string
		n    int
	}{name, 1})
}

func (r ran) String() string {
	out := make([]string, len(r))
	for i, x := range r {
		out[i] = x.name
		if x.n > 1 {
			out[i] += fmt.Sprintf(" %d times", x.n)
		}
	}
	return strings.Join(out, ", ")
}
