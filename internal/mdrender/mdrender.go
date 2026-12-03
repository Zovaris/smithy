// Package mdrender renders markdown for terminal views by running the smithy-md helper, so the
// smithy binary links no markdown renderer. Callers show the plain source on any error.
package mdrender

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Name is the helper's file name on this OS.
var Name = "smithy-md" + map[bool]string{true: ".exe"}[runtime.GOOS == "windows"]

// Timeout caps one render; MaxOutput caps the bytes read back.
var (
	Timeout   = 5 * time.Second
	MaxOutput = 8 << 20
)

// Find returns the helper to run: $SMITHY_MD ("off" disables it), smithy-md next to the smithy
// binary in binDir, or smithy-md on PATH; "" when there is none.
func Find(binDir string) string {
	switch env := os.Getenv("SMITHY_MD"); env {
	case "off":
		return ""
	case "":
	default:
		return env
	}
	if binDir != "" {
		p := filepath.Join(binDir, Name)
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			return p
		}
	}
	p, _ := exec.LookPath(Name)
	return p
}

// BinDir is the folder of the running smithy binary, symlinks resolved.
func BinDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return filepath.Dir(exe)
}

// Render returns src rendered as ANSI text in style (dark, light or ascii) wrapped at width.
func Render(binDir, src, style string, width int) (string, error) {
	bin := Find(binDir)
	if bin == "" {
		return "", errors.New("mdrender: smithy-md not found")
	}
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--style", style, "--width", strconv.Itoa(width)) // #nosec G204 -- our helper, fixed args
	cmd.Stdin = strings.NewReader(src)
	out, errb := &capped{max: MaxOutput}, &capped{max: 4096}
	cmd.Stdout, cmd.Stderr = out, errb
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	switch {
	case out.over:
		return "", errors.New("mdrender: output too large")
	case ctx.Err() != nil:
		return "", fmt.Errorf("mdrender: timed out after %v", Timeout)
	case err != nil:
		return "", fmt.Errorf("mdrender: %w: %s", err, strings.TrimSpace(errb.b.String()))
	}
	return out.b.String(), nil
}

// capped keeps up to max bytes and fails any write past it, which stops the helper.
type capped struct {
	b    bytes.Buffer
	max  int
	over bool
}

func (c *capped) Write(p []byte) (int, error) {
	if c.b.Len()+len(p) > c.max {
		c.over = true
		return 0, errors.New("output too large")
	}
	return c.b.Write(p)
}
