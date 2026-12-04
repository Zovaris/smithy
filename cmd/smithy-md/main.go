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
	"charm.land/glamour/v2/ansi"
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
	theme := fs.String("theme", "", `harness palette as JSON ({"dark":true,"accent":"#F2762E",...}); recolours the dark or light style`)
	if err := fs.Parse(args); err != nil {
		return 2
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
	var sc ansi.StyleConfig
	if *theme != "" {
		var err error
		if sc, err = themed(*theme); err != nil {
			fmt.Fprintln(errw, "smithy-md: bad --theme:", err)
			return 2
		}
	}
	src, err := io.ReadAll(io.LimitReader(in, maxInput+1))
	if err != nil || len(src) > maxInput {
		fmt.Fprintln(errw, "smithy-md: can't read stdin (or it is over 8 MB)")
		return 1
	}
	opts := []glamour.TermRendererOption{glamour.WithStandardStyle(*style), glamour.WithWordWrap(*width)}
	if *theme != "" && *style != "ascii" {
		opts = append(opts, glamour.WithStyles(sc), glamour.WithChromaFormatter("terminal16m"))
	}
	r, err := glamour.NewTermRenderer(opts...)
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
