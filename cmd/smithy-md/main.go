// Command smithy-md renders markdown from stdin as terminal text with glamour. It ships next to
// smithy so the main binary links no markdown renderer (glamour's text/template use keeps every
// exported method alive and grows smithy by tens of MB); internal/mdrender runs it.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"charm.land/glamour/v2"
)

const maxInput = 8 << 20

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, in io.Reader, out, errw io.Writer) int {
	fs := flag.NewFlagSet("smithy-md", flag.ContinueOnError)
	fs.SetOutput(errw)
	style := fs.String("style", "dark", "dark, light or ascii")
	width := fs.Int("width", 80, "word wrap column")
	code := fs.String("code", "", "highlight stdin as source file NAME: JSON lines of classed spans")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *code != "" {
		src, err := io.ReadAll(io.LimitReader(in, maxInput+1))
		if err != nil || len(src) > maxInput {
			fmt.Fprintln(errw, "smithy-md: can't read stdin (or it is over 8 MB)")
			return 1
		}
		return runCode(*code, src, out, errw)
	}
	switch *style {
	case "dark", "light", "ascii":
	default:
		fmt.Fprintf(errw, "smithy-md: unknown style %q (dark, light or ascii)\n", *style)
		return 2
	}
	if *width < 1 {
		fmt.Fprintln(errw, "smithy-md: --width must be positive")
		return 2
	}
	src, err := io.ReadAll(io.LimitReader(in, maxInput+1))
	if err != nil || len(src) > maxInput {
		fmt.Fprintln(errw, "smithy-md: can't read stdin (or it is over 8 MB)")
		return 1
	}
	r, err := glamour.NewTermRenderer(glamour.WithStandardStyle(*style), glamour.WithWordWrap(*width))
	if err != nil {
		fmt.Fprintln(errw, "smithy-md:", err)
		return 1
	}
	s, err := r.Render(string(src))
	if err != nil {
		fmt.Fprintln(errw, "smithy-md:", err)
		return 1
	}
	_, _ = io.WriteString(out, s)
	return 0
}
