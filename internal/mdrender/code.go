package mdrender

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Span is one run of a highlighted line: Class is k (keyword), s (string), c (comment), n
// (number), f (function), t (type or builtin) or "" (plain); callers color it with their theme.
type Span [2]string

// ErrNoLexer is Highlight's error when no lexer knows the file's language.
var ErrNoLexer = errors.New("mdrender: unknown language")

// Highlight returns src split into lines of classed spans for the language name's extension
// implies, by running smithy-md --code. Callers show plain text on any error.
func Highlight(binDir, name, src string) ([][]Span, error) {
	bin := Find(binDir)
	if bin == "" {
		return nil, errors.New("mdrender: smithy-md not found")
	}
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--code", filepath.Base(name)) // #nosec G204 -- our helper, the base name is an argument, never a shell word
	cmd.Stdin = strings.NewReader(src)
	out, errb := &capped{max: MaxOutput}, &capped{max: 4096}
	cmd.Stdout, cmd.Stderr = out, errb
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case out.over:
		return nil, errors.New("mdrender: output too large")
	case ctx.Err() != nil:
		return nil, fmt.Errorf("mdrender: timed out after %v", Timeout)
	case errors.As(err, &exit) && exit.ExitCode() == 3:
		return nil, ErrNoLexer
	case err != nil:
		return nil, fmt.Errorf("mdrender: %w: %s", err, strings.TrimSpace(errb.b.String()))
	}
	var lines [][]Span
	if err := json.Unmarshal(out.b.Bytes(), &lines); err != nil {
		return nil, fmt.Errorf("mdrender: %w", err)
	}
	return lines, nil
}
