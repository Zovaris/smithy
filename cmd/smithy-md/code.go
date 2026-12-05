package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// span is one run of a line: a class (k keyword, s string, c comment, n number, f function,
// t type or builtin, "" plain) and its text. Callers color the classes with their own theme.
type span [2]string

// highlight splits src into lines of classed spans for the language the file name implies;
// ok is false when no lexer knows it (callers then show plain text).
func highlight(name, src string) (lines [][]span, ok bool) {
	lx := lexers.Match(name)
	if lx == nil {
		return nil, false
	}
	it, err := chroma.Coalesce(lx).Tokenise(nil, src)
	if err != nil {
		return nil, false
	}
	cur := []span{}
	for tok := it(); tok != chroma.EOF; tok = it() {
		c := class(tok.Type)
		for i, p := range strings.Split(tok.Value, "\n") {
			if i > 0 {
				lines = append(lines, cur)
				cur = []span{}
			}
			if p == "" {
				continue
			}
			if n := len(cur); n > 0 && cur[n-1][0] == c {
				cur[n-1][1] += p
			} else {
				cur = append(cur, span{c, p})
			}
		}
	}
	if len(cur) > 0 || !strings.HasSuffix(src, "\n") {
		lines = append(lines, cur)
	}
	return lines, true
}

func class(t chroma.TokenType) string {
	switch {
	case t.InCategory(chroma.Comment):
		return "c"
	case t == chroma.KeywordType, t == chroma.NameClass, t == chroma.NameBuiltin, t == chroma.NameBuiltinPseudo:
		return "t"
	case t.InCategory(chroma.Keyword):
		return "k"
	case t.InSubCategory(chroma.LiteralString):
		return "s"
	case t.InSubCategory(chroma.LiteralNumber):
		return "n"
	case t == chroma.NameFunction, t == chroma.NameFunctionMagic:
		return "f"
	}
	return ""
}

// runCode is --code NAME: stdin highlighted as a JSON array of lines of spans; exit 3 when no
// lexer knows the language.
func runCode(name string, src []byte, out, errw io.Writer) int {
	lines, ok := highlight(name, string(src))
	if !ok {
		fmt.Fprintf(errw, "smithy-md: no lexer for %q\n", name)
		return 3
	}
	if err := json.NewEncoder(out).Encode(lines); err != nil {
		return 1
	}
	return 0
}
