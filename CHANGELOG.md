# Changelog

One version for the whole repo, tagged `vX.Y.Z` (semver). Every change is a fragment in `changes/`
(see `changes/README.md`) that the release compiles into the version section; nobody edits
**Unreleased** by hand. Each version opens with short,
plain notes for people (`### Highlights`, `### New`, `### Fixed`): what changed for them, in a
sentence each. The technical bullets go under `### Details`. The GitHub release shows only the
part above `### Details`. A version heading may end in a topic (`## vX.Y.Z — YYYY-MM-DD — Optimization
update`); the release is then titled `vX.Y.Z: <topic>`.

Older versions: [docs/changelogs/archive.md](docs/changelogs/archive.md).

## Unreleased

## v0.31.0 — 2026-12-10 — Orchestration update

### Highlights

- One roster lists your models with a tier and the roles each may do, so work goes to the right model on any harness.

### New

- `smithy roster` edits the roster's models, roles and limits; `smithy roster resolve <role>` shows which model a role gets and why.
- `smithy route --role <role>` prints the role, the minimum tier and the roster model it resolves to.
- Agents can spawn child agents by role or model, wait for their short result, cancel them and answer their questions: `smithy spawn`, `await`, `get`, `cancel`, `answer`, with the same MCP tools.
- `session.max` (default 20, 20 to 100) sets how many sessions work at once, from web and TUI
  settings. A start or message over it waits in a first-in first-out queue instead of failing;
  `GET /v1/state` reports `sessions: {live, max, queued}`.
- The Agents panel (web and desktop) and the TUI side list show the whole agent tree to any depth, group siblings with the same role and model into a collapsible row with progress, show each finished child's result line, and a child page has a breadcrumb back to its root; the panel shows `N/max` against `session.max`.
- One Roster screen on the web (Settings → Roster) edits the models, their tiers, roles and fallbacks, the roles and what each may spawn, the spawn limits and the custom providers.
- Agents can read and change smithy settings through the MCP tools `config_get` and `config_set`, with the same checks as the settings page.
- `smithy guide delegate` and `smithy guide settings` print the delegation and settings guides that match the installed binary.
- Images in chat. The web shows the images you attached and the ones the agent wrote or named as
  thumbnails in the conversation (up to 320px, loaded when scrolled into view); a click opens a
  lightbox where Esc closes and the arrow keys step through them. Pasting or dropping an image now
  works on a picked server too: it uploads into the session's folder through
  `POST /v1/sessions/{id}/images`, and `GET /v1/sessions/{id}/image` serves only images under the
  session's folders and the paste folder (never from a session started in the home folder or
  the root), with the daemon token. A session keeps at most 256 MiB of uploaded images.
- The TUI shows each image as a chip, `image name.png 1024x768`. Pointing at it or selecting its
  message opens a preview: kitty graphics in kitty and Ghostty, iTerm2 inline images in iTerm2 and
  WezTerm, truecolor half blocks elsewhere and inside tmux or screen. `ui.images inline` draws the
  pictures in the transcript instead; terminals narrower than 48 columns get the chip alone.
- Spawn depth is set from Settings → Roster, `smithy roster limits max_depth=N` or `PUT /v1/roster`, and only takes 1 to 5 (default 3, was 1 to 10); every entry point refuses a value outside it with the range.
- `install.sh` asks what to install: the CLI, the skills (they need the CLI), the desktop app, or all (the default) (`--desktop`, `--no-desktop`, `--no-cli` for the app only); it checks the installer against the release's new `desktop-checksums.txt` and its build attestation, and clears the macOS quarantine flag.
- `smt` is installed as a short name for `smithy`; `smithy uninstall` removes it and the desktop AppImage link.
- Download buttons for the desktop app in the README, and the Homebrew formula `smithy-cli` and cask `smithy-desktop` in `sthbryan/tap`.
- The web side panel's Session block shows the cache hit rate and how long the cache stays warm, and the TUI context block shows the cache time left.
- The TUI shows a live tok/s next to the working mark, and the last turn's and the session's average rate in the sidebar's work block.
- The API loop has a `forget_results` tool that drops old tool results by range (restored if the provider rejects the shorter history), optional compaction near the context window and on overflow errors, and a wall-clock cap (`MaxElapsed`) beside `MaxTurns`.
- `smithy bench` gains three long tasks: a multi-file rename, an evaluator split and a three-cause ledger bug.
- Qwen Code (`qwen`, ACP and `-p`) and FreeHand (`freehand`, ACP and `-p`) are supported harnesses. FreeHand has no sandbox or approvals, so it refuses read-only runs.
- A third rung for terminal-only harnesses: `AGENT_PROTOCOL=pty` runs the CLI in a pseudo-terminal and reports working, waiting and done to the daemon at `POST /v1/hooks/<task>` with a token that belongs to that one task and dies when the task is done.
- Roster tier `top` above strong, for decisions only: `decide` and `smithy consult` resolve at top, else strong (logged); no other role ever picks a top model. Old `judge` and `roles.decisions` migrate to top, onboarding asks for a top model, and the web tier picker offers it.

### Fixed

- The desktop release build ran the web build from the old `web/` folder; it now uses `apps/web`.
- The bundled `rg` on macOS no longer needs Homebrew's `pcre2`: ripgrep 16.0.0 (14.1.1's macOS builds linked `/opt/homebrew/opt/pcre2`), and the release build refuses an `rg` that links a Homebrew library.
- New sessions have one default: `roles.main`'s primary. Picking an agent or model (ctrl+l, the
  model chip, `/agent`, `/model`, the settings) moves it and `session.agent`/`session.model` together,
  so the welcome note, the composer chip, `/v1/setup`, the web and the session that starts agree.
  A config where the two disagree (set before v0.31) is repaired once when the daemon starts, with
  the later pick winning, and the move is logged.
- Each agent remembers its last model (`session.models.<agent>`): switching back to an agent brings
  its model back, an agent never picked starts on its own default, and no model from one provider
  shows next to another agent. A session that names its own agent no longer changes the default;
  resumed sessions keep their own model.
- Chat turns no longer show up as child sessions named turn-N.prompt.md; the daemon archives the ones older builds stored.
- The running mark is a calm ember pulse in the TUI and the web instead of a slash spinner and a blink.
- The TUI splash draws the anvil and billet solid in every frame, with no dither inside the mark.
- Images pasted in the TUI are saved by the daemon (the same store the web uses), so the web and a remote server show them instead of "image not available".
- The TUI image preview fits the whole picture inside its popover, and kitty-protocol pictures are deleted when the popover closes, moves, or the terminal resizes; WezTerm now uses the kitty protocol (`SMITHY_IMAGES=iterm` or `kitty` forces one), and iTerm2 pictures clear the screen before the next draw so no fragments stay.
- Switching the default agent or model now applies to the next new session when `roles.main` is set: the pick becomes its primary (fallbacks kept), and the welcome panel, footer and composer chips show the same model.
- The TUI image preview's frame now hugs the picture in WezTerm, iTerm2, kitty and Ghostty: no
  empty bands beside the image, the title sits inside the frame, and no chat text shows through or
  beside the box.
- Every session model change leaves a line in the chat (`model: old → new for the next turns`), so no switch is silent, whichever client made it.
- opencode's "Model unavailable" turn error now says why (`opencode run --standalone` checks its own catalog, which can miss a model `opencode models` lists) and what to do: retry, or `/model` to pick another.
- The TUI sessions list (ctrl+n/p) sorts by last activity, most recent first; a just-created session is at the top, and a child follows its parent.
- The splash anvil follows the brand mark's outline: the horn's slope steps by quarter blocks, the billet settles in solid ember and holds for the last third of the animation, and the name is plain bold `smithy`.
- A client reports itself connected to the live channel only after the daemon confirms the subscription, so a notice published in between is no longer lost.
- A spawned task proves who it is with a token its runner issues; a process inside a task without it is refused instead of becoming a root, and cancel, answer, get, await and ask-parent reach only the caller's own subtree.
- Agents can no longer change `session.max`, `auto.max_per_day`, `auto.merge` or notification targets through `config_set`.
- Spawned tasks walk their model's fallback chain inside the same task on a usage limit, quota or auth error, and record each try in the task's attempts.
- Concurrent spawns no longer launch a task twice or run more than `roster.limits.max_running`; dead runners free their slot without an await; a spawn under a finished parent is rejected.
- Spawned tasks show live in the web UI, keep working across a daemon restart while their runner runs, and end as done, failed or cancelled; their sessions are titled by the brief.
- PTY turns get their status hook token from the daemon; hooks only write status for known sessions.
- Two forgets in one reply both revert when the provider rejects the history.
- A roster migration that fails says so instead of silently doing nothing; duplicate chain entries no longer break it.
- `smithy roster resolve <unknown role>` is a usage error (exit 2), `smithy onboard --detect` prints readable tiers and says when there is nothing to propose, and the Roster screen header says changes keep on Save roster.

### Details

- CI: `go mod download` retries up to three times, so a dropped module proxy stream no longer fails a job.
- `roster` in config.json (`{limits, models[{id, tier, roles, fallback}], roles}`) is validated by `smithy config set roster` and `smithy roster`: unknown tiers, unknown fields and ids that are not `<harness>:<provider>/<model>[#effort]` are refused; it is read from the user's settings only (TK-195).
- Built-in roles orchestrate, plan, build, test, review, explore, docs, decide and watch exist without config; custom roles can be added and removed, built-ins only edited.
- The first load migrates `models.<harness>.<tier>` and `roles.*` into a roster once (tier from `models.*`, roles from `roles.*`); after that the old keys are reported as deprecated.
- `smithy agent --role <role>` and `--model <tier>` resolve through the roster (cheapest tier first, then roster order), log the pick (`roster_resolve` event), walk the entry's `fallback` on a usage limit, quota or auth error and record every try (`attempt` event). With no match they ask once, or with nobody to ask use the session model and log it.
- The `judge` tier is retired: `smithy consult` resolves the `decide` role, else the first strong model. Warden batch items carry a `role` (task `Role:` header, default build), auto task files write `Role: build`, and `warden doctor` checks the roster instead of `models.*`.
- TK-196: tasks persist in the new SQLite table `agent_tasks` (submitted, working, input_required, completed, failed, cancelled, rejected; terminal states never change) and run as detached `smithy spawn-run <id>` processes, so they outlive the spawning command and the daemon.
- The CLI commands and MCP tools come from one command table (`internal/surface/mcp/commands.go`); the API loop gets the same tools.
- A spawn outside the parent role's `spawn` list or deeper than `roster.limits.max_depth` is stored as rejected with the reason; spawns over `max_running` wait as submitted, FIFO; cancel cascades to the subtree.
- Children are asked for a `done:` result in `$SMITHY_RESULT_FILE`; when it is missing or malformed the runner builds one from the exit code, git state and last message, with no retry.
- Spawned children get no ask-the-user tool; `ask_parent` (`smithy ask-parent`) puts the task in input_required for the parent to answer.
- Headless `smithy agent` runs (spawned tasks and warden workers) emit `session_started{parent, role, model}` and a closing `session_status`; a new `time` tool returns the local time and time zone.
- `auto.max_per_day` defaults to 50; new values are 0 (no daily limit) or 50 to 200, and a value
  saved before stays as saved.
- The daemon raises its open-file soft limit to 4096 (capped at the hard limit) at start, and
  gathers `session_text` chunks for 40 ms into one event, so 100 live sessions do not write and
  wake every socket once per chunk.
- TK-199: the tree, grouping, breadcrumb and result-line logic is `apps/web/src/lib/agenttree.ts` (web) and `chat_tree.go` (TUI), both unit tested; the result line is the first `summary:` of the child's standard result, else its `done:` state with the verdict, else the last line of its last answer.
- The run timeline of a parent shows each child's result line under its row.
- TK-200: `GET`/`PUT /v1/roster` read the roster (built-in roles filled in, migration notes) and save it whole through `roster.Save`; `roster` is owner-only, so a paired device gets 403.
- `config.OwnerOnly` (moved from the daemon's `ownerSetting`) is the one owner-only guard for the settings API and `config_set`; `config_set` also refuses secrets and runs `config.Apply`'s validation. Autonomous and launched workers (a warden card, `SMITHY_WARDEN_ITEM`, `--profile auto`, `--bg`: `SMITHY_MCP_WORKER`) get no writes; `--readonly` keeps `config_get`.
- The web's Model roles screen (`roles.*` chains) and the Providers block in Agents are replaced by `screens/roster.tsx`; `lib/roles.ts` holds the roster form helpers.
- TK-201: use-smithy swaps its Model tiers paragraph for a Roster paragraph and points to the new `references/DELEGATE.md` (MCP or CLI, verbs, wait rule, brief template, result shape, ownership) and `references/SETTINGS.md`; it checks vague or multi-goal prompts before routing.
- smelt speeds pick roles and tier floors, not models; `fast` adds a lite check (one cheap `review` agent on the Spec-check). tend waits on the `watch` role, command first; warden's models guide resolves by role.
- The guide copies live in `apps/cli/cmd/smithy/guide/`; a test fails when they drift from the use-smithy references.
- `smithy onboard` and the MCP prompt `onboard` detect the harnesses and models on the machine, ask which to use, propose a roster (the classic preset for one harness) and save on your yes; running it again shows a diff and keeps entries you edited. Only a person at a terminal starts it.
- After 3 successful runs of a model for a role outside the roster, smithy suggests adding it once (`smithy roster suggest [accept|decline <id> <role>]`); a declined pair is never suggested again.
- The smithy mark is now the anvil: a horned anvil in flat steel with a hot ember billet on its
  face. It replaces the spark grid and the flame in the web app (favicon, header mark, PWA icons),
  the TUI splash and welcome, the desktop app icons and the README banner. The TUI splash is calmer:
  the anvil rises out of the dither field and the billet glows ember last, with no embers thrown.
- Brand assets (banner, social preview, source SVGs on the 24 and 16 grids) live in `docs/brand/`.
- The `apps` workflow caches Rust builds per target (warmed on `main`), runs the shell tests
  only in the pull request check, allows 45 minutes per build and accepts `desktop-vX.Y.Z` tags that
  rebuild the desktop alone and upload to the existing `vX.Y.Z` release.
- Desktop installers build only for a release (`v*` after the CLI release, or `desktop-v*`); no warm builds on
  `main`. Pushes that merge a pull request run no tests; merging a `release/*` branch into `main` runs nothing.
- The desktop pull request job in `apps.yml` is now `desktop`, so it can no longer satisfy the required `check` gate of `check.yml`.
- CI routing moves from `tools/scripts/ci-scope.sh` to `.github/ci-paths.yml`, read by a pinned `dorny/paths-filter` in the `scope` job (tested by `tests/ci/run.sh`); a new `skills` job runs the skill lint and per-skill tests, so a skills-only pull request skips the Go job, and the changelog check moves to `scope`.
- Dependencies bumped to their latest releases: Go modules (toolchain 1.27.5), vite 8.4.2, oxlint 1.97.0, preact 11.3.0, serde 1.0.230, serde_json 1.0.157. wazero stays on 1.11.0 (1.12.0 breaks code mode) and gvisor on its current snapshot (the newest does not build with tailscale 1.106.4).
- README and docs now describe v0.31: the roster, roles and the top tier, the spawn/await/get/cancel task tree, `max_depth`, `session.max` and `auto.max_per_day` (including 0), the harness ladder with Qwen Code and FreeHand, deep agent trees, the Roster screen, `smithy onboard` and `smithy guide`, and the API loop's `forget_results`, compaction and time cap.
- `docs/model-roles.md` is now `docs/roster.md`; the judge tier and the `models.*` and `roles.*` keys are listed as deprecated.
- ADR 0025 records the v0.31 roster, roles, spawn lifecycle and harness ladder, superseding the tier part of ADR 0006 and the role chains of ADR 0019; USD budgets are listed as roadmap.
- `docs/design/bot-channels.md` documents the bot-era channel, message and policy schema as design only.
- The Go binary moved to `apps/cli` (`cmd/`, `internal/`); `internal/` is grouped by domain: `surface`, `agent`,
  `work`, `net`, `vcs`, `data`, `install`, `x`. `go.mod` stays at the root; package names are unchanged.
- The web control size check moved to `apps/web/scripts/sizes.sh`; `apps/web` keeps only `package-lock.json`
  (npm, as CI and Dependabot use); CONTRIBUTING.md opens with a map of the folders.
- `smithy agent` announces a session only for a tasktree task, a warden worker or a headless run outside a daemon chat (`SMITHY_EVENTS=off` with no announce id, task or worker is a chat turn). On start the daemon archives sessions titled `turn-<n>.prompt.md` whose parent is a stored session.
- The ember pulse is `·•●•` (ASCII `.oOo`) at a third of the frame rate, held at `●` under reduced motion; the web mark animates opacity and scale only (`ember-pulse`, 1.6s ease-in-out) and stands still under `prefers-reduced-motion`.
- The live rate uses the output tokens the harness reports in the turn; without them it estimates from streamed text at four characters per token and prefixes `~`. It counts whole seconds, so it moves once a second.
- Repo layout: `web/` moved to `apps/web`, `apps/shell` to `apps/desktop`, `scripts/` to `tools/scripts`,
  `shared/` to `tools/launcher`, `demo/` to `tools/demo`, `changelogs/` to `docs/changelogs`. `skills/`, `install.sh`
  and `uninstall.sh` stay at the root (public URLs). CI path routing now runs the web job for `apps/web` changes.
- The TUI splash and welcome drop the pixel anvil for a text wordmark: "smithy" in half-block
  steel with one ember spark on the i, over the drifting field on a dark terminal. Under 60
  columns it is plain bold "smithy".
- `/chill` in the TUI and the web: while a turn runs, a calm full-screen forge, dark in either
  theme: drifting embers, a big clock, the status line low left (verb, elapsed, tokens, tok/s,
  sessions running), finished sessions as toasts top right (at most three, fading), the ask panel
  low on the screen and "Esc to leave". `↑` opens the composer. The web loads it as its own chunk.
- An ask or decision shown outside its own session (Home, another session, `/chill`, the lists)
  names that session (title, project, short id) and links to it; `ctrl+g` jumps there in the TUI.
- Asks take an optional markdown `preview` per option (code, diffs and images; 8 KB each) and a
  `topic`. The web panel shows the focused option's preview in a peek beside it; the TUI marks such
  options `◇ preview` and opens the preview above the card on hover or while the cursor rests there.
- Asks take `questions`: up to four steps, each with its own options, previews and free answer.
  You step through them, `esc` skips one, and the agent gets every answer at once.
- The web shows an ask or decision as a slim panel on the composer's top edge: the question, Skip
  (Esc), 32px option rows with a number badge and the description on the right, and "Other…",
  which turns the composer into the free answer. A single choice answers at once; 1-9, ↑↓, Enter
  and Esc work. An option's preview opens as a peek beside it. Answered questions stay as one
  "✓ question · answer" line.
- The TUI chat uses the full width less one column on each side.
- Web: the working line shows the live rate ("tempering · 38 tok/s", "~" when estimated from the text), a finished turn's meta line shows "N tok/s avg", and the Session block gets a Speed row ("38 tok/s last · 35 avg").
- /chill on the web goes full screen with F or the corner button, hides the pointer after 3 seconds at rest, and lists its keys bottom right; the TUI lists "↑ reply · esc leave".
- The TUI asks a graphics terminal for its cell size (CSI 16 t) and sizes the popover from the
  image's pixels and that cell shape (2:1 until it answers), then draws the picture into exactly
  that many cells (iTerm2 `width`/`height` in cells, kitty `c`/`r`) after painting every cell of
  the box with the frame background. The box starts one column before the chat text.
- The agent catalog records each harness's rung (acp, headless or pty) and only the fields that differ: ACP command, headless argv, JSON flag, resume flag and hook installer.
- The working row rotates a loader per turn (TUI: Anvil Strike, Heat Shimmer,
  Spark Trail, Cylon Forge, Ember Wave, Star Bloom, Braille Orbit; web: the same
  without Anvil Strike) and says a forge verb such as "tempering" instead of
  "working". The ember pulse is gone; reduced motion holds a still glyph.
- The splash anvil is redrawn wider than tall with a short thick waist and the
  billet resting on its face; the name under it is plain bold "s m i t h y".
- WezTerm image previews use the iTerm2 protocol by default (its kitty graphics
  are off unless enabled); `SMITHY_IMAGES=kitty` still forces kitty.
- Verify release commits against the check workflow and fall back to the
  release PR when the merge commit only ran the cache warm-up.

## v0.30.2 — 2026-12-08 — Faster CI and desktop releases

### Highlights

- smithy is now licensed under Apache-2.0 (was MIT), and the smithy name and logo are covered by a
  trademark policy.

### Fixed

- File previews avoid running secret-detection patterns on text that cannot
  match them, keeping scans of ordinary source files responsive.
- Desktop installers are published for macOS Apple Silicon, Linux x64 and Windows x64.
  The macOS Intel CLI remains available.

### Details

- `LICENSE` is Apache-2.0; release archives and the desktop app ship it. New `TRADEMARKS.md` and
  `SECURITY.md`; README links both. Releases up to v0.30.1 stay MIT (TK-187).
- `TestFileOpensAWindow`: its 500ms limit is ten times wider under `-race`, which slows the handler about 9x against a plain read (failed at 542ms on CI).
- CI selects Go, web, skill integration and launcher checks by changed path.
  Pushes to main warm the Go cache with race coverage and the embedded web build;
  pull requests and releases reuse the compiled dependencies.
- Desktop builds start after the CLI release and share the Rust cache across tags.
  Cold packaging can run for up to 30 minutes.
