package mcp

import (
	"context"
	"errors"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

// People is what the daemon does for the tool person, in one daemon session (the key it holds).
type People interface {
	Person(ctx context.Context, q api.PersonReq) (string, error)
}

// PersonTool saves what a person says about themselves: their name and how to talk with them.
func PersonTool(connect func() (People, error)) Tool {
	talk := Str("how they like you to talk: short (and direct), warm, why (explains the why) or challenge (challenges them)")
	talk["enum"] = config.Talks
	return Tool{Name: "person", Description: "Remember, for every conversation, what the person you talk with says about themselves: \"call me Sam\", \"be shorter\", \"answer me in French\", \"forget my name\". Only when they say so in this message; it is saved at once. What fits talk goes there, not in words.",
		Schema: Object(map[string]any{
			"name":     Str("what to call them, as they wrote it"),
			"language": Str("the language to always answer them in, in English, such as Spanish"),
			"talk":     talk,
			"words":    Str("any other wish on how to talk to them, copied from their message"),
			"work":     Str("what they work on, copied from their message"),
			"forget":   map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": []string{"name", "language", "talk", "words", "work", "all"}}, "description": "what to forget"},
		}),
		Call: func(ctx context.Context, a Args) (string, error) {
			var q api.PersonReq
			var err error
			for _, f := range []struct {
				to   *string
				name string
				max  int
			}{{&q.Name, "name", 60}, {&q.Language, "language", 40}, {&q.Talk, "talk", 20}, {&q.Words, "words", 300}, {&q.Work, "work", 300}} {
				if *f.to, err = a.Line(f.name, f.max, false); err != nil {
					return "", err
				}
			}
			if l, ok := a["forget"].([]any); ok {
				for _, x := range l {
					if s, ok := x.(string); ok {
						q.Forget = append(q.Forget, s)
					}
				}
			}
			c, err := connect()
			if err != nil {
				return "", errors.New("person needs smithy daemon running (" + err.Error() + ")")
			}
			return c.Person(ctx, q)
		}}
}
