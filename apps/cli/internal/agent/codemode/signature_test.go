package codemode

import (
	"encoding/json"
	"testing"
)

func TestMisfit(t *testing.T) {
	t.Parallel()
	const s = `{"type":"object","required":["id","who"],"properties":{"id":{"type":"string"},"who":{"type":"string","default":"me"},"n":{"type":"integer"}}`
	for _, c := range []struct{ input, args, want string }{
		{s + `}`, `{"id":"1","n":2}`, ""},
		{s + `}`, `{}`, "it needs id"},
		{s + `}`, `{"id":"1","b":1,"a":1}`, "it does not take a, b"},
		{s + `,"additionalProperties":true}`, `{"id":"1","b":1}`, ""},
		{s + `,"additionalProperties":false}`, `{"b":1}`, "it needs id and it does not take b"},
		{`{"type":"object"}`, `{"b":1}`, ""},
		{``, `{"b":1}`, ""},
	} {
		var a map[string]any
		if err := json.Unmarshal([]byte(c.args), &a); err != nil {
			t.Fatal(err)
		}
		if got := Misfit(json.RawMessage(c.input), a); got != c.want {
			t.Errorf("%s in %s: %q, want %q", c.args, c.input, got, c.want)
		}
	}
}
