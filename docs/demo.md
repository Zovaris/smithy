# Demo

One flow, recorded on the real binary: open smithy, first-run detection, start a session, send a
message, see the tool calls, answer the decision, then the web at phone width. `tools/demo/run.sh`
records it on a throwaway `SMITHY_HOME` with `smithy daemon --demo`, whose sessions run a scripted
agent (a read, an edit, a test run, one decision), so it needs no agent CLI, key or network.

The `demo` workflow (run by hand from the Actions tab) records it again and keeps
the result as the `demo` artifact: the TUI tape (`tui.gif`) and screenshots of each step, the first-run screens included.

## TUI

`tools/demo/tui.tape` (VHS) types `smithy`, picks the default agent on the first-run screen, sends a
message and answers the decision with its key.

| Tool calls, decision waiting | Answered |
|---|---|
| ![](demo/tui-tools.png) | ![](demo/tui-answered.png) |

## Web

`apps/web/scripts/demo-shots.mjs` (Playwright) opens `smithy web`'s URL: first run opens Settings to
pick the default agent, then a new session is started from the page, its decision answered, and
the same session shown at 390 px.

| Session, decision waiting | Answered | Phone, 390 px |
|---|---|---|
| ![](demo/web-session-1440.png) | ![](demo/web-answered-1440.png) | ![](demo/web-phone-390.png) |

## Record it yourself

Needs the build toolchain (Go, Node), [vhs](https://github.com/charmbracelet/vhs) and a
Chromium: `npx playwright install chromium` in `apps/web/`, or point `DEMO_CHROME` at an installed one.

```bash
(cd apps/web && npm ci && npm run build) && tools/demo/run.sh
```

Output lands in `tools/demo/out/` (ignored by git). On a laptop the first-run screens also list any agent
CLI found in `/opt/homebrew/bin` or `/usr/local/bin`; CI shows only the demo's stand-in `claude`.
