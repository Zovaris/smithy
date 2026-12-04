// Package mdrender renders markdown for terminal views by running the smithy-md helper, so the
// smithy binary links no markdown renderer. Callers show the plain source on any error.
package mdrender

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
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

// Palette is the harness theme smithy-md draws with: hex colours for one background. Empty
// fields keep the stock style's colour.
type Palette struct {
	Dark      bool   `json:"dark"`
	Accent    string `json:"accent,omitempty"`    // headings, emphasis
	OnAccent  string `json:"on_accent,omitempty"` // text on the accent (the h1 badge)
	Text      string `json:"text,omitempty"`
	Strong    string `json:"strong,omitempty"`
	Muted     string `json:"muted,omitempty"` // list marks, quotes
	Info      string `json:"info,omitempty"`  // links
	CodeBg    string `json:"code_bg,omitempty"`
	Rule      string `json:"rule,omitempty"`
	TableRule string `json:"table_rule,omitempty"` // table lines
}

// Render returns src rendered as ANSI text in style (dark, light or ascii) wrapped at width.
func Render(binDir, src, style string, width int) (string, error) {
	return run(binDir, src, "--style", style, "--width", strconv.Itoa(width))
}

// RenderTheme renders src in the harness palette p.
func RenderTheme(binDir, src string, p Palette, width int) (string, error) {
	j, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	style := "light"
	if p.Dark {
		style = "dark"
	}
	return run(binDir, src, "--style", style, "--width", strconv.Itoa(width), "--theme", string(j))
}

// RenderBatch renders every doc in srcs with one helper run: in p's palette when p is set,
// otherwise in style. An empty srcs runs nothing.
func RenderBatch(binDir string, srcs []string, style string, p *Palette, width int) ([]string, error) {
	if len(srcs) == 0 {
		return nil, nil
	}
	args := []string{"--style", style, "--width", strconv.Itoa(width)}
	if p != nil {
		j, err := json.Marshal(p)
		if err != nil {
			return nil, err
		}
		args = []string{"--style", map[bool]string{true: "dark", false: "light"}[p.Dark], "--width", strconv.Itoa(width), "--theme", string(j)}
	}
	in, err := json.Marshal(srcs)
	if err != nil {
		return nil, err
	}
	out, err := run(binDir, string(in), append(args, "--batch")...)
	if err != nil {
		return nil, err
	}
	var got []string
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		return nil, fmt.Errorf("mdrender: batch reply: %w", err)
	}
	if len(got) != len(srcs) {
		return nil, fmt.Errorf("mdrender: batch reply has %d docs, want %d", len(got), len(srcs))
	}
	return got, nil
}

var runs atomic.Int64

// Runs counts helper processes started, so tests can prove a view spawns none.
func Runs() int64 { return runs.Load() }

func run(binDir, src string, args ...string) (string, error) {
	bin := Find(binDir)
	if bin == "" {
		return "", errors.New("mdrender: smithy-md not found")
	}
	runs.Add(1)
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...) // #nosec G204 -- our helper, fixed flags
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
