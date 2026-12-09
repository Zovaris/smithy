### New

- The web side panel's Session block shows the cache hit rate and how long the cache stays warm, and the TUI context block shows the cache time left.
- The TUI shows a live tok/s next to the working mark, and the last turn's and the session's average rate in the sidebar's work block.

### Fixed

- Chat turns no longer show up as child sessions named turn-N.prompt.md; the daemon archives the ones older builds stored.
- The running mark is a calm ember pulse in the TUI and the web instead of a slash spinner and a blink.
- The TUI splash draws the anvil and billet solid in every frame, with no dither inside the mark.

### Details

- `smithy agent` announces a session only for a tasktree task, a warden worker or a headless run outside a daemon chat (`SMITHY_EVENTS=off` with no announce id, task or worker is a chat turn). On start the daemon archives sessions titled `turn-<n>.prompt.md` whose parent is a stored session.
- The ember pulse is `·•●•` (ASCII `.oOo`) at a third of the frame rate, held at `●` under reduced motion; the web mark animates opacity and scale only (`ember-pulse`, 1.6s ease-in-out) and stands still under `prefers-reduced-motion`.
- The live rate uses the output tokens the harness reports in the turn; without them it estimates from streamed text at four characters per token and prefixes `~`. It counts whole seconds, so it moves once a second.
