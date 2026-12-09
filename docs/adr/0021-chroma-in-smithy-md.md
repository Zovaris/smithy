# 0021 · Chroma highlights code in smithy-md

- Status: accepted
- Date: 2026-12-03

## Context and Problem Statement

The file explorer (TK-146) shows a session's files with syntax highlighting in the TUI and the
web. A highlighter in Go means Chroma, already an indirect dependency through glamour. Linking it
into `apps/cli/cmd/smithy` would grow the main binary with every lexer; a JavaScript highlighter would grow
the web bundle.

## Decision Outcome

Chroma becomes a direct dependency of `apps/cli/cmd/smithy-md` only, behind a new `--code NAME` mode:
stdin in, a JSON array of lines of classed spans out (`k` keyword, `s` string, `c` comment, `n`
number, `f` function, `t` type, `""` plain), exit 3 for an unknown language.
`apps/cli/internal/surface/mdrender.Highlight` runs it with the same timeout and output cap as `Render`. The
daemon highlights the requested window and sends the spans; the TUI and the web color the
classes with the harness theme, so no theme lives in the helper and the web ships no
highlighter. Any error shows plain text.

## Consequences

- Good: `apps/cli/cmd/smithy` links no Chroma (its size is unchanged); smithy-md grows by about 16 KB
  because glamour already linked Chroma; one highlighter for both UIs.
- Bad: a window is highlighted on its own, so a block comment or string opened above the window
  can be colored wrong at its top; a helper process per window.
