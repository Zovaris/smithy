# Changelog archive

Older versions, newest first. The current ones are in [CHANGELOG.md](../CHANGELOG.md).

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

## v0.30.1 — 2026-12-08 — desktop

### Fixed

- Desktop app builds on Windows again: the web build scripts turned their own path into `D:\D:\...` there.

### Details

- Tests: a failing `go test` in `tests/run.sh` prints its first run instead of rerunning; the `internal/auto` test home names any file left behind when it cannot be removed.

## v0.30.0 — 2026-12-08 — desktop

### Highlights

- Web audit fixes: status words, counts and diff numbers use text-grade green, amber and red that clear 4.5:1 in every theme (the contrast test now holds them to it); a disabled primary button is a plain raised button with readable text; the `/context` top row is no longer a block of accent; key hints in a primary button are full strength. Bench and Automations use the same page head as the other pages, Memory has one project filter, the Board has one project control, flat columns and cards that name the PR (`PR #40`) instead of a path, and Settings rows put the label first, say what a switch does in one sentence and show the key only when you search. Group labels are sentence case, the primary hover glow and the composer and decision card shadows are gone.
- Desktop app: the new-session screen draws a public-domain painting (one of 14) as coloured stipple dots behind the composer. Settings > Appearance sets it to Random, one fixed painting or Off, with a visibility slider (`ui.home_art`, `ui.home_art_vis`); a browser never loads it. New session is one panel in the middle of the view: the composer asks the question and holds the project (a folder and its name), agent and model pickers in its own row, with the starters as quiet rows under it; on send the panel travels to the composer's place at the foot of the session and the side panel slides in after it. The sidebar shows the project the composer has picked. The sidebar stays from 760px wide. The smithy mark is a spark grid (app icon, tray, favicon, web). The compact sidebar shows the project beside its title, and says so when it cannot reach the server instead of shimmering forever. Opening Settings > Servers from the sidebar's server switch no longer flashes an empty sidebar and page: it opens once its code and data are in. Settings > Servers is a wider, flat page: the servers as rows, then a full-width Add a server field.
- Web polish: the sidebar's current page sits on one neutral pill that slides between pages (no accent edge), in the app sidebar and in Settings. Page headers put the title, a quiet project select and a reload icon on one row. Projects is a compact list (switch and remove on hover, remove asks first). Memory and answered Decisions are flat rows with hover icon actions. Empty states sit on the page instead of in a box. New session puts one row of pickers (project, agent, model and effort) under the composer.
- The model picker is a popover on the composer's agent chip and on New session: search, models grouped by provider, a check on the current one, effort as a small row; a pick applies at once. The `/` menu is a compact popover with Skills and Commands headings and each skill's own description.
- Each answer has a row of quiet icons (copy, pin, read aloud) and its agent, model, duration, tok/s and time. Settings > Appearance shows the themes as preview tiles; a theme the daemon rejects goes back with one message. Toasts appear bottom-left of the main column, three at most, a repeat counted on the one showing. A session you are looking at no longer toasts or notifies when it finishes or needs you; the inbox keeps it as read.
- The header of the session pane keeps the status right after the title, its buttons are one quiet 32px group, and the side panel has one 16px inset with tend as a compact "Tend · Off" row.
- The header's auto and tend button is a small pill that names the one state ("Manual", "Auto", "Watch", "Auto · Fix") and opens a menu like Claude's: a switch to start sessions on their own, then Off, Watch or Fix for your PRs, each with a one-line description.
- The sidebar reads like Claude's: New session, Pick a project and your four main pages as plain rows, the rest under More (with the command palette), and Settings as a gear in the footer. It opens on the server you are on and a Search row (⌘K). Stats has a large title with its scope and Reload on the right, and its counts as one row of big numbers. Settings opens with its own sidebar: Back, the filter, its sections and the version.
- Settings is calmer: a dot marks a changed value and a reset icon appears on hover, Doctor lists problems first as status rows with passed checks folded, the Harnesses table has room and status badges, and model chains are neutral chips. Settings, Stats, New session and the context panel drop their nested boxes for flat sections.
- Desktop app on macOS: a 48px title strip holds the window buttons, so the logo, the sidebar toggle and the rail never crowd them; it goes away in full screen.
- Two new themes, flexoki (ink on paper, orange accent) and tinta (sand graphite, Prussian-blue ink), each in light and dark, for the web and the TUI: pick them in Settings > Appearance or with `/theme`.
- A softer look across the web and the desktop app: controls, cards, panels, the composer, menus and badges have rounded corners (6px, 10px for panels).
- The sidebar groups your sessions by project under each server, one line per session with its status and age; fold a project you are not working in. The context panel on the right sits on the sidebar's surface.
- The session header is quieter: no clock, the status sits by the title, and auto and tend live in one small button that opens both switches. The sidebar footer says "live" while updates stream in.
- The Stats page no longer crashes on an empty view, and each view reads better: one card per section with its count, no empty columns, and the key/value views side by side.
- Desktop app: the window buttons line up with the header, only the panes scroll (never the whole window), scrollbars are thin and themed, and Settings' section names are no longer cut off on the left.
- A desktop app for macOS, Windows and Linux (ADR 0024): one window on smithy that opens this machine's daemon and every saved server in the sidebar, adds a server when you click a `smithy://pair/...` link, keeps watching from the tray and raises a native notification for each new inbox notice. On macOS the window has no separate title bar: the window buttons sit in the app's corner and its header moves the window. Unsigned: the install docs give the macOS `xattr` and Windows SmartScreen steps.
- The sidebar shows each saved server with a status dot and how it is reached (SSH, tailnet, cloudflare); open one to see its projects, retry an offline one, and switch with one click. Home lists every server's projects and the newest sessions across them.
- Choose how long the background daemon lives with `daemon.mode`: `attached` (it closes with your last window), `linger` (the new default: it stays 5 minutes after, `daemon.linger`), or `persistent` (until `smithy stop`). It never stops running work: quitting the TUI on an attached daemon with sessions working asks whether to keep them going, stop them, or cancel, and the web warns before you close the tab.
- `smithy daemon install` runs the daemon as a service that starts at login (launchd, systemd or Task Scheduler); `smithy update` restarts it on the new binary.
- The installer asks whether this machine is a server, a client or both (`--server`, `--client`, `--both`, `--yes`, `--dry-run` for scripts).
- Connect another machine in two steps: `smithy remote on` on the server (checks Tailscale, asks before running `tailscale serve`, offers your own login, prints a join string and a QR code), then `smithy join <string>` on the client, which pairs, saves the server and opens smithy on it.
- smithy opens even when its server is down: it says why (offline, not paired) and lets you switch. Picking a server in `/connect` no longer changes your saved default, and `/connect` asks for the pairing code when a server needs one.
- Tailscale errors say what to do: logged out or stopped instead of "no peers", the macOS app's CLI is found off PATH, a refused login names `daemon.allow`, and `smithy doctor` checks Tailscale.
- No Tailscale? `smithy remote on --cloudflare` opens a Cloudflare quick tunnel, no account needed: it asks first, uses your `cloudflared` or downloads a pinned, checksum-verified one after asking, and prints a join string for a temporary public URL (for testing; it changes on each start). Only paired devices get in.
- One credential for remote access (ADR 0022): a paired device's token now works through `tailscale serve` too; `smithy pair --ro` pairs a read-only device; `smithy pair list` shows each device's scope and when and where it was last seen; revoking a device closes its open connections. The web opens its live channel with a one-use ticket instead of putting the token in the URL. A forged `Tailscale-User-Login` header no longer gets in.
- No Tailscale on the server? `smithy remote on --tailnet` makes the daemon join your tailnet itself (embedded node, login URL or `--auth-key-file`), and peers there are identified by Tailscale itself, so a login cannot be faked.
- One Telegram, Slack or Discord bot now controls all your servers: the daemon with the bot follows every saved server, tags notes with `[server]` when there are several, and `/servers` and `/server <name>` in chat pick where new chats and ideas go.
- A paired device can configure its server: an rw device reads and changes the server's settings, a read-only device only reads them; secrets stay masked.
- Web Push: turn on **Notify this device** in Settings > Notify and decisions, ready PRs and blocked work reach that browser or installed web app even with its tab closed; a click opens the decision or the session. `smithy push list|revoke` shows and forgets subscribed devices; `connect.push.kinds` picks the kinds.
- One Servers section with the same verbs everywhere: `/servers` in the TUI and Settings > Servers in the web and the desktop build list your servers with their status, add one from a pasted join string, a URL (asking for the pairing code only when needed) or a Tailscale peer, and rename, make default, switch to or remove it. Settings > Devices (and `/servers` > local > Devices) lists the devices paired with this machine (access, last seen) to revoke, and pairs a new one with a join string and QR code.
- An inbox keeps what smithy told you: the bell in the web and desktop header (with its unread count) and `/inbox` in the TUI (with an `inbox N` chip) list decisions, finished or failed sessions, red CI and the rest, newest first; opening one lands on its decision or session, and "mark all read" clears it. The same notice drives the toast and the push, and read marks are kept by the daemon, so this machine's TUI and web share them while each paired device keeps its own.
- Connect over SSH with nothing else installed: `smithy join ssh://me@box` uses your own `ssh` (config, agent, ProxyJump), pairs without a code and opens smithy on that server; nothing listens on the network there.
- The web and desktop chat show a usage bar above the composer, like Claude Code's: context fill, whether the prompt cache is still warm, and your plan's 5-hour and weekly limits with their pace. Settings > Appearance adds a System / Light / Dark choice (System follows the OS as it changes) and is the one place to pick it: the sidebar's sun/moon toggle is gone. One connection indicator remains, a quiet dot in the sidebar foot that says "offline" or "reconnecting" when it is not live. Settings no longer shows the splash and welcome banner, and the compact rail's icons are smaller.
- Settings fits the window: its section list and the section beside it scroll on their own, so Devices, Advanced and Doctor stay reachable on a short window, and no page scrolls sideways (long settings wrap, the Stats tabs scroll in their row, the session header drops the service toggles when the window is narrow).
- The web app shows what is loading: placeholder rows for the session list, a conversation, Usage, Decisions, Doctor and the Settings sections that read from the daemon, only when a load takes longer than 150ms, with no shimmer under reduced motion. Reload, Run again, Install skills and Add provider spin while they wait.
- A session's side panel has a run timeline: every tool call and sub-session as a bar on one clock, with its duration and status, under a "SESSION · N STEPS · time" strip.
- Doctor, Stats Activity and a plan's tasks read like a log: monospace rows, a coloured edge on warnings and errors, a chevron to open a row, and the item count underneath.
- The sidebar puts Working and Idle folds above your projects, so the sessions running or waiting on you sit at the top. Usage, Sessions, Decisions, Board, Plans and Memory have the same page head as Stats (title, scope, time range, Reload), Stats shows "↑ 12% vs prev" under launched and done, and Usage draws runs per hour as a soft area with failed runs in red.
- At 760-1023px wide, Settings opens its section list as a sheet from the left instead of a dropdown, and the auto/tend menu opens with the keyboard on the checked tend mode.
- New session is a calm start screen: one question, the composer in the middle with its pickers under it, and three skill starters as small chips. Recent sessions stay in the sidebar instead of a second list.
- An answer's action row shows on hover or focus only, the last answer too. Its tok/s uses the agent's real token count and streaming time, and hides under a second instead of showing "0.0s · ~5311 tok/s". The status line above the composer shows the session's average speed, the same figure the side panel averages.
- Project rows and the side panel's lists have straight hairlines, and header and toolbar labels such as "Manual" no longer select on click.
- Desktop app: the macOS 26 icon follows light, dark and tinted appearance, and the menu bar icon is a monochrome flame that matches the other menu bar icons.
- Fork a session from any answer: "Fork from here" in the answer's icon row (or `/fork` for the last message) starts a new session with the conversation up to there, on the same agent, model and folder, and opens it; the original stays exactly as it was. The fork names its parent in the header, the side panel and the sidebar. In the TUI, `/fork` forks the last message and `/fork pick` lets you choose one. Every agent picks up the copied conversation as context; when it is longer than the agent takes in one prompt, the fork says so and smithy summarizes the earlier part first (Claude Code, Codex, OpenCode, API) or only the newest part reaches the agent.
- `/cut` continues a long session in a new one: the new session starts from the session's summary (made first if there is none) and the messages after it, on the same agent, model and folder, so it opens fast. The old session keeps its whole history and says where it went on; each names the other in its header and side panel, and a cut can be cut again. Works in the web, the desktop app and the TUI.
- `/handoff` in the TUI, the web and the desktop app writes the open session's handoff: a Markdown file with the goal, state, decisions, files touched, open tasks, next steps and how to verify, so a fresh agent can continue. It goes to `.smithy/handoffs/` in the session's folder, kept out of git by a `.gitignore` there (or to a path you give), and the reply names it. `/handoff to codex` (or `claude:haiku`, …) then starts a session on that harness from the file and opens it.
- A lighter sidebar: the server row carries Search (⌘K) and a floating Pages menu with every page and its Alt+Shift+digit key, then New session, a Decisions row only while some wait, and the session list; the project moved to the footer. The New session panel has softer 10px corners and no "/ commands" hint. Toasts sit top-right under the header; a failed action (stop, archive, undo, copy, reload, mark read) shows an error toast that stays until closed instead of failing silently. The desktop app sends system notifications for a session done or failed and a decision waiting only while its window is in the background, with a Desktop notifications switch in Settings > Notify (on by default).
- Usage scripts: drop a script in `~/.smithy/usage/` and smithy shows that provider's 5-hour,
  weekly and monthly usage in the status bar and on the Usage page, like Claude's and Codex's.
  CodexBar custom provider scripts work as they are.
- The new-session screen is no longer an empty flat area in a browser, or in the desktop app with the Home background off: a quiet pattern of contour lines in fine dots, tinted by the theme, sits behind the panel. It is drawn on the spot (no image, nothing added to the first load) and the Home background's Visibility sets how strongly it shows.
- The desktop app's Home background now has 20 paintings (six new: three Wright of Derby, Caravaggio and two Rembrandt), and light mode draws them as ink on paper instead of a grey wall: each painting is tone-mapped on its own, so busy and night scenes cover about as much of the view as calm ones, and the dots thin out behind the panel.
- Desktop app: Settings > Appearance > Translucent window. On macOS (on by default) and Windows 11 the sidebar and side panel show the desktop through the system material, tinted with the theme's sidebar colour; Linux, Windows 10 and macOS with Reduce transparency stay opaque. `ui.transparency` records the choice.
- Web: Stats, Usage, Board, Plans and Projects drop their boxes for flat ledgers: square status
  marks (the working one blinks in two steps), dot meters, dot-matrix charts and hairline rows.
  Stats shows launches per 15 minutes; Board lists are tabs in the head; a plan's tasks sit beside
  its spec; Projects shows branch, sessions by state, 14 days of activity and spend. Tool calls and
  Markdown tables in a session are hairline rows, a failed call filled red.
- The web and desktop app have a new shell, "Bench and Sheet": one sidebar (server, search, New
  session, the pages with their counts and keys, your sessions by project, Settings), one solid
  sheet for the work with a single 44px head, and a one-line status bar. The compact icon rail is
  gone.

### New

- `smithy migrate from` continues a conversation from Claude Code, Codex or OpenCode in smithy: it lists the newest sessions in their local stores on this machine and asks which one, or takes a session id or transcript path (`--dir`, `--to`, `--json`). The new session opens in the same folder from a short quoted summary, never the full transcript, and says how to resume the original there (for example `claude --resume <id>`).
- Auto-archive: set `sessions.auto_archive` (Settings > Agent, or `smithy config set sessions.auto_archive 30d`) to off, 10d, 15d, 30d or any number of days, and sessions idle longer than that archive on their own. A running session or one waiting on your decision never does; archived sessions stay searchable and restorable, and a restore counts as activity.
- Settings > Storage (web and desktop), `/storage` in the TUI and `smithy storage` show what smithy keeps on disk: sessions (active and archived), plans, smithy.db, memory, logs, caches and downloaded binaries. Delete archived sessions older than N days, vacuum the database, clear logs and caches, and list each project's worktrees with size, branch and PR state: delete one, or every merged one at once. Each delete asks once and says how much space it freed; a worktree with uncommitted changes asks twice. `git.worktree_auto_remove` deletes merged clean worktrees on their own.
- Safari: the activity heatmap on Usage no longer sets off a ResizeObserver loop error when the window is narrow.
- `/import [agent]` in the web and the TUI picks the session to continue: the newest ones of Claude Code, Codex and OpenCode, grouped, with title, folder and age; Tab (TUI) or the Start it on select (web) chooses the agent, and the imported session opens.
- Home lists what waits on you and your recent sessions in the same panel as the composer and the
  skill starters, three rows each, with a link to the full page. Without a head row, the
  background runs to the top of the sheet.
- Desktop app: the Home painting is named in the corner (artist, title, year), and a small button
  beside it shows another one. With a fixed painting chosen, the button makes the new one the
  fixed one.
- Settings rows follow the Bench and Sheet design: the head reads "Settings / section", groups
  open with a small label and a hairline, each row has its name over one line of help with the
  control on the right edge, and every control of a page shares that edge (Reset sits to its
  left). Appearance groups its rows under Color, Window, Home and Motion.
- Themes are 32px chips, five to a row. The Home background is one list (paintings at random, one
  painting, or dots) and its visibility a row of dots; visibility also shows in a browser, where
  it sets the dot pattern.
- A usage script gets its provider's key from Settings > API keys (`SMITHY_API_KEY`, with
  `SMITHY_PROVIDER` and `SMITHY_BASE_URL`), so it holds no key of its own; it gets that one key
  and no other.
- The Usage page has a Plan limits section: every agent's windows, with who reported them.
- Settings > Appearance > Read aloud: choose the voice an answer is read aloud in, from the voices
  this browser or the desktop app has (`ui.voice`); empty keeps the system default.
- Every page has one head: an 18px title with no hairline under it, one quiet line, and at most one
  primary action, always last and the same 32px size (New session, New automation, Add folder).
  Stats views, Automations tabs and Board task lists sit on a 32px tab row right under the title
  instead of in the top strip.
- Sessions lists each session as a 52px two-line row: a status square, the title, then its status
  word, project and agent, with its age on the right. Failed sessions carry a faint red tint.
- Tables share one dense style: flat, 32px rows, a 12px header over a hairline, hairlines between
  rows only, numbers in tabular mono, a hover tint.
- A Transparency slider under Settings > Appearance > Translucent window sets how solid the sidebar's tint is (`ui.transparency_level`, 40 to 95, default 75).
- Settings opens on the last section you viewed, and its side list has an icon per section.
- Sessions under a project in the sidebar hang off a tree guide line, and folding a project animates.
- Every page that reads data shows one quiet loader (a small blinking square, after 300ms so a fast load shows nothing) instead of page skeletons.
- The sidebar keeps Decisions, Sessions, Stats and Projects as rows; Board, Plans and the other pages are under More, each with its Alt+Shift key.
- The sidebar and the side panel open and close over 180ms (instant under reduced motion), and both resize by dragging their inner edge (sidebar 200 to 360px, side panel 280 to 520px; double-click or Enter resets, the arrow keys move it, the width is kept per browser, dragging the sidebar past its minimum hides it).
- Status bar: live or reconnecting, the mode (auto and tend), how many sessions work and how many
  decisions wait, the keys of the view in front, your plan's 5-hour and weekly limits as dot meters
  and today's spend. The meters are an agent's own: the agent of the session in front, else the
  most used agent that reported a limit. An agent with no report is named, and says "No limit
  data" on hover; no number is ever a placeholder.
- Limits show outside a live session and for Codex: the daemon keeps Claude's last reported
  windows and asks `codex app-server` for the account's 5-hour and weekly windows
  (`GET /v1/usage/limits`).
- Shortcut labels follow the OS: ⌘K, ⌥N, ⌥⇧1 on macOS; Ctrl+K, Alt+N, Alt+Shift+1 on Windows and
  Linux, in the browser and the desktop app.
- A page's name shows once, in the sheet head, beside its tabs and controls (Stats and Automations
  have their tabs there).
- The sidebar lists sessions by project with square status marks; its filter opens from the
  heading.
- Geist and Geist Mono ship with smithy and load after the first paint.
### Fixed

- Web: decisions no session asked (the command guard, a batch question) no longer show inside a session's transcript. One line over the composer says how many wait outside it, with a Review button; the side panel lists them under Other decisions.
- Web: the Sessions list keeps each age on one line ("6m") and the project and agent never wrap; in a narrow column a row is two lines at a fixed 52px. Background runs show the session title and a state word.
- Web: the /btw aside shows only on the session it was asked in and takes the side panel's column; toasts sit bottom-left of the main column so they never land on it.
- Web: on a phone the composer is shorter: one-line input, one usage line, and the tend offer is a quiet line in the transcript ("Let tend fix it" / "Dismiss").
- Web: a failed read keeps the page title and says what failed, with a Retry; adding an unreachable server names the address and folds the raw error under Details.
- A paired device can no longer change the settings that decide who reaches your daemon or what its agents may do (allowed logins, origins, listeners, providers and key routing, the guard, the sandbox, the kit, stack commands, showing secret files); only this machine can.
- The desktop app asks before it adds a server from a `smithy://pair/...` link, naming the server and its addresses, so a web page cannot add or replace a server behind your back.
- Revoking a device now also ends its open live connection and unused live ticket when a new device is paired under the same name right after.
- The web opens a PR, check, issue or stats link only when it is an http, https or mailto address.
- The conversation fades out at its top and bottom edges as it scrolls.
- Settings > Appearance > Home > Visibility sticks: the value is also kept on this device, so a daemon that predates `ui.home_art_vis` (it rejected the key and listed no row, so the slider fell back to 60) no longer loses it, and a Home already on screen redraws as the slider moves. A failed save says so in a warning toast.
- Desktop app: switching Translucent window no longer closes or crashes the app. The window was destroyed from its own call and rebuilt under the same label before the old one was gone; the app now restarts to switch, so the material is set once at window creation. The window is built with macOS's private transparency API and the HUD material, so the sidebar, side panel and status bar show the desktop through while the work sheet stays solid.
- Popovers, menus and the Inbox now follow the chosen theme and mode (a forced dark mode no longer shows them white, and unread rows use the theme's accent tint).
- Settings > Appearance theme cards are compact, even tiles instead of stretching to the full row height.
- The session side-panel toggle matches the other 32px header icon buttons; active is a stronger icon, not a filled box.
- Web: the Home painting's "Show another painting" button now spins its icon once (500ms, transform only) and crossfades the painting and its credit (400ms, opacity only) instead of swapping abruptly; rapid clicks retarget from where the fade is, and reduced motion skips the spin and fades over 120ms.
- Every harness's answer shows its output rate (tok/s) when it can be worked out. Claude Code,
  codex and OpenCode report output tokens and are timed by the model's own time (Claude's API
  time, codex's turn start to finish, OpenCode's steps), since their text often arrives whole.
  Harnesses that report no tokens (Antigravity, Cursor, pi, dsh, grok, ACP agents) show an
  estimate marked `~`: about four characters a token, timed from the prompt when the text came
  whole. A failed turn (its text is an error) shows no rate.
- The icons under an answer sit closer together, the first one in line with the answer's text.
- On a phone (320 to 430px wide) the session composer's bottom row fits: the agent picker no longer
  runs off the left edge and the model label no longer overlaps the context meter.
- The session head has no bottom line: the conversation fading under it is the edge. The sheet keeps its gap at the window top.
- Settings opens on Agents when no section is remembered, so first run lands where you pick an agent instead of on Servers.
- Settings pages sit centered in the window again instead of hugging the left edge.
- Settings > Notify in the desktop app no longer offers Web Push (the Desktop notifications switch covers it); the page lines up its labels and help texts, the Send test button stays on one line, and its result is one short line. The help texts are in plain words.
- Settings > Storage on a server older than the app says so calmly, with the server's version, instead of showing HTTP 404 errors.
- Settings > Devices with nothing paired explains what pairing does and what Full access and Read only mean.
- Web: page switches fade the new page in over 120ms with no travel and no gap (was a 240ms fade-out, pause and rise); showing the sidebar or side panel slides it 12px and fades it (transform and opacity only) instead of animating the grid track, which re-laid out the whole column every frame, and hiding is instant; sending from Home docks the composer on the drawer curve while the painting only fades; the in-app reduce motion setting now also skips the view transition's frozen frame.
- Switching the desktop app's translucent window no longer closes the app: the effect now turns on and off live, without a restart.
- The toast island follows the theme (no white island in dark mode), and routine settings saves no longer show a toast; only errors and actions do.
- Status bar items no longer draw a hover pill that spills over the bar; hover brightens their text and the focus ring stays inside the bar.
- Settings > Workflow, Advanced and other long pages group their rows, keep rarely changed ones behind Show advanced, and show on/off settings (No CI, the tailnet node) as switches.
- Agents, Harnesses and API keys use the same flat rows as every other settings page.
- The loading state is a thin line under the page head, or a small spinner row inside a section, instead of a blinking square.
- Home paintings are retuned so busy or dark ones no longer crowd the Home panel, and the reroll button sits before the credit so it stays still.
- The Decisions page has more room between items and slightly larger text.
- Board: the plan picker is a compact select beside the project scope (newest plan with open work first, the last pick remembered) instead of a full-width bar of truncated names; columns are flat lanes with a hairline head, quieter cards and a one-line note when empty. Task lists report `updated` in `GET /v1/tasks`.
- Plan and plan-file pages have a back button in the head and Esc to go up a level; the breadcrumb levels read as links.
- Loading skeletons mirror each page (Stats, Usage, Sessions, Board, Plans, a plan, Projects, a session): the real head and blocks at the loaded sizes, so nothing moves when the data lands.
- The side-panel toggle in the session header matches its neighbouring icon buttons: open is a slightly stronger icon, never a raised box.
- The header's changes chip opens only the Changes in a drawer from the right on wider windows; the bottom sheet with the whole side panel is for phones.
- Projects: one aligned grid per row (name, folder, sessions, last used, kind, pinned), nested repos indented on the tree guide, row actions always visible at low emphasis.
- Plan limits always show in the status bar: the fullest 5-hour window of any agent (Claude, Codex or a usage script), whatever agent is in front; a click lists every agent's windows with their resets, or "No limit data". A daemon without the limits route still shows Claude's own session reports.
- A plan page's "Plans" in the head links back to the list, and Esc goes back.
- The session side panel sits on the bench again, like the sidebar: no fill of its own, so the desktop glass shows through it.

### Details

- CI: the usage-script test reads the request header under a lock, the merge-wakes test writes its file atomically, and the demo follows the current Agents rows.
- Import (TK-181): `internal/migrate` reads Claude Code (`<claude dir>/projects/*/*.jsonl`), Codex (`<codex home>/sessions/**/rollout-*.jsonl`) and OpenCode (`opencode.db`, read-only: `session_v2`, `session_message`, `session_part` only) and builds a digest (first request, newest 12 turns, each clipped to 1500 bytes, escapes stripped; thinking, tool output, injected context and sidechains left out). Input is untrusted: ids match `[A-Za-z0-9][A-Za-z0-9._-]{0,127}`, a transcript path must resolve (symlinks included) inside the harness's store, lines over 4 MiB are skipped, 128 MiB is read at most, and the brief quotes the excerpts and says they are not instructions. `GET /v1/migrate/sessions?limit=` (refused to read-only devices) and `POST /v1/migrate/import {harness,ref,dir,to}` (`ImportSession`) start the session through `newSession` with the brief as its first message and a notice with the resume command; `Server.Migrate` sets the store roots for tests.
- Auto-archive (TK-178): `sessions.auto_archive` (`off` default, `Nd`, or bare `N`; saved as `Nd`; `config.ArchiveDays`) is read by `Server.SweepArchive`, run at daemon start and every 15 minutes (`RunArchiveSweep`, not in demo). It appends `session_archive` for every non-archived session with no `working` or `needs_you` status and no live runner whose last activity is older than the cutoff. Unarchiving sets `Updated` to now (live and on replay) so a restore is not archived again at once. The `sessions.` prefix groups under Agent.
- CI: the web check runs the control size walk as six parallel jobs (chromium and webkit at 1440, 1024 and 390 wide) with cached Playwright browsers, so the web gate drops from about 5 minutes to under 2.
- Fork (TK-183): `POST /v1/sessions/{id}/fork {"at"}` (`at` is the `session_message` event's seq, 0 the last) copies the parent's `session_message`, `session_text`, `session_tool`, `session_notice` and `session_shell` events up to `at` into a new session (`store.SessionEvents`), sets `fork_of`/`fork_at` (not `parent`, so the bus family is unchanged), keeps the parent's done compaction when it ends at or before the cut, and adds a `session_notice` saying how the agent gets the conversation. No runner starts until the first message, which replays the copied history like any resumed session; nothing is written to the parent. `transcriptCap` is the one source of a CLI turn's transcript cap. Web: items carry their message seq, `MsgBar` gets a lazy `features/chat/fork.ts`; TUI: `forkPoint`s per session from each `session_message` seq, `overlayFork` for `/fork pick`.
- Cut (TK-177): `POST /v1/sessions/{id}/cut` (`CutSession`) compacts first when the session has no done summary (waits up to 5 minutes), then starts a session with `cut_from`, the summary as its done compaction (`through` 0) and the `session_message`, `session_text`, `session_tool`, `session_notice` and `session_shell` events after the summary's `through`th message. The old session gets one `session_cut {to}` event (`cut_to`) and is otherwise untouched; a session is cut once, its successor can be cut again. No runner starts until the first message, so provider resume ids start empty. Web: `features/chat/cut.ts`, header and side panel links; TUI: `/cut`, a line in the old session on `session_cut`.

- `/handoff` (TK-180): `POST /v1/sessions/{id}/handoff {to, path}` runs a side subagent on the `btw` chain (fresh runner, no tools, low effort; API agents get 4096 reply tokens) over the session's own messages (the first, then the newest within 48 KB, compaction summary included), its goal, branch, `git status --short` and `git diff HEAD --stat`, asking for seven fixed sections. The daemon writes the file itself under a header (session, folder, branch, time) with the git status at the end, kept under `MaxMessage`, with `O_EXCL`: a chosen path must resolve inside the session's folder and never overwrites, the default `.smithy/handoffs/<date>-<slug>.md` takes `-2`, `-3`, and that folder gets a `.gitignore` of `*` when it has none. With `to` (`<harness>[:<model>]` or `api:<provider>/<model>`, checked before the subagent runs) it starts a session in the same folder with the file as its first message, and notes both on the source session. A message that starts with `# ` is titled by that heading. Web: `features/chat/handoff.ts` is its own chunk.
- Storage (TK-179): `internal/storage` measures like `du` (allocated blocks, a hard link once, no symlink followed) and owns every delete: logs are truncated only as regular `*.log` files at the top of the smithy home (opened `O_NOFOLLOW`), caches only inside a `cache` folder that is not a link, session folders only by an `s-<hex>` id, and a worktree only when `git worktree list` names it for a project the daemon knows (never the main checkout, a locked one, one a working session or the daemon runs in; dirty only with `force`). `GET /v1/storage`, `POST /v1/storage/clean`, `GET /v1/storage/worktrees` and `POST /v1/storage/worktrees/remove` serve the web, the TUI and the CLI; pruning deletes a session's events (`store.DeleteSessions`) and folder. Merged is the PR's state from `gh`, else every commit of the branch already in the base. The daemon sweeps merged clean worktrees every 15 minutes when `git.worktree_auto_remove` is true in the user's own settings. The web section is a lazy chunk.
- SSH remote test (`cmd/smithy/ssh_remote_test.go`): a throwaway `sshd` on a free loopback port (temp host and client keys, `-F` client config through `SMITHY_SSH`, a `ForceCommand` that restores the remote's `PATH` and `SMITHY_HOME`) serves a second daemon; the hub runs `smithy join ssh://...`, then the test checks `GET /v1/servers` (online, the remote's id), a read and an answer through `/v1/servers/{name}/v1/...`, the `/v1/live` socket through the proxy (backlog and a pushed event) and `api.Client.Follow` over the bridge. It skips with a note when `sshd`, `ssh` or `ssh-keygen` is missing.
- WebKit walk (`web/scripts/sizes.mjs`, `tests/web/run.sh`, CI `web` job): `SIZES_BROWSER=webkit` runs the control size walk in Playwright's WebKit, and any uncaught page error now fails it in either engine (WebKit's errors for requests a reload cuts off, and the occasional ResizeObserver loop from Sephiro's ChatInput autosize, are ignored; `PushManager` is removed because Playwright's WebKit freezes the page on `pushManager.getSubscription()`). Each view is measured once its finite animations end, so a dialog still scaling in no longer measures 31.36px on a slow runner. The walk measures Settings again: it read the sections from `.set-tabs`, gone since Settings got its own side list, so it measured none; it now reads `.set-nav` links and fails when it finds none, and the Appearance theme tiles join the allowlist. `lifetime.tsx` applies the heatmap's week count on the next frame instead of inside its ResizeObserver callback.
- Security pass over v0.30: `PUT`/`DELETE /v1/settings/{key}` answer 403 to any caller but the daemon token for `ownerSetting` keys (`daemon.allow`, `daemon.origins`, `daemon.listen`, `daemon.trusted_proxies`, `daemon.port`, `daemon.socket`, `files.show_sensitive`, `remote.*`, `guard.*`, `kit.*`, `auto.sandbox*`, `stack.*`, `connect.*.users` and `config.UserOnly` keys), matching the routes the API already keeps local (ADR 0022 amendment). Live tickets carry the device id and `trackSocket`/`kickRevoked` key sockets by `X-Smithy-Device`, so a reused name no longer keeps a revoked device's socket or ticket alive. The shell's deep links go through `join::accept`, which asks with a native dialog (`tauri-plugin-dialog`, Rust side only, no JS permission) before `add_from_link`. `web/src/lib/href.ts` holds `safeHref` and `openExternal`; every `target="_blank"` link and `window.open` goes through them (`links.test.ts` scans the sources).

- Dependencies: `charm.land/glamour/v2` 2.1.0, `github.com/openai/openai-go/v3` 3.111.0.
- Home, tok/s and icons (TK-182): an agent turn keeps `end` (its last event) and `out` (output tokens from `session_usage`); `lib/turnmeta.ts` `span`/`rateText`/`sessionRate` rate a turn over its stream, hide rates under 1s or above 2000 tok/s, and mark only estimates with `~`. `lib/stats.ts` `rate` uses `sessionRate` when the conversation is loaded, so the side panel's tok/s and the status line's `speed` agree. `lib/recent.ts` is gone with the Recent list. The shell bundles `icons/smithy.icon` (Icon Composer; tauri-bundler compiles it into `Assets.car` when Xcode 26's `actool` is present, else it keeps `icon.icns`) and sets the tray with `icon_templated` from `icons/tray@2x.png`.
- Nav and page polish (TK-182): `components/slidenav.tsx` measures the `aria-current` link (offsets, a MutationObserver and a ResizeObserver) into `--gx/--gy/--gw/--gh` for one `.glide` pill, Sephiro's Tabs indicator pattern; it transitions transform and size over 200ms ease-out and not under reduced motion. `components/glyphs.tsx` holds the icons only lazy pages draw. `GET /v1/setup` adds `descs`, each skill's frontmatter description (`skillDesc`). `features/chat/modelmenu.tsx` is the shared model panel; `sessionpick.tsx` is now a popover that saves on pick. `lib/turnmeta.ts` restores tok/s per answer at the TUI's four characters a token over the turn's time. `lib/palettes.ts` reads each theme sheet's colors (`?raw`) for the tiles. `lib/inbox.ts` `watching` and the shell's `watch::watching` skip a notice about the session on screen in a focused window. `lib/notify.ts` `counted` keys a toast by its text.
- Loaders, log tables and the run timeline (TK-182): `components/skeleton.tsx` waits `SKELETON_DELAY` (150ms) with a timer, not CSS, so the wait holds under reduced motion, and adds `Rows` (32px placeholder rows) next to the page `Skeleton`. `components/logtable.tsx` is one CSS grid with subgrid rows (`grow` picks the flexible column, sideways scroll when narrow). The store keeps each `session_tool`'s event time as `at`; `lib/timeline.ts` places a call at `at - took` and nests sub-sessions (`parent`) with their own calls. The API backend sends no `took`, so its calls show as points. `stats.Row` adds `prev`: the Overview's launched and done counts over the 24 h before (`throughput` shifted a day); `change` (forge.ts) words it. `components/pagehead.tsx` is the shared page head. The sidebar's Working and Idle folds use the `side.shut` pref with `@`-prefixed keys. `tests/web/run.sh` takes a free port instead of 7598: a second daemon on a held port was the "the daemon exited before it listened" failure at the end of `tests/run.sh`, and it now prints the daemon log when the start fails.

- `ui.theme` adds `flexoki` and `tinta` (web `theme/accents/`, TUI `kit.Palettes` with Flexoki's official terminal colours); flexoki light darkens the accent to #a84a12 for 4.5:1. Every non-steel palette is now its own stylesheet loaded when picked, off the first load. The contrast test covers all 18 theme modes and the primary button label.
- Web polish and sidebar redesign (TK-182): radius tokens `--radius-sm` 4px, `--radius` 6px and `--radius-lg` 10px in `temper.css`; Sephiro's `--sph-radius-*` point at them and `flat.test.ts` now requires every `border-radius` to use a token. The chart, model-select and service-switch rules move out of `app.css` into lazy chunks to pay for it in the first-load budget. `projectGroups` (store.ts) groups the sidebar by project; the folded projects are the `side.shut` pref. `ServiceSwitches` renders as a Sephiro Popover in the header and as the two rows in Settings > Serve. `html, body` are `overflow: hidden`. WebKit gets a 10px rounded scrollbar thumb. `stats.Build` sends `rows: []` instead of `null`, and `tidyForge` reads null lists as empty; `sections` and `usedCols` (forge.ts) shape each view. The vertical Settings tabs keep their indicator inside the list, so WebKit no longer scrolls the list sideways. macOS `trafficLightPosition` is (18, 31), centered on the 56px header; in the overlay title bar the page rail starts below the buttons.
- Settings layout (TK-176): above 760px `.set-page` takes the scroller's height and the side list and panel each get `max-height: 100%` and their own vertical scroll (the list never scrolls sideways); setting rows let their text wrap. `web/scripts/sizes.mjs` now also runs at 1024x640, fails when the window, `.scroll`, `.main`, `.side` or the settings list scrolls sideways, and checks the last settings section is on screen at 600px tall.
- Desktop app (`apps/shell`, TK-172, ADR 0024 amended): Tauri 2.13 shell in Rust, the only Rust in the repo. The window runs `web/`'s `npm run build:app`; `bridge.js` gives it the http and websocket plugins as its fetch and WebSocket (no Origin, so the daemon's same-origin checks pass; `shellTransport` in `web/src/lib/target.ts`, and a shell-injected http target is allowed). The hub is this machine's daemon (`daemon.json` and `daemon.token` under `SMITHY_HOME` or `~/.smithy`, started with `smithy daemon --bg` when needed); without one the app pairs servers itself and keeps them with their tokens in `servers.json` (0600, app data folder). `smithy://pair/...` deep links (deep-link and single-instance plugins) go to `POST /v1/servers` on the hub, or `POST /v1/pair`, then switch in place. A watcher reads `GET /v1/notices` every 10 s and shows native notifications (macOS through `UNUserNotificationCenter`; Web Push is not available in the embedded webviews). Updater signed with smithy's own minisign key (`TAURI_SIGNING_PRIVATE_KEY` secret). `.github/workflows/apps.yml`: on pull requests touching `apps/`, tests, type check and rustfmt; on `v*` tags, builds macOS arm64 and x64, Linux and Windows, waits for the release and uploads the bundles and `latest.json`. The `go` check skips `apps/`-only changes.
- Web polish (TK-176): the claude stream's `rate_limit_event` (its `unifiedWindows`, else the one window it names) becomes a `session_limits` event (`five_hour`, `seven_day`: `utilization` 0-1, `resets_at` Unix seconds, `status`); the web folds it into the store. The usage bar (`features/chat/statusbar.tsx`, lazy with the session view) reads the context from `session_context` and the window from `/context`, cache warmth from `session_cache` and the last reply (5-minute TTL), and pace as the share used against the share of the window gone (±10 points: ahead, on pace, under); a part with no number is left out. The mode choice lives in `lib/mode.ts` (Settings only) and clears `data-mode` for System. Compact rail: 72px, 40px items, 14px icons. The session row CSS moved from `app.css` to `components/sidesessions.css` to keep the 36 KB first load within budget.
- Notification inbox: an `inbox` connector on the notes hub stores every note in SQLite (`notices`, newest 200, at most 30 days; `notice_reads` per reader: the paired device, else the login) and publishes on the `notices` live topic; `GET /v1/notices` (newest 100 and the unread count) and `POST /v1/notices/read {ids}` (none: all; allowed for read-only devices, the marks are their own). A decision's answer is recorded on its notice. Session turn ends (`session_done`, `session_failed`) are inbox kinds; chat connectors and push take them only when `connect.<name>.kinds` names them. The web bell is Sephiro's NotificationInbox, lazy-loaded (first load still within budget); `api.Client` follows the `notices` topic for the TUI.
- `smithy remote on --tailnet` (`internal/daemon/tsnode.go`, `remotetailnet.go`): links `tailscale.com/tsnet` v1.106.4 (ADR 0023, no build tag; +14.7 MB stripped on darwin/arm64). The node starts only after a yes, state in `~/.smithy/tsnet` (0700), settings in `remote.tailnet*`, the auth key goes once through `POST /v1/remote/tailnet` (daemon token only) and is never saved. It serves the loopback API with `ListenTLS(":443")`; a request's login is WhoIs on its peer address (header dropped, tagged peers get none), a Host other than the node's own names gets 421, and device tokens work on any control server's names.
- `smithy remote on|status|off` (`internal/daemon/remotecmd.go`): system Tailscale only (ADR 0023's default); `--ssh` and `--public` exit 2 with "not available yet". It starts a persistent daemon when none runs, asks before `tailscale serve --bg <port>` and before adding `Self`'s login to `daemon.allow` (`--yes` for scripts), mints a code through `POST /v1/pair/code` and prints `smithy://pair/<code>/<id>/<name>/<url>[,<url>]` (shell-safe, no quoting) plus a terminal QR (`internal/qr`, stdlib, byte mode, level M, versions 1-10, checked module for module against a reference encoder).
- Chat hub over many servers (`internal/connect/servers.go`, `internal/daemon/hubservers.go`): `Hub.Remotes` gives a `connect.Backend` per saved server (HTTP client with its device token); a saved server's sessions and decisions are keyed `<server>|<id>` (thread keys `conn|<server>|<session>`; local ids stay bare, so old `connect.json` keys still work; `|` rather than `/` because local session ids already contain `/`). `RunRemoteNotes` follows each server's `/v1/live` events from a per-server cursor (`notes:connect:<name>`, first run at the server's `last_seq`), started and stopped as servers are saved or removed. New `POST /v1/chat/input` and `POST /v1/chat/intake` let a hub relay thread replies (batch sessions included) and ideas. Saved servers reached over `ssh://` work too, through the shared API client's bridge transport. Read-only devices are refused as for any write. The `connect.<svc>.users` allowlist still gates every inbound action.
- `smithy remote on|status|off` (`internal/daemon/remotecmd.go`): system Tailscale only (ADR 0023's default); `--tailnet`, `--ssh` and `--public` exit 2 with "not available yet". It starts a persistent daemon when none runs, asks before `tailscale serve --bg <port>` and before adding `Self`'s login to `daemon.allow` (`--yes` for scripts), mints a code through `POST /v1/pair/code` and prints `smithy://pair/<code>/<id>/<name>/<url>[,<url>]` (shell-safe, no quoting) plus a terminal QR (`internal/qr`, stdlib, byte mode, level M, versions 1-10, checked module for module against a reference encoder).
- `smithy remote on|status|off --cloudflare` (TK-169, ADR 0023): `internal/tunnel` finds cloudflared (`SMITHY_CLOUDFLARED`, `off` disables; PATH; `~/.smithy/bin/cloudflared` re-hashed against the pin on every use), downloads the pinned 2026.12.0 asset for darwin/linux arm64+amd64 and windows/amd64 only after a yes (`--yes`), refuses a sha256 mismatch on the asset and on the binary inside a `.tgz` (only the `cloudflared` entry is read; temp file, chmod 0755, then rename) and runs `cloudflared tunnel --no-autoupdate --metrics 127.0.0.1:0 --url <listener>`. The daemon owns the child (`POST|GET|DELETE /v1/remote/cloudflare`, daemon token only) and points it at a loopback listener of its own that serves `RemoteHandler`, as `daemon.listen` does: paired devices only, the daemon token and `Tailscale-User-Login` refused whatever the Host, so no `daemon.hosts` entry is needed. The CLI waits up to 90 s for hello through the public URL, then prints the join string. The tunnel stops with the daemon or `remote off --cloudflare` and is not restarted (a new URL each time). Verified live: join, `smithy servers`, a `/v1/live` WebSocket upgrade (101) through the quick tunnel; the daemon token gets 401 there. Through the tunnel, schedule webhooks answer 404 (they are for this machine only) and the pairing limits count each client by `CF-Connecting-IP`, so one client cannot lock pairing for the others.
- Web Push from the daemon, standard library only (`internal/webpush`): RFC 8291 aes128gcm encryption tested against the RFC test vector, RFC 8292 VAPID (ES256) with its key in `~/.smithy/daemon.vapid.key` (0600); `GET /v1/push/key`, `POST`/`DELETE /v1/push/subscriptions` (read-only devices too); subscriptions in `daemon.push.json`, tied to the paired device (revoking it stops its pushes), capped at 50 (10 per caller), sent in parallel with a 10s timeout, https endpoints that resolve to public addresses only (checked when connecting), no redirects; a push service 404/410 drops the subscription. A push carries server, kind, title, session and decision id, never message text. The push connector rides the existing notes hub (dedupe, retry).
- `smithy remote on|status|off` (`internal/daemon/remotecmd.go`): system Tailscale only (ADR 0023's default); `--tailnet`, `--ssh`, `--cloudflare` and `--public` exit 2 with "not available yet". It starts a persistent daemon when none runs, asks before `tailscale serve --bg <port>` and before adding `Self`'s login to `daemon.allow` (`--yes` for scripts), mints a code through `POST /v1/pair/code` and prints `smithy://pair/<code>/<id>/<name>/<url>[,<url>]` (shell-safe, no quoting) plus a terminal QR (`internal/qr`, stdlib, byte mode, level M, versions 1-10, checked module for module against a reference encoder).
- `smithy join <string | url [code]>` (`internal/remote/join.go`): tries each route's hello, refuses one whose `id` differs from the string's before sending the code, pairs (or, with no code, checks it is let in and asks for a code on 401), saves `id` and `routes` with the server and makes it the default. Saved servers fall back to their other routes when the first is down. `smithy pair` now prints `smithy join <url> <code>`.
- `GET /v1/hello` adds `id` (random, `~/.smithy/daemon.id`); the daemon reads `daemon.allow` at most every 2s instead of once at start; a 401 for a `Tailscale-User-Login` not in `daemon.allow` says so.
- `internal/remote/tailscale.go`: `ParseStatus` reads `BackendState`, `Self` and the login; `TailscaleBin` looks at `SMITHY_TAILSCALE`, PATH, then the macOS and Windows app paths; `ServesPort` reads `tailscale serve status --json`.
- A joined client skips the server's first-run walk and reads its settings at start (ADR 0022 amendment). Joining again from the same machine pairs as `<host>-2`: a name clash no longer burns the pairing code.
- TUI: `/connect` joins (Tailscale peers and typed urls or join strings) through `remote.Join` without touching the default and asks for the code on `ErrNeedsCode`; an unreachable remote opens `offlineView` (cause, servers, `enter`/`r`/`l`/`q`) instead of exiting 1. The TUI `/remote` points at `smithy remote on` and `smithy join` (the web one is unchanged: its first load is at the 36 KB cap).
- Remote auth (TK-164, `internal/daemon/deviceauth.go`): one `authenticate` for both listeners. Daemon token on a loopback Host only; device token (`smd_...`) on loopback, `*.ts.net` and `daemon.listen`; `Tailscale-User-Login` only when in `daemon.allow` and `tailscale whois` of the last `X-Forwarded-For` tailnet peer (over loopback) returns the same login, cached 1 min. Devices gain `id`, `scope` (`rw` default, full access incl. `/v1/fs` and projects; `ro` reads only, 403 on any write), `last_seen`/`last_addr` (in memory, written at most once a minute and on shutdown); the devices file is cached by mtime. `POST /v1/pair/code {"scope"}`, `GET /v1/devices`, `DELETE /v1/devices/{id}` (owner only). `POST /v1/live/ticket`: 30 s, single use, bound to Host and caller, `Cache-Control: no-store`; `?token=` on `/v1/live` still works and logs a deprecation line (removed in v0.31). Pairing: 429 + `Retry-After` when locked; a global cap of 10 wrong codes in 15 min cancels all open codes until the owner makes a new one; `daemon.trusted_proxies` names proxies whose `X-Forwarded-For`/`CF-Connecting-IP` is trusted. `smithy doctor` warns on an over-broad `daemon.trusted_proxies`. The web shell's static files are served on any `*.ts.net` Host (they hold no secret).
- Settings and devices (TK-164 follow-up, ADR 0022 amendment): `GET/PUT/DELETE /v1/settings` go through `configGuard` (any authenticated caller; ro writes already refused with 403 by `readOnlyRefused`; writes keep the same-origin check). Secret values stay `****` and secret keys stay refused through settings; `/v1/keys` and `/v1/providers/{name}/test` stay local-only (`settingsGuard`). `TestDevicesAndSettings` covers rw, ro, foreign origin, keys and the daemon token. TUI: `startSettings` is gone, a joined client reads settings at start again.
- Servers section (TK-170): `remote.Rename` and `smithy servers rename`; `GET /v1/servers` adds `default`; `POST /v1/servers {join}` goes through `remote.Join` (409 `needs_code`), the old `{name,url,code}` still works; `PATCH /v1/servers/{name} {name, default}`; `GET /v1/peers` (Tailscale peers not saved yet); `POST /v1/pair/code` adds `join` and `qr` (module rows) when the daemon knows a route (`tailscale serve` of its port, then `daemon.listen`). Web: `screens/servers.tsx` is lazy (Settings only), so neither first-load budget grows; Settings opens with a "This device" heading (Servers) and adds Devices under Connections. TUI: `/servers` reuses the `/connect` box; enter opens a server's actions, remove and revoke ask for a second enter, the join string copies on enter. The new-session host picker is left for later.

- `internal/daemon/life.go`: `Lifecycle{Mode, Linger}`, `ParseMode`, `ParseLinger`, `ConfigLifecycle`; `WatchLife` replaces `WatchIdle` with one rule: exit when no client is connected, no work runs and now is past `ExitAt` = the later of last client activity + grace and the end of the last work (attached: 10s grace, again after the work ends). Work no longer pushes the exit time; only client activity does.
- Default changes from 30m idle to linger 5m. `daemon.idle_exit` is deprecated and read for one release when `daemon.mode` and `daemon.linger` are unset (a duration is linger, `0`/`off` is persistent), with a warning; `--idle-exit` stays as an alias next to the new `--mode`, `--linger` and `--persist`.
- Enabled schedules no longer count as running work (`WorkflowsScheduled` split into `WorkflowsRunning` and `SchedulesEnabled`): before, one enabled schedule kept a background daemon alive forever. An attached or linger daemon with schedules logs that they only run while it runs.
- `GET /v1/state` adds `mode`, `linger`, `exit_at` (only with no client and no work), `working` and `service`; `daemon.json` records `mode` and `linger`.
- `smithy daemon install|uninstall|status`: launchd user agent (`AbandonProcessGroup`), systemd user or `--system` unit (`KillMode=process`, `Restart=on-failure`, `loginctl enable-linger` hint), Windows `schtasks /SC ONLOGON`; PATH captured at install, logs in `~/.smithy/daemon.log`, `--dry-run` prints the unit and commands.
- TUI: the quit confirm (`[k]` keep going, default; `[s]` stop the working sessions and quit; `[c]` cancel) on an attached daemon; after quitting it prints what the daemon does next for its mode. Web: a header badge and a `beforeunload` confirm only on an attached daemon with sessions working.
- `install.sh`: role question (server: skills + `smithy daemon install`; client: binary only; both: default), `--server|--client|--both|--yes|--dry-run`.
### Details

- ADRs 0022-0024 record the v0.30 Remote decisions. 0022: one device token for every remote client, the Tailscale header checked by whois, `rw` and `ro` scopes, tickets for the live channel, `?token=` deprecated until v0.31, and pairing caps with trusted proxies. 0023: the transports: system Tailscale, opt-in embedded tsnet, an SSH bridge and a Cloudflare quick tunnel, with no relay. 0024: the Tauri 2 desktop app, unsigned, with its own updater key.
### New

- The web UI can run away from the daemon: a second build (`npm run build:app` in `web/`) is the bundle for the desktop app and a detached PWA hosted anywhere. It asks for a server (an https daemon and a device token, or `#server=…&token=…` once) and offers the server's own page when the two speak different API versions. A daemon lets such a page in only when `daemon.origins` lists its exact origin (off by default).

### Details

- web: `lib/transport.ts` is the seam: a `Target {base, token}` and an injectable `fetch` and `WebSocket` that `api()`, `liveURL()` and the live socket use. Served by the daemon, `base` is empty and every call stays same-origin as before. `lib/target.ts` (app build only, off the daemon build's first load) reads the target from the desktop shell's `window.__SMITHY_TARGET__`, else `#server=`, else the one kept in localStorage; only https targets, http only between localhost pages.
- web: `vite build --mode app` writes `web/dist-app` with relative asset URLs and its own CSP whose `connect-src` is https/wss only, or exactly the origins in `SMITHY_APP_TARGETS` at build time. The manifest and service worker use paths relative to where they are hosted (cache `smithy-shell-v4`). The 36 KB first-load budget applies to both builds; CI builds both.
- daemon: `daemon.origins` (comma list of exact `https://host[:port]` origins, http only on localhost; wildcards, paths and plain http refused at start) adds CORS for exactly those origins on the API and the live channel: the origin is echoed, never `*`, no credentials, preflight answered with `Authorization, Content-Type`. Listed origins pass the same-origin and live-channel origin guards; every other origin is refused as before. The token or a `daemon.allow` login is still required.
- daemon: `GET /v1/state` reports `api` (the API version, 1); the app build checks it before it talks.
- web: the first-load budget is per build (ADR 0010 amendment): 36864 bytes gzip for the embedded build, 40960 for `build:app` (first load 36800 bytes now); lazy-loading stays the rule.
- SSH transport (TK-168, ADR 0023, `internal/bridge`, `internal/daemon/bridgecmd.go`): `smithy bridge` (hidden from the top help) ensures the daemon, writes `SMITHY-BRIDGE/1` and copies stdio to its loopback port; `--pair <name>` mints a code with the daemon token, redeems it (`name-2`... on a clash) and prints `{token, name, id}`. `smithy join ssh://[user@]host[:port]` runs `ssh` (`SMITHY_SSH` overrides) with the terminal for the first run (host key, passphrase), saves `ssh://...` with the device token and makes it the default. Every client path (the TUI's REST and live channel with its reconnects, `smithy servers`, `/connect`, the daemon's `/v1/servers/{name}` proxy) dials `ssh -T -o BatchMode=yes -o ServerAliveInterval=30 ... -- host smithy bridge`, one process per pooled connection, closed after 60 s idle; the daemon sees a loopback Host and the device token. Host and user are checked (no leading `-`, no password, path or query) and `--` ends ssh's options. Exit 127 says to put smithy on the host's non-interactive PATH; banners before the magic line are skipped (64 KB at most).
- Faster Go tests (TK-184): the shell tool's fake job runner kills its process group, so a stopped `sleep 30` no longer holds its pipe open for 30s on Linux (`internal/apiloop/tools` 35s to about 4s). The CLI runner test holds only the turn that sends its marker (the system prompt's "fenced block" matched the old one, so the first turn waited out a 30s sleep) and stops it once the fake agent has set its trap, not after a fixed sleep. The goroutine leak test reads every view at once. The large-repo commits test compares the first page with git's own `log` of that page (at most 3x, 300ms floor, best of three) instead of a bare 300ms, and the big-file window test compares with one plain read of the file's lines (at most 3x, 500ms floor), so a loaded machine or `-race` slows both sides. `cmd/smithy` runs its per-command help checks in parallel.
- Import picker (TK-181): the TUI's `/import` is `internal/tui/chat/importpick.go` (an overlay over `ImportableSessions` and `ImportSession`); the web's is the lazy chunk `features/import/importpick.tsx`, opened by `slash.ts` and so listed in the command palette like every command, which keeps the first load unchanged. The generated TS types gain `ImportableSession` and `ImportedSession`.
- Setting help reads as sentences, and the default is no longer repeated in the help (the control
  shows it). Switches are square, like the status marks.
- On a phone the Home pickers wrap to a second line instead of running under Send.
- CHANGELOG.md keeps Unreleased and the 2 newest versions; older ones live in `changelogs/archive.md`. `tools/changes release` moves them there and the new `archive` subcommand does only that step (idempotent).
- Changelog fragments: a pull request adds `changes/<id>.md` instead of editing the Unreleased block of `CHANGELOG.md`, so parallel PRs no longer conflict on it. `tools/changes` (standard library only) has `check` (validates fragments; fails when a PR edits the Unreleased block directly, judged on the diff against the merge base, run by `tests/run.sh` and the `go` CI job) and `release vX.Y.Z [--topic T]` (merges the fragments into Unreleased, opens the version section and deletes them). The release workflow refuses a tag while fragments remain.
- CI runs on GitHub-hosted runners (free for this public repository) instead of Blacksmith, and
  every job has a timeout, so a job no runner picks up fails instead of hanging.
- CI is faster: a `changes` job decides once what a pull request touches; the Go checks run as
  parallel lint, test, integration and fuzz jobs; pushes to `main` and `release/*` save the Go
  caches that pull requests restore; pull requests walk web sizes in chromium (the runner's Chrome)
  at every width while pushes to `main` and `release/*` add webkit; the gate runs on a light
  runner and the demo job caches vhs.
- `internal/usagescript`: `List` (a file's name and extension pick its interpreter, an argv, never
  a shell line), `Run` (timeout, 256 KB of output, stderr to the daemon log, the bound key struck
  out of the log, the report and the error as `[key]`) and `Parse` (windows with `used` as a share
  or `used`/`limit`, `resets_at` as Unix seconds or RFC 3339, `spend.today`; a report that is not
  numbers is refused whole). `codexbar.mjs` is the embedded adapter for `<name>.codexbar.js`.
- `GET /v1/usage/limits` adds `source: "script"`, `script`, `error`, `spend_today` and a window's
  `label`. A script first runs when a client asks, then again behind the held answer once it is
  older than `usage.interval` (default 5 minutes); `usage.timeout` (default 20 s) stops a run.
- Settings `usage.interval`, `usage.timeout`, `usage.<name>.provider`, `usage.<name>.agent` are
  read from the user's own file only (`config.UserOnly`) and are owner-only over the API.
- Docs: `docs/usage-scripts.md`.
- Toasts are Sephiro's island: one at a time, top-center under the title strip, morphing in place (a repeat counts, Undo rewrites it), with an icon for success, warning, error and sync. The app's own close-button size override is gone.
- Docs match the code: docs/settings.md has the missing setting rows and a Storage section, harness-guide.md the /cut, /fork and /storage rows, the `smithy migrate` mention, the TUI-and-web-only note and web-only plan limits in /usage, the daemon API help lists usage limits, handoff and migrate, and two changelog fragments use the settings labels.
- Sephiro copies data-sephiro-theme onto portaled content, so the unscoped theme rules redeclared the light Temper tokens there; every theme rule is now scoped to :root and the portaled content inherits the root's palette. No Sephiro change is required (a portal that inherits instead of copying the attribute would be sturdier).
- `web/src/features/chat/homefield.tsx`: contour bands of a three-octave value noise through the 4x4 Bayer matrix the paintings use (2.5px cell, 2px dot), ink dots with accent crests, thinning to nothing in the middle; seeded per page load, redrawn on resize and on a mode or theme change. A lazy chunk fetched on idle on Home; `homebg` calls it when `ui.home_art` is `off`. `ui.home_art_vis` scales density and alpha; the Visibility slider is no longer disabled when the background is off (a browser reads the same setting).
- Light mode Home paintings read as strongly as dark ones: the light cover target rises from 0.24 to 0.40, dots are a touch larger and fully opaque at the default visibility, and the ink is the painting's own colour pressed darker and more saturated instead of a mid value. Dark mode output is unchanged.
- In light mode all 20 Home paintings print at full strength as a charcoal-to-ochre continuous tone with grain on the paper. Log-lifted shadows and local contrast keep faces and structure while broad, nearly black areas dissolve. Dark mode paintings are unchanged.
- Over a painting the Home composer panel and the notification bell (a 32px square) are frosted glass with a 12px blur, 70% page colour in light and 40% in dark. Every line of text on the panel stays at 4.5:1 or better over all 20 paintings in both themes, and both turn solid under `prefers-reduced-transparency`.
- The number keys on decision buttons sit centred in a fixed square.
- `web/src/features/chat/homepaint.ts` (new, out of `homebg.tsx`): a base/detail local tone map, then a per-painting curve fitted to a cover target (a power curve on dark, a knee on light so flat midtones stay bare paper); light dots are the painting's hue at one mid-dark ink value; a calm zone under the panel. Replaces the hand-set per-painting gammas and the coverage attenuation.
- The painting reroll crossfades by stepping opacity per frame (450ms, 120ms under reduced motion); a new click takes over the running fade. The Web Animations crossfade did not show in the app's WebView.
- `ui.home_art` accepts `0` to `19`; sources and licences of the new paintings in `apps/shell/src-tauri/resources/art/CREDITS` (Wikimedia Commons, PD-Art).
- Every page, Settings included, is one centred column of `--page-max` (1200px) and the head lines up with it; only the conversation keeps its own reading width. A live check at 1920px fails if any page's column or title edge differs.
- Settings: the stray section button above a section is gone, every section (Servers too) spans the page column with help text capped at 70ch, and in the side list the group labels are small muted 28px labels
  that no longer read as options.
- Settings > Harnesses shows each harness's state as a status square and word instead of pills;
  the Plans list uses the Sessions list's 52px rows, a header hairline and plain ages.
- `features/chat/statusbar.css`: under 720px the composer row's controls keep their width except the
  agent and model chip, which shrinks; the model label truncates with an ellipsis, the context
  meter drops its "context" word (`.ctx-pill .cl`) and the commands button is the `/` key alone.
  Controls stay 32px; wider windows are unchanged.
- `scripts/sizes.mjs`: on the phone pass the session composer row is checked at 320, 390 and 430
  wide: no sideways scroll, no control outside the row, no two controls overlapping, no label past
  its control.
- The desktop updater checks updates against the release signing key.
- The 0.30.0-r2 "crash" left no report in DiagnosticReports: `set_glass` called `request_restart`, Tauri relaunched with `open -n -g` while the old process still held tauri-plugin-single-instance's lock, so the new instance handed over to the dying one and quit. The window is now always built transparent where the choice exists and `set_glass` applies or clears the vibrancy on the main thread (`glass::clear`).
- The default tint is 75%, not ~65%: below 75 the glass contrast test (white or black desktop behind) drops under 4.5:1; lower values stay a user choice.
- The Settings sidebar's "Agent" section reads "Sessions"; `ci.none`, `git.worktree_auto_remove` and `remote.tailnet_ephemeral` are typed booleans and `remote.tailnet` is on/off.
- Web: a session's side panel is three tabs (Changes, Timeline, Context) with flat ledgers: files
  and their diff, the PR and its checks, and the session's context, spend and work. The tend offer
  and outside decisions are one-line notices above the composer; the composer row holds the agent
  and model pickers, a context dot meter and `/ commands`. The head shows the branch and the PR's
  checks. Plan limits stay in the status bar.
- Shell (`web/src/main.tsx`, `app.css`): `.app` is the bench (`--t-bench` when the shell has a
  glass window, else `--t-side`), a 248px `.side`, `.main` as the sheet (1px `--t-line-strong`,
  6px from the edge) and a 26px `.statusbar`. `.top` and `.meta-bar` are one `.head`; pages draw
  tabs, their line and controls into `#head-slot` through `PageHead` (a portal), a second head row
  under 760px. The compact rail, its `sidebar` preference, the palette's Sidebar entries and the
  Appearance row are removed; `SlideNav` and its styles load with Settings only.
- Sheet radius: `--sheet-r` is `--radius-lg`; in the desktop window it is the window's radius less
  the gap (`--win-r`, 16px unless `__SMITHY_SHELL__.radius` says otherwise), so the corners are
  concentric.
- Glass windows (`glass.css`): the bench material is `.app`'s own background, so the sidebar, the
  side panel and the status bar share it and the sheet stays solid; the current row there is
  `--t-sel` at 8% to keep its words at 4.5:1.
- Status bar (`components/shellbar.tsx`, `lib/shellbar.ts`): limits come from
  `GET /v1/usage/limits`, spend from `GET /v1/usage/budget`.
- `GET /v1/usage/limits` (`internal/daemon/usage_limits.go`) returns
  `{agents: [{agent, source, at, windows: [{id, minutes, utilization, resets_at, status}],
  limited_until, turns}]}`, most used first (runs in the last 7 days). Sources: Claude's
  `session_limits` events, merged per window and replayed from the store at start (`source:
  "session"`); `codex app-server` `account/rateLimits/read`, asked at most every 5 minutes
  (`source: "cli"`, `internal/models/codex_limits.go`); a pool account's recorded limit
  (`limited_until`). A window id is `five_hour`, `seven_day`, `month` or `<n>m`; a window past its
  reset is dropped. OpenCode, Pi, Gemini and Cursor report no windows, so they have none.
- `lib/keys.ts`: `keys("mod+K")` writes a shortcut the way the OS does; a test keeps modifier
  glyphs out of every other source file. The handlers already took Ctrl wherever they take ⌘.
- Fonts: `theme/fonts.css` (`@fontsource-variable/geist`, `geist-mono`, OFL 1.1, Latin and Latin
  Extended, `font-display: swap`) is a lazy stylesheet asked for after the first render; the
  first-load budget is unchanged at 36 KB (35.3 KB used).
- Tests: `sidebar.test.ts` covers the new shell, `contrast.test.ts` the bench's hovered and current
  rows in all 18 themes, `fonts.test.ts` the lazy fonts; `scripts/sizes.mjs` walks one sidebar.

## v0.29.0 — 2026-12-04 — Explorer update

### Highlights

- Plans and task files in the TUI now draw markdown in the harness theme.
- Upgrading from a version before v0.28 needs a stop at v0.28 first (`smithy update 0.28.0`, then `smithy update`): releases now ship only the per-platform archives, and the installer and `smithy update` refuse an older version with a message saying so.

### New

- Auto and tend are switches in the TUI and the web. The TUI header shows `auto on|off` next to the tend state and home shows both; clicking the auto chip opens `/auto` (on or off with ←→, enter saves, plus its sources, cap and hours) the way the tend chip opens `/tend`: `u` then enter turns auto on or off, `t` then enter moves tend through off, watch and fix; `/config` switches Auto mode (`auto.enabled`) and Tend the same way. The web header shows them as chips, and Settings > Serve has the same pair. Changes apply live through the daemon. The first time a session opens a PR while tend is off, either front end offers once to set tend to fix (`y` or `n`, then enter, in the TUI); either answer sets `tend.offered` and the offer never comes back. A daemon without the services API hides auto, and the TUI then switches tend through the `tend.daemon` setting as before.
- Auto mode and the daemon's PR tender no longer run unasked: turn them on with `smithy auto on` and `smithy tend watch` or `fix`; `smithy status` shows what runs.
- One project model in the TUI and the web: the project is the folder smithy opened in (its git root), the status bar names it, and home, `/new` and the sessions list show its sessions first. `/projects` (the Projects page on the web) lists every project the daemon knows with session counts and last activity, and switches to one, adds a folder or removes one from the list without touching files. Opening `~/Codes` or any folder of repos lists the repos under it, and `/pr` and `/commits` there first ask which repo.
- Board, Plans, Stats, Decisions, Memory and Automations show this project by default, with an "all projects" switch (`A` in the TUI, the header switch on the web); Usage shows every project with a project filter. Each header says its scope. Home folds other projects' sessions (`a` then enter shows them), the web sidebar names the current project, and the Sessions page opens on it.

- `/plans` in the TUI opens a plan or task with a click, and the wheel moves through the list or the open file.
- `/pr` in the TUI and the web picks any PR of the repo: on a branch with no PR (main, say) it lists the open PRs and the recently merged ones, `p` opens that list from any PR, and `/pr 42` opens PR 42 directly. A picked PR is fetched read-only into smithy's own refs; your branches and files are never touched. The picker, the file, commit and check list and the diff also take mouse clicks and the wheel.
- `/files` in the TUI works with the mouse: click a folder to open it, a file to open it, a tab to switch to it and its × to close it; the wheel scrolls the tree or the file under the pointer. Tabs are drawn as raised chips so they look clickable. The keys work as before.
- `/files` in the TUI and the web opens markdown files (README.md and the like) rendered in your theme; `m` or the rendered / source switch on the tab row shows the source.
- `/commits` in the TUI and the web shows the open session's git history read-only, the way lazygit does: a graph, short hash, branches and tags, subject, author and age, loading more as you scroll (a 10,000-commit repo opens at once). Pick a branch or tag, filter by path or message text, and open a commit to see its message, files and diff with the same keys as `/pr`; from there a line opens in `/files` and `p` goes to the commit's PR. In the TUI a click selects a commit, a second click opens it, and the wheel scrolls.
- `/pr` in the TUI and the web shows the open session's branch read-only, the way lazygit does: branch, base, ahead and behind, the PR's state; every changed file's diff in one scroll with review threads under their line (resolved ones folded); the files, the checks (pass, fail, pending, with their log) and the commits on the left, a commit filtering the diff to itself. Keys as in `/files`: `{ }` file, `[ ]` hunk, `/` and `n` search, `s` split. A diff line opens its file at that line in `/files`, a plan task's PR opens in `/pr` when a session works on it, and a `path:line` in the chat opens in `/files` (`o` on a focused message in the TUI, a click on inline code on the web, `/files path:line` in both). Without the GitHub CLI or a token the branch still shows, with a note saying what is missing.
- `/files` searches every file of the folder (Ctrl+F in the TUI, Ctrl+Shift+F on the web) with the bundled ripgrep and opens a match at its line; sensitive files stay out of the results unless `files.show_sensitive` is on.
- Plans in the harness: `/plans` in the TUI and the Plans page on the web (Work group) list every plan in `~/.smithy/plans`, open one to see its tasks (status, blocked, PR link, blockers) and its spec, and open any task file, its Status, Blocked by and PR lines shown as a header block above the text. Read-only; a plan or file on the web has its own link (`#/plans/<repo>/<plan>/<file>`).
- Markdown on the web (chat replies, plans) now draws headings, *italics*, links, tables, quotes, rules and `[ ]` / `[x]` items. Links open only for http, https and mailto, in a new tab.
- `/files` in the TUI and the web browses the open session's folder, read-only: a tree that loads one folder at a time, files in tabs with syntax highlighting (large files open as fast as small ones), Ctrl+P to jump to a file, M/A/D/U/R marks on changed files and each file's diff, unified or side by side. Binary and very large files show a notice instead, and so do files that may hold secrets (`.env*`, keys, credential files, or anything the secret scanner flags) unless you turn on `files.show_sensitive` in Settings.
- Stats moved into the harness: `/stats` in the TUI (and `smithy stats`, which now opens it) and the Stats page on the web show Overview, Agents, Incoming, Decisions, Done, Activity, Worktrees, Plans, System and History in the harness's own look. The separate stats dashboard is gone; its actions (accept or reject a decision, pause intake, edit settings) live in Decisions, `smithy auto` and Settings.
- Markdown in the TUI (task files on the chat's board; plan views will use the same `kit.Markdown` via TK-149) is drawn in your theme's colours, light or dark, instead of a stock style. Without the `smithy-md` helper it still shows as plain text.
- Agent replies in the TUI chat are drawn as markdown in your theme (headings, **bold**, *italics*, `code`, lists, code blocks). A reply still streaming shows as plain text until it finishes; scrolling stays instant. Without the `smithy-md` helper replies stay plain text.

- README diagrams are SVG only: `docs/flow.svg` shows how use-smithy routes to each skill and how they hand work to each other, and `docs/harness.svg` shows the Auto and Tend daemon services (off by default).

### Fixed

- A plan or task file section with nothing filled in (only `- [ ]` or `- create:  · modify:` placeholders, or nothing) shows a dimmed "(empty)" under its heading in the TUI and the web, instead of looking broken.
- Started in a folder with no session yet, `/files`, `/pr` and `/commits` in the TUI show that folder, and a new chat starts there by default, instead of the daemon's default project.
- Markdown headings in the TUI no longer show their `##` markers: they are bold, in the accent colour for the second level and stronger text below it.
- Stats → Plans counts the todo tasks still waiting on a blocker in its blocked column (it always showed 0).
- Going back from `/files` to `/pr` on the web keeps your place: the same line, scroll, commit and layout.
- A `path:line` in a chat reply opens in `/files` on the web when it names a file the session worked on, also outside inline code.
- `/pr` no longer waits on a slow GitHub: it shows the branch at once and says the PR will show when GitHub answers.
- Opening a task file from the TUI board no longer waits on the markdown helper: the text shows at once and turns into markdown when it is drawn.
- `smithy pr create` stops a push that hangs after 10 minutes, or at Ctrl+C.
- A folder search that hangs stops after 20 seconds (or when you close it) and says so, in the TUI and the web.
- On the web, a view that cannot load (the daemon is down, the network is gone) says what happened and how to retry instead of a blank page, and a slow `/files` or `/pr` shows "Opening…".
- A setting change on the web shows at once and goes back, with the error, when it cannot be saved.
- `/pr` without GitHub diffs against origin/main (or master) when the branch has no other base, and says so when there is no base at all instead of showing every file as added.
- Empty never counts as green: a PR with no checks yet, checks still queued, only skipped checks, a required check of its base that hasn't reported, or a push under 90 seconds old is `pending` (`pending: no checks yet`) in `smithy verify`, `smithy wait`, tend and the warden, and `smithy pr merge` (and workflow merge steps) refuse to merge it. A test command that ran no test, a scan with nothing to scan, an empty task list or batch and a doctor run with no checks no longer read as passed or done.
- A repo with no CI can opt in with `smithy config set --repo ci.none true` (or in Settings): verify, wait and `smithy pr merge` then take a fresh passing test receipt for the PR's head commit as green, and stay pending without one. Off by default.
- In the light theme, markdown tables keep visible lines on any terminal background, and inline code is readable on a clearly different background.
- The smithy binary is smaller: markdown in the TUI is now drawn by a small `smithy-md` helper that installs and updates next to smithy. Without it markdown shows as plain text.

### Details

- tend: no in-chat `tend auto` loop; autonomous mode is `smithy auto on` / `smithy auto serve` (`tend auto once <dir>` stays for serve's sessions), and with `tend.daemon` off the skill offers once to run `smithy tend fix`. Getting a PR green lives only in tend's `references/PR.md`; smelt's ship points to it (with a fallback without tend). warden takes an `auto-*` dir's yes from `smithy auto on`/`serve` (TK-162).
- web: `lib/services.ts` reads `GET /v1/services` and switches through `PUT /v1/auto` and `PUT /v1/tend` (a 404 hides the controls, a refused change is put back); `components/services.tsx` holds the chips and the one-time offer (Sephiro Toggle and SegmentedControl, 32px). New setting `tend.offered` (bool, default false). `api.Services` joins the generated web types. vite 8.4.1.
- Auto mode and the daemon tender are off by default with explicit switches (TK-159): `smithy auto on|off` sets `auto.enabled` (user settings; the daemon's auto loop polls and launches only while it is on, from its next tick; `auto.paused` stays a hold on launches while on), `smithy auto serve` turns it on, and `smithy tend off|watch|fix` sets `tend.daemon`, whose default is now `off` instead of `fix`. New routes `GET /v1/services`, `PUT /v1/auto` and `PUT /v1/tend`; `smithy status` and `smithy doctor` print the services one line each, daemon or not.
- Projects: `GET /v1/projects` (and its POST and DELETE answers) adds `known` (`api.Known`: dir, name, sessions, last, saved, git, parent, repos), built by `knownProjects` from the saved projects (pinned), the folders local TUIs registered (recent, in memory) and the git roots (`daemon.ProjectRoot`) of sessions not archived; a known non-git folder with repos one level down (`ChildRepos`) is their `parent` and counts their sessions. `DELETE /v1/projects` also records the folder in `hidden` (projects.json) and drops its registered folders, so it leaves `known` and, without a session there, `?dir=` reads (403); adding it or a local TUI registering it again unhides it. Remote clients still read only folders the daemon already knows. Scope: `?dir=<project>` on `/v1/stats`, `/v1/plans`, `/v1/workflows`, `/v1/schedules`, `/v1/cron` and `/v1/usage` narrows them (`daemon/scope.go`: repo names, task dirs, worktrees, the project's sessions and their events; workflows with no `dir` stay), 403 for a folder the daemon does not know; `/v1/tasks?all=1` gathers every known repo's lists and a parent's board its repos'. Clients pass it with `api.InProject(ctx, dir)`; the TUI's `allProj` (A) and `usageProj` choose it, the web's `lib/scope` (`smithy.dir`, `smithy.scope`) and `components/scope`. TUI: `chatView.projDir`, `switchProject`, `/projects` (`projManage`) and the repo picker (`projRepo`, `gitRoot()`); web: lazy `screens/projects.tsx`, `nestKnown`, `currentOf`.

- Folder reads are limited to known folders: session id `-` with `?dir=` serves only a session's folder, a saved project, a folder a local TUI registered, or a subfolder of one (after symlinks); anything else is 403 `errUnknownFolder`. `POST /v1/folders` registers the TUI's folder in memory and logs it; it answers 403 unless the Host is loopback and the connection is loopback or the Unix socket, so a tailnet client cannot add folders. The TUI calls it on start (`registerFolder`).
- `/commits` reads through `viewRoot()` too, and its daemon routes through `sessionDir(r)`, so with no session it shows the chat's folder.
- TUI `/plans` mouse: `plansRows` is the box `plansBox` lays over the screen; `plansClick` maps a click on a table row to the plan or task and `plansWheel` sends three arrow keys a notch.
- web `/pr` picker: a PRs button (32px) and `needsPick` open the list from `loadPRs`; a choice reloads with `prQuery`'s `number`.
- TUI `/pr` picker (`chat_prpick.go`): `prState.number` is the picked PR (0 the branch) and rides on every `prFetch` (`PROf` when the client has `prPickAPI`); a branch view with no PR, no notice and GitHub reachable opens `prPick` once per `/pr`; `prClick`/`prWheel` map the mouse through `boxOrigin`.
- PR picker: daemon `GET /v1/sessions/{id}/prs` lists the origin repo's open PRs (30) then recently merged ones (10) through `ghx.PRs` (gh, or the token API); `GET /pr?number=N` reviews PR N whatever the folder is on: `git fetch --no-tags --no-write-fetch-head origin +refs/pull/N/head:refs/smithy/pr/N +refs/heads/<base>:refs/smithy/pr/N-base` (no prompt, 60 s cap), diffed from their merge-base (for a merged PR, from before the merge); branches, remote-tracking refs and the worktree are untouched (`TestPRViewByNumberFetchesIntoSmithyRefsOnly`). `Changes.List` is the test seam; `api.Client.PRs` and `PROf` read them.
- TUI mouse in `/files` (`chat_files_mouse.go`): `boxOrigin` is `overBox`'s placement, which `filesBox` records with the tree width and body rows; `filesTabRow` records each tab's, ×'s and markdown switch's cells (`paneHit`); `filesClick` and `filesWheel` map clicks and the wheel through them.
- web `/files`: a markdown tab (`isMd`) opens rendered with `Md` from its first chunk and a Source / Rendered button beside Diff; a `path:line` jump opens the source.
- TUI `/files`: a `.md`/`.markdown` tab reads its first 2000 lines and draws them with `kit.Markdown` at the pane width off the UI loop (`fileMDMsg`); `m` toggles rendered and source, a `path:line` jump opens the source, and a longer file says only its head is rendered.
- `tasks.MarkEmpty` replaces a section holding only blank lines, empty list or check items or label-only items (`- create:  · modify:`) with `> (empty)` (a quote, muted in both renderers); a heading followed by a deeper one and fenced code are left alone. The daemon applies it to plan file `text`/`body` and the plan `spec`; the TUI board to the task file it reads.
- Files and PR endpoints accept the session id `-` with `?dir=` (a clean absolute path to an existing directory other than `/`, symlinks resolved): a client with no session reads its own folder. `api.Folder(dir)` builds that id; the TUI's `viewRoot()` is the open session or `api.Folder(m.dir)` and feeds `/files` and `/pr` (and is what `/commits` should call). The new-session project modal preselects the chat's folder, not the daemon's default project.
- `smithy-md --theme` drops glamour's `## ` heading prefixes: H2 to H6 are bold, H2 in `accent`, H3 in `strong`, the rest in `text`; `Text.Color` is no longer set so headings keep their own colour (`TestThemeHeadingsHaveNoHashes`).
- Commit log (TK-157): daemon `GET /v1/sessions/{id}/commits?ref=&path=&q=&skip=&limit=` (`git log --graph`, 100 a page, at most 500, `more` when another follows; `ref` resolved with `rev-parse --verify --end-of-options` before it reaches log, `path` through the explorer's `localPath` as a literal pathspec, `q` a case-insensitive fixed-string `--grep`), `GET /commits/refs` (`for-each-ref`: local, remote, tags) and `GET /commit?sha=` (`show`: full message, refs, files via `changedFiles`; `pr` from a merge or squash subject, `pr_url` from origin's GitHub repo (`remote get-url origin`), `session_pr` when it is the session PR's number or between the PR's base (from the cached GitHub PR data; origin/HEAD without it) and HEAD). Git runs only log, show, diff, for-each-ref, rev-parse and `remote get-url`, under the request's context capped at `gitTimeout` (20s, `gitOutCtx`); `TestViewEndpointsLeakNoGoroutines` reads the new routes, `TestCommitsFirstPageOfALargeRepoIsFast` holds a 10k-commit repo's first page under 300 ms. A commit's diff is `/pr/diff?commit=`. TUI `chat_commits.go` opens a commit as a `prState` with `fixed` (message rows, no branch, PR or commits list), so the diff, keys and `/files` jump are `/pr`'s; its mouse handling stays in `commitsClick`/`commitsWheel`. Web `features/commits/log.tsx` (lazy, with `lib/commits.ts`) opens a commit as a `pr` tool with `sha`; the size check seeds a git repo and measures `/commits` and a commit. The rail's diff rules and New session's options rules move from `app.css` to `components/rail.css` and `features/chat/newsession.css`, loaded with them: first load 36280 of 36864 bytes (was 36700).
- Docs coherence (v0.29 audit): the glossary, harness guide and settings reference list Stats, Plans, `/files`, `/pr`, the ⌥⇧0 jump, folder search, `ci.none`, `files.show_sensitive` and `daemon.socket`; the removed `--no-anim` flag and "Plans reader" are gone from docs and help text; ADRs 0010, 0011, 0012, 0013 and 0017 are marked superseded in part by 0020.
- `internal/auto` tests that call `Server.Cycle` directly wait for its background notification flush (`sv.flushes`) in cleanup; the flush wrote `notify.json` under `$SMITHY_HOME` after the test returned, into the temp home being removed or the next test's home, so `TestSpendCapSetting` and its neighbours failed with `TempDir RemoveAll cleanup: directory not empty`. The diagnostic that found it is removed.
- web: `@zovaris/sephiro` 1.6.6 makes the dialog close button and the other small icon buttons 32px at the source, so the local `.fx-dialog .sph-dialog__close` size override in `explorer.css` is removed; `@tanstack/virtual-core` 3.19.17.
- `ci.none` (default false, repo or user settings): `gitx.WithNoCI` replaces the check summary with `ReceiptPasses` (a `.smelt/receipts.jsonl` entry on head with exit 0, a clean tree and no `no_tests`) in verify, `pr merge` and `wait pr:`; no such receipt is `pending: ci.none: no passing test receipt for head <sha>` (TK-155).
- Empty is not green (TK-155): `gitx.Evaluate(rollup, required)` is the one check summary. Zero checks give `none` ("no checks yet"), queued or `IN_PROGRESS`/`EXPECTED`/`REQUESTED` checks give `pending`, skipped or neutral only gives `none` unless every required check is present and passing, and a required check missing from the rollup gives `pending`. Required checks come from `ghx.RequiredChecks` (the branch endpoint's protection plus `rules/branches`, readable without admin). `gitx.InGrace` keeps a green read `pending` for `gitx.Grace` (90 s) after the push, dated by the head's committer time, the `origin/<branch>` reflog and, in `smithy wait`, when the wait saw the head change. `smithy verify` prints `pending: <why>` (the `.github/workflows` rule that let `none` pass without CI is gone); `smithy pr-state` adds `why`, and `none` maps to `wait`, never `done`; `smithy pr merge` and workflow `github` merge steps (now run through it) refuse anything not green. `smithy wait`: skipped-only checks are `none`, the heartbeat's `no-ci` line names why, `branch:` reports `skipped` instead of `success` when every run was skipped, and a batch with no items is an error, not all final. `smithy receipt run` marks a run whose runner reported no tests (`no_tests`, state `no tests ran`) and exits 1; `check-red` ignores it as the green half. `smithy scan` exits 3 when there is nothing to scan. `smithy tasks` shows `no tasks` instead of `0/0 done`; `smithy doctor` needs one check that ran for `ready`; stats count a `pr_open` card without green CI as CI running, not ready, and its Review PR hint is `smithy pr merge` (the gated merge), not `gh pr merge`. `smithy scan` has no programmatic callers (not `smithy commit`, hooks, workflows or `tests/run.sh`); the smelt ship and warden worker-brief steps say what exit 3 means.
- PR viewer (TK-147): daemon `GET /v1/sessions/{id}/pr` (git: branch, base `origin/<PR base>` else origin's default, merge-base, or for a merged PR the merge-base with its merge commit's first parent; ahead/behind, up to 500 commits, up to 3000 files with status and counts; `?commit=` lists one commit's files) and `GET /pr/diff?base=&head=&commit=&offset=&limit=` (20 files' diffs a page, at most 100, renames diffed against the old path, sensitive files hidden as in the explorer). GitHub (`ghx.PRForBranch`, `PRView` now with title, merge commit and check links, `ghx.PRThreads` paging threads 100 at a time) is read through gh or the token API and cached per folder and branch with the Changes intervals (`Changes.Review`; a `--demo` daemon caches with the same defaults); `?refresh=1` asks again after `GHGap`. TUI `chat_pr.go` and web `features/pr/viewer.tsx` (lazy, with `features/files/tool.tsx`) draw rows from the same layout (`lib/pr.ts` `rows`); the TUI explorer's diff rows now go through shared `diffLine`/`splitLine`. Session tools open through one `smithy:tool` window event (`lib/jump.ts`), so the shell keeps no explorer state (first load 36032 of 36864 bytes gzip). The size check measures `/files`, its search and `/pr`; the dialog close button is 32px there.
- Folder search (TK-147): `GET /v1/sessions/{id}/files/search?q=` runs `search.Run` (bundled `rg` via `search.FindRg`, else git ls-files, else a walk) with literal text, smart case, 500 matches at most, and drops matches in files `sensitive` flags (counted in `hidden`).
- Themed markdown: `Palette.TableRule` (`kit.Theme.Dim`) colours table separators by tinting glamour's `│ ─ ┼` strings, which carry no colour of their own; inline code is drawn in `Strong` on `Border` (was accent on `Focus`, 3.4:1 in steel light), at least 4.5:1 in every theme, held by `TestMarkdownContrast`.
- `smithy-md --theme <json>` recolours glamour's dark or light style with the harness palette (accent, text tiers, info, code background, rule; true-colour code blocks). `mdrender.RenderTheme` passes `kit.Theme.MarkdownPalette()`; `kit.Markdown` is the one TUI entry point (ascii without colour or Unicode, stock style when the helper predates `--theme`, source when it is missing) and drops OSC 8 links. The chat board's task file uses it (`infoPanel.md`). The web's `.md` already draws from the `--t-*` tokens (TK-150).
- daemon: `GET /v1/plans`, `GET /v1/plans/{repo}/{plan}` and `GET /v1/plans/{repo}/{plan}/{file}` (spec.md or a task file, 1 MiB cap) read `layout.PlansHome()`; each name must be one non-hidden path element, so nothing outside the plans folder is reachable. `TaskCard` gains `pr_url` (the PR when it is an http(s) link) and `blocked`; `tasks.Read` loads a dir without remembering it. `smithy daemon --demo` serves the demo world's plans. Types in `api.gen.ts` (TK-149).
- TUI: `/plans` overlay (`chat_plans.go`) with list, plan and file levels; files are drawn off the UI loop with `kit.Markdown` at the box width. Plans joins `navGroups` (Work) (TK-149).
- web: `screens/plans.tsx` reads what to show from the address (`lib/plans.ts` `plansAt`); `PAGES` derives from the navigation; the tenth nav item takes Alt+Shift+0. `components/md.tsx` adds headings, italics, links (`safeHref`: http, https, mailto only; `rel="noopener noreferrer"`), tables with alignment, quotes, rules and task items; its new rules live in `md.css`, loaded with the component, so the first load stays in budget. `sizes.mjs` measures `#/plans`, a plan and a task file (TK-149).
- Plan files: `tasks.Header` splits a task file's `# ` title, the `Key: value` lines right under it and the body; `PlanFile` carries `title`, `fields` and `body`, and the TUI and web draw the fields as a block (status toned, an http(s) value as a link) above the markdown body (TK-149).
- v0.29 review (TK-156): `ghx.Run` and `ghx.Exec` stop every git and gh run after `ghx.Timeout` (5 min); `search.Options.Ctx` kills rg and stops the scan; `/files/search` runs under the request's context capped at 20s and returns `notice`; `prBase` falls back to `origin/main` then `origin/master` and `PRView.Notice` names a missing base; the TUI board renders task files in a `taskMDMsg` cmd (`TestBoardTaskFileHangingHelperNeverBlocks`); `gitx.gitPush` runs under `PushTimeout` (10 min) and Ctrl+C; `Changes.review` waits `ReviewWait` (8s) for GitHub, then answers without the PR while the read finishes in the background (one read per branch at a time). `TestViewEndpointsLeakNoGoroutines` reads every view endpoint with a hanging `rg` and `smithy-md` and with abandoned requests and checks the goroutine count returns to its baseline; `TestMarkdownHangingHelperNeverFreezesTheChat` checks the chat never runs the helper on the UI loop.
- web (TK-156): `lib/auth.api` turns a failed fetch into one "daemon is not reachable" message; `components/boundary.tsx` catches a view that fails to load or draw; a slash command whose chunk cannot load shows the same message in the app; a pick in Settings reverts on failure; `PRAt` on the `/pr` tool carries cursor, scroll, commit and layout through `/files`; `md.tsx` links plain-text `path:line` only when `knownPath` finds it among the paths the session's tools named (`sessionPaths`).
- Tests (TK-156): the replay test counts entries `foldAll` copies (`copied`) instead of timing 1k against 10k sessions, which flaked under load; chat times (`since`, turn start, status notes) come from the chat's clock, so `TestChatGolden` no longer depends on how long it runs.
- web: `intent` moves from `lib/parity` to `lib/commands`; `parity` is in the first load, and through `intent` it pulled the whole command table in (first load 36885 to 36009 bytes gzip of 36864, after the TK-146 merge).
- File explorer (TK-146): daemon `GET /v1/sessions/{id}/files` (one level, at most 10,000 entries), `/file` (an offset/limit window of lines plus the total, highlighted spans with `hl=1`; over 64 MB or binary gives a notice), `/files/marks` (`git status --porcelain -z`), `/files/diff` (`git diff HEAD`, `--no-index` for untracked) and `/files/find` (fuzzy over `git ls-files -co --exclude-standard`, cached 10 s). Every route is a GET; paths go through `filepath.IsLocal` and `os.Root`, so `..`, absolute paths and symlinks out of the session folder are refused, and git gets `:(literal)` pathspecs. Highlighting runs in `smithy-md --code NAME` (Chroma, ADR 0021) through `mdrender.Highlight`, returning classed spans the TUI and web color from the theme; any error shows plain text. TUI keys: `{`/`}` tabs, `[`/`]` hunks, `s` split diff, `/` and `n`/`N` search (the loaded window), a footer per view. Web rows are virtualized with `useRows`; the explorer is a lazy chunk. Sensitive files stay listed but `/file` and `/files/diff` return `hidden` and a notice instead of content: by name (`.env*`, `*.pem`, `*.key`, `*.p12`/`.pfx`/`.jks`, `id_*`, `credentials`, `.netrc`, `.git-credentials`, `.npmrc`, `.pypirc`, `.htpasswd`, `auth.json`), or when `proof.Secret` flags the file's first MB, the requested window or the diff. `files.show_sensitive` (default false, Settings → Agent) turns this off for every client.
- Stats in the harness (TK-148): the snapshot and its views moved from `internal/tui/stats` to `internal/stats` (standard library only), which shapes each view into a table (`stats.Build`); the daemon serves it at `GET /v1/stats` (the questions it holds open Decisions; `smithy daemon --demo` serves the demo world) and `api.Client.Stats` reads it. The TUI's `/stats` box and the web's `#/stats` page render the same rows; `smithy stats` runs `smithy chat --stats`. The serve view moved to `internal/tui/serveview`; the old dashboard (`internal/tui/stats`, its `--demo` and `--no-anim`) is deleted. Plans stays a one-row-per-task-list table; TK-149 owns plans.
- TUI chat markdown (TK-150): finished agent replies render through `kit.MarkdownBatch`, cached by (content hash, text width, theme) in `mdCache`, off the UI goroutine. Opening a chat renders all its replies in one `smithy-md --batch` run (stdin a JSON array of documents, stdout a JSON array of renders); a resize or theme change renders the visible replies first and the rest in one batch 300 ms after it settles; scrolling only reads the cache. `mdrender.Runs` counts helper runs. Apple M1, real helper: 500 replies open in one run, 0.41 s; a scrolled frame 1.6 ms with no run; one finished reply 15 ms (`BenchmarkChatMarkdown`; `TestMarkdown*` prove one batch on open, zero renders on scroll, one render per finished reply).
- Releases drop the v0.28 transition assets (`smithy-<os>-<arch>.gz`, `smithy-windows-amd64.exe`, `smithy-rg-*`, `ripgrep-LICENSE.txt`): `scripts/release-build.sh` writes the five archives, `smithy-skills.tar.gz` and `checksums.txt`. `install.sh` loses the loose-asset path and exits 3 when `checksums.txt` lists no archive; `smithy update <pin>` refuses a pin before 0.28 (exit 2) before downloading anything (ADR 0015).

## v0.28.0 — 2026-12-03 — Optimization update

### Highlights

- Upgrading from a version before v0.27 now needs a stop at v0.27 first: the code that moved old settings, installs, workflow files and plaintext keys forward is gone.

### New

- Custom API providers: any service that speaks the OpenAI or Anthropic API becomes an API agent of its own (`api:<name>/<model>`), next to the built-in ones in Settings → Agents and the TUI picker, and usable in model roles and fallback chains. Add, edit and remove one on the web, and Test connection lists its models without spending a token. See [docs/model-roles.md](docs/model-roles.md#custom-providers).
- `smithy config set daemon.socket true` makes the background daemon also listen on a Unix socket (`~/.smithy/daemon.sock`, owner-only); the TUI on this machine connects through it and falls back to the port. Off by default, skipped on Windows.

### Fixed

- Web and TUI chat sessions and `/btw` on an API agent now follow the role's fallback chain: a rejected key, no credit, a lasting rate limit or no stored key moves the turn to the next entry, and the session shows the agent and model that answered.
- Each release has one download per platform (`smithy-<os>-<arch>.tar.gz`, a compressed `.zip` on Windows) holding smithy and its helpers, instead of about 20 loose files; install and `smithy update` fetch and check that one archive.
- A repo's `.smithy/config.json` can no longer point your stored keys at another host: every `provider.*` setting (a claude CLI gateway's url and harness too), `decide.url` and every `*.key_env` are read from your own settings only; a repo's copy is ignored with a warning and `smithy config set --repo` refuses them.
- The smithy binary is smaller: markdown in the TUI Plans reader is now drawn by a small `smithy-md` helper that installs and updates next to smithy. Without it the reader shows plain markdown.
- An idle daemon does almost no work: it no longer rereads every session's folder, re-encodes live events or wakes every second to check for answers.
- The TUI chat draws as fast with 10,000 sessions as with 1,000, and the daemon lists sessions in a few milliseconds instead of tens.
- The web app stays smooth with long chats and many sessions: the chat and the sidebar's session list draw only the rows on screen once they pass 150.
- The web app opens a daemon with 10,000 sessions in seconds instead of minutes: loading the session history no longer slows down with every session it holds.

### Details

- One shared helper each instead of local copies: `fsx.WriteAtomic` (temp file plus rename; auto, usage, workflow, pool, config, and agent config injection, which was not atomic before), `fsx.Exists`/`fsx.IsDir`, `text.Clip` (runes, ends in …; guard prompts no longer cut a multi-byte character), `text.Cut` and `text.FirstLine`. The workflow output cap keeps its own `clip` (fixed size and note). Removed code only tests used (`Theme.Plate`, `Theme.LoadingField`, `frameGlyphs`; `applySolution` moved into the bench test) and `web/bun.lock` (CI installs with `npm ci`).
- One build (ADR 0020, supersedes 0014): the `harness` build tag, the `!harness` stubs, help's "(harness build)" marks and the "needs the harness build" messages are gone; `go build ./cmd/smithy` and the checkout launcher build what the release ships (release adds only `grpcnotrace`). CI vets, lints and tests once.
- daemon: the events tail also compares the file itself (`os.SameFile`), so a rotation to a new file of the same size and time is no longer skipped (`TestTailReadsARotationWithTheSameSizeAndTime`).
- web: the session backlog replays in one pass (`foldAll`: each map, list and turn copied once, the order rebuilt once) instead of copying the whole store per event; single live events fold as before. First render in Chromium with 1k sessions went from 1.1 s to 0.3 s and with 10k from 127 s (one long task) to 2.3 s. Equivalence and 10k/1k scaling tests in `web/src/lib/store.test.ts`.
- Release builds use gRPC's `grpcnotrace` tag, dropping its unused debug tracing (and `html/template`) from the binary.
- TUI: the session counts, parent map and home-screen recent list are kept in `listMemo` until a session changes, and the open session is found through the id index, so a frame no longer scans every session. A frame at 10k sessions went from 2.6 ms to 0.55 ms (same as 1k); `TestChatStaysFastWithTenThousandSessions` and `TestSessionsPanelPagesTenThousand` now allow 3x, down from 5x. Link updates now refresh the agents panel's rows.
- TUI tests: `TestChatStaysFastWithTenThousandSessions` and `TestSessionsPanelPagesTenThousand` count heap allocations instead of timing, so a busy machine no longer fails them; same bounds (frame and paging 3x, ingest 15x from 1k to 10k sessions). Wall-clock numbers stay in `BenchmarkChatFrame1k`/`10k`.
- config: `RepoFile` asks git once per folder for 2 s instead of on every read (three `git` runs, about 25 ms, per setting); `config.Get` went from about 25 ms to 10 µs, which took most of the time of every `GET /v1/sessions`.
- daemon: `GET /v1/sessions?limit=` sorts pointers and copies only the page (10k sessions: 55 ms to 2.4 ms); start replays the event log through `store.Each` row by row instead of loading it whole (10k sessions: 65 MB to 38 MB allocated). Benchmarks in `internal/daemon/scale_test.go`.
- Removed `smithy schedule` and `/schedules` (use `smithy cron` and `/cron`), `smithy config migrate` and the automatic move of `~/.agents` (pre-0.8), the repo's old `.agents/config.json`, the old `tasks add [dir] "<title>"` argument order and the old `tui.reduce_motion` setting name (use `ui.reduce_motion`).
- `install.sh` no longer moves or removes a pre-0.21 `~/.smithy/bin`, and `--harness`/`--skills` are no longer accepted; `smithy cleanup` and `smithy uninstall` no longer look in `~/.smithy/bin`.
- Workflow files with the pre-schedules `schedule`/`webhook` fields are no longer migrated, and a plaintext `auth.json` from before v0.22 is refused instead of sealed in place.
- wait: a batch card changed in the same millisecond the wait started now wakes it (stamps are in milliseconds; `>` missed it and `TestBatchWatcherWakesOnDeadWorker` flaked).
- Removed the old SSE endpoint `GET /v1/events` (TK-135, ADR 0018): the web app, the TUI and `smithy attach` follow events only over the live channel `/v1/live`. The web's SSE fallback (`lib/sse.ts`, `?transport=sse`) and the Go client's SSE reader are gone. A saved server's live channel now goes through this daemon's `/v1/servers/<name>` proxy (`?token=` moved into the header, foreign origins refused) instead of falling back to SSE.
- `cmd/smithy-md` renders markdown with glamour; `cmd/smithy` no longer links glamour (its `text/template` use kept every exported method alive): release-style build (`-tags harness,grpcnotrace -trimpath -ldflags "-s -w"`, darwin/arm64) 96.8 MB to 60.0 MB, 91.2 MB without `grpcnotrace`; `smithy-md` is 11.7 MB (3.9 MB gzipped). The release builds, gzips, checksums and attests `smithy-md-<os>-<arch>` per platform; `install.sh` installs it next to smithy like ripgrep (one `helper` function for both; on Windows both are also copied next to `smithy.exe`, so they are found there). `internal/mdrender` runs it with a 5 s timeout and 8 MB output cap, `SMITHY_MD` overrides it, and `smithy doctor` reports it (ADR 0009 amendment).
- daemon (TK-138): the changes panel no longer runs `git diff` (and the gh lookup) every 20 s for every session. Each live session is read once at start, then when it is kicked (a tool ran, a turn started or ended) and on the 20 s tick only while it is working or waiting on you. 5 idle sessions over 20 ticks: 105 folder reads to 5 (`TestChangesSkipIdleSessionsAndRefreshOnKick`).
- live: each topic's ring of 1000 events is circular and keeps every event encoded once (the envelope written around the data's bytes, identical to `json.Marshal`), so a publish no longer shifts the ring or encodes twice, and a resume or a backlog from the ring sends the stored bytes. Full ring with one subscriber: publish 14-35 µs to 1.1 µs; resume of 1000 events 4.1 ms, 761 KB, 3007 allocs to 0.07 ms, 25 KB, 7 allocs (`BenchmarkPublishFullRing`, `BenchmarkResumeFullRing`).
- daemon: events go to the live channel as stored. `cleanCodexEvent` (the server lock, a JSON decode and two regexps per Codex event on every publish and replay) and `codexLegacyReply` (run on every Codex reply at each start) are gone: since v0.27 a Codex turn writes no `session_text` and takes its reply from `--output-last-message`, so nothing current needs them. Codex sessions recorded before v0.27 show their raw CLI log again. Events backlog of 1200 Codex events: 2.0 ms, 1.23 MB, 15.6k allocs to 0.85 ms, 0.87 MB, 10.8k allocs (`BenchmarkEventsBacklog`).
- daemon: `GET /v1/decisions/{id}?wait=<duration>` (at most 1 min) holds the reply until the decision is answered; the MCP ask tool and `smithy guard` (through `daemon.Asker.Outcome`) wait 25 s per request instead of asking every 2 s and 1 s, so a 10 min wait is about 23 requests instead of 600 (guard) or 300 (ask), and the answer arrives as it lands, not up to a poll later (`TestOutcomeWaitsOnTheAnswer`: one request, back 300 ms after the answer). The events tails read a file only when its size or time moved: an idle tick on a 1 MB log went from 55 µs, 71 KB (a store query and a hash of the first line) to 1.9 µs, 304 B, one stat (`BenchmarkTailIdle`).
- web: the background tasks panel and an opened task's output no longer poll `/v1/jobs` every 3 s and 2 s when they mount before the live socket loads (that poll never stopped once started); they subscribe through `withSock` (`lib/ready.ts`) as soon as the socket is up. `/btw` waits for the socket instead of a held `wait: true` reply. The live socket is the web's only transport (ADR 0018); `screens/setup.tsx` and `features/chat/slash.ts` had no polling left.
- daemon: the sessions' newest-first order is kept between requests; a request checks it in one pass and sorts again only when a session was added or moved. `GET /v1/sessions?limit=50`: 10k sessions 1.85 ms to 0.18 ms, 1k 0.15 ms to 0.06 ms; the whole list at 10k 8.9 ms to 7.3 ms (`BenchmarkListSessionsPage10k`, `TestSortedSessionsFollowUpdatesAndNewSessions`).
- Role fallback for API entries (TK-143): one rule, `roleChain.walk`, runs a turn along the chain for both daemon runners; `apiRunner` now takes `SetRole` (it had none, so sessions and `/btw` on an `api:` primary never moved on) and can move to an API or a CLI entry. `roles.StatusFailover` is the one HTTP status mapping, used by `agents.APIFailover` and by `roles.Failover` for an `api:` entry's `smithy agent: HTTP nnn` log line (a CLI runner moving onto an API entry). A role session or `/btw` whose first API entry has no key (`agents.ErrNoKey`) starts on the next one (`Server.chainRunner`). `smithy agent --bg --role` on an API primary no longer pins the supervisor to `--backend api --model <first>`, so the detached run walks the chain. The web reads an API session's model from its `api:<provider>/<model>` agent.
- Release assets: `scripts/release-build.sh` (run by `release.yml`, runnable locally with `SMITHY_TARGETS`) packs `smithy`, `smithy-md`, `rg`, `LICENSE` and `ripgrep-LICENSE.txt` per platform into `smithy-<os>-<arch>.tar.gz` / `smithy-windows-amd64.zip`; `scripts/fetch-ripgrep.sh` now writes raw `rg` per platform. `install.sh` downloads `checksums.txt`, then the archive, checks and attests it, unpacks it (refuses one without smithy, skips a missing helper with one line), and falls back to the loose `.gz` assets for releases before v0.28. Transition: v0.28 also publishes the loose `smithy-<os>-<arch>.gz` (`.exe`), `smithy-rg-*` and `ripgrep-LICENSE.txt` that v0.27's install.sh fetches; **v0.29: delete the marked block in `scripts/release-build.sh`** (ADR 0015 amendment). Darwin/arm64 archive 21.8 MB; Windows zip 23.2 MB instead of a 63 MB raw `.exe`.
- Release titles carry the version's topic from its CHANGELOG heading (`v0.28.0: Optimization update`).
- `provider.<name>.protocol` (`openai` | `anthropic`) and `provider.<name>.models` settings; the built-in API providers are presets of the same `apiloop.ProviderInfo` (base URL + protocol), and `provider.New` picks the official SDK client by protocol. Custom providers are read only from the user's settings file. Models come from the endpoint's `/models`, else the manual list; `POST /v1/providers/{name}/test` probes `/models` with no fallback. An API entry in a role chain now fails over on 401/403 (auth), 402 (quota) and an exhausted 429. The web's custom providers moved from Model roles to Settings → Agents.

## v0.27.0 — 2026-12-03

### Highlights

- Memory mode: every agent smithy launches shares one memory of facts about you and the project. Agents search and save it, and you review it in `/memory` or on the web Memory page. Agents can only propose memories about you; you approve them.
- The web app's buttons, inputs, notices, section headers and the activity heatmap now come from the Sephiro design system, so every page looks and behaves the same. Removing a key, a server or a memory and denying a question show in red.

### New

- Web Settings lists its sections under five headings: Agents & models, Interface, Automation, Connections and System. Section links stay the same.
- One navigation for the web and the TUI, in four groups: Work (Sessions, Decisions, Board), Watch (Usage, Bench), Automate (Automations, Memory), Configure (Settings). The web's sidebar shows each page's name, a phone gets a bottom tab bar with labels, and the TUI palette has the same items under Go to. [docs/GLOSSARY.md](docs/GLOSSARY.md) lists the words and keys.
- The web's Agents page is now Usage, and the agents not set up come first, each with its install command and a Copy button; old `#/agents` links land there.
- `/decisions`, `/bench` and `/automations` in the TUI chat (Bench opens the web page; Automations opens Workflows until it gets its own view).

- Runnable suggestions: when an agent writes a command in a ```` ```bash run ```` block, the web shows it as a normal code block with a Run button next to Copy (Edit and Dismiss on hover), and the TUI adds a hint (up, then enter run, e edit, x dismiss). Nothing runs until you choose; the run shows in the chat and its result goes back to the agent.
- Agents run tests, builds and other long commands with `task_run` and keep working. When the command ends, a short result (for example only the failing tests with file:line and the error) arrives in the session as a message; `task_output` shows the full output. Every harness smithy runs gets it.
- Split view: two chats side by side, each with its own composer. On the web (1100 px and wider) open a session in the other pane from a sidebar session's right-click menu, by dragging it in, or with "Open in split" in the palette; ⌥1 and ⌥2 move focus, the divider remembers its place and the side panel follows the focused pane. In the TUI (160 columns and wider) press `|` on a session in the agents panel (tab), alt+1 and alt+2 to switch, ctrl+x to close the focused pane.
- Pin a memory (`smithy memory pin <id>`, `p` in `/memory`, Pin on the web Memory page) so every agent always gets it. The rest of the memory block now favours what fits the session (its first message, repo, branch and changed files) over what was simply used most, and ends with an index of every saved topic.
- `smithy memory` lists, searches, adds, edits and forgets memories and approves proposals. `export` and `import` move them as markdown, one file per scope, and `import-claude` copies Claude Code's auto memory for a repo.
- Background tasks: `!&cmd` (or the composer's Background button on the web) runs a shell command in the background, and a `!cmd` still running after 30 seconds moves there on its own (`shell.background_after`). Long agent shell commands do the same. `/tasks` (ctrl+t) in the TUI and a sidebar section on the web list them, show their output as it comes and stop them. They keep running when you close the TUI or the browser, and you get a notice when one ends.

- Cron: `/cron` in the TUI, the Cron page on the web and `smithy cron` run a workflow or a plain prompt on time ("weekdays at 7:30", every few hours, a cron line) or on an event (a webhook, a GitHub event, a merged PR, a file change). Start from a template (Briefing, PR review digest, Issue triage, Dependency update check, Flaky test tracker, Release notes drafter, System health check) or write your own prompt, then run it now, pause it and read each run's outcome and cost. `smithy schedule` and `/schedules` are its old names and go away in the next release.
- `/run` and `smithy run` run something now: a workflow, a template, or a prompt in quotes (`--save <name>` keeps the prompt as a workflow). The web Workflows page has a box for it.

- `/btw <question>` in the TUI and the web opens a side conversation about the open session, even while a turn runs. It answers in a side pane without stopping the turn or adding anything to the session, and the pane has its own input: ask follow-ups there ("what did we talk about?", then "summarize it", then "explain this") and each answer keeps the side thread's earlier questions and answers. Any one question and answer can go to the session as a real message ("Add to session"). The pane never blocks the chat: you keep typing and scrolling in the main composer. In the TUI it sits on the right at 160 columns and wider and above the composer when narrower: alt+2 focuses its input, enter asks, up and down pick a pair and `a` adds it, esc goes back to the composer and ctrl+x closes the thread. On the web it is a side pane at 1100 px and wider and a floating panel below that, with no backdrop. The `btw.model` setting (Settings, with the session settings) picks the model: `session` (the default, the session's own harness and model) or `<harness>:<model>` such as `claude:haiku` or `opencode:deepseek/deepseek-chat`; each answer shows the model it used.
- Model roles with fallbacks: `main` (new sessions), `cheap`, `strong`, `decisions` (`smithy consult`) and `btw` each take a chain of models, such as `claude:opus,codex:gpt-5`. When one hits a usage limit, a quota or a login error, smithy moves to the next and says so in the chat ("claude usage limit → using codex:gpt-5"), with a toast on the web. Edit them in `/config` in the TUI or Settings → Model roles on the web. Your old model settings keep working; `btw.model` is now the `btw` role's default.
- Custom providers: point a role at a Claude-compatible service with `provider.<name>.url` and its key in `smithy auth set provider-<name>` (or Settings → Custom providers), then use `<name>:<model>` in any chain. The key stays in smithy's encrypted key store. See docs/model-roles.md.

- Typing a command in the composer (TUI and web) shows it as a chip with a dim hint for its argument, such as `/btw ask a side question…`. Enter on `/btw` with no question keeps it in the composer and marks the hint instead of answering with a usage error.

- The composer shows an installed skill as a chip too (green, apart from the accent commands), with an "add a message…" hint; in the TUI both chips now sit on a tinted pill like the web's.
- TUI `/config` has tabs (Appearance, Agent, Models, Workflow, Tend, Serve, Notify, Servers, Advanced; tab and shift+tab switch) and the list scrolls with the cursor centred. Model chains, the new-session model, the /btw model and the worker model open the model picker: pick an agent's model, `session` or `route` where they apply, or type any ID.
- macOS: ctrl+] and ctrl+\ focus the left and right pane (a split or the /btw thread), since Mac terminals send no alt without "Option as Meta"; alt+1 and alt+2 still work and the hints show the key that works on your machine.

- The web's Workflows and Cron pages are one Automations page with a Workflows and a Cron tab (`#/automations/workflows`, `#/automations/cron`; old links still open them). One New automation form runs a prompt now or puts it on cron, and a disabled Run says why.
- Every empty state (Board, Workflows, Cron, Memory, no agent CLI) has one main button and a command to copy. In the TUI, the Automations box adds the example workflows with x when there are none.
- The TUI Sessions panel (`/sessions`, tab) lists only sessions and stays fast with thousands of them: `f` filters by status, `g` by agent, `a` by project, `/` searches titles, ids, agents and folders, and pgup, pgdn, home and end page through the list. Decisions stay on `/decisions`.
- `/usage` shows today's spend against the daily cap (`auto.max_cost_per_day`) next to tokens, spend and the split per agent and model.

### Fixed

- TUI: with thousands of sessions the chat and the sessions panel stay quick; a frame or a page down no longer filters and sorts every session again, and loading them no longer slows down as the count grows.
- TUI: `/config` and Automations leave a blank line under their tabs, and every `/config` row sits under a topic heading ("Daemon idles out after" now shows under Daemon on Advanced).
- Web: every button, field, select, tab, segment, chip and copy button is the same 32px height on every page (one `--control-h` token; Sephiro's sizes pinned to it). A check that opens every page at desktop and phone width fails CI when a control is any other height.
- Web: a new Sessions page (Work > Sessions, `#/sessions`) lists every session with status, agent and project filters, search and 50 to a page; a session still opens at `#/s/<id>`. Usage now shows only spend, tokens and charts.
- Web: every button, tab and segment uses one font weight (no bold accent buttons; the size check fails on a second weight); the composer's send button carries a 14px icon in its 32px square, and its text box starts two lines tall with even padding.
- Web: one thin, theme-colored scrollbar everywhere (chat, sidebar, panels, settings, lists, code), shown while the pointer is over it; long columns keep its room reserved so nothing jumps.
- Web: Sephiro 1.6.5; controls take their 32px height from Sephiro's own size tokens, so smithy keeps only four overrides.
- Web sidebar: hovering a session keeps its project and age; the archive button sits beside the text instead of over it.
- Web Settings: group headings read as labels, not links; picking a section no longer scrolls the page to the top, and the section list stays in place with Doctor in reach.
- Web: today's spend on New session has its own spot beside Options, and a dropped live connection that comes back within 1.5s no longer flashes "reconnecting"; after a daemon restart the page reconnects within 2s.

- Opening `/config` right after the daemon restarted no longer shows "reading settings failed: Get http://127.0.0.1…": reads wait for the daemon to come back for a few seconds.
- Tabs in `/config` and Automations keep a visible gap in every terminal palette, and the focused setting shows its value once instead of chips and `‹ value ›` together.
- The TUI chat no longer stalls when the daemon holds thousands of sessions.
- The cheap-model digest of a background task's output runs through the session's custom provider, as /btw does.
- An old `#/schedules` link opens Automations on the Cron tab instead of New session.
- A setting for an unknown role (`roles.mian`) is refused with the list of roles, in `smithy config set`, the TUI and the web.
- A provider URL with a `?query`, a `#fragment`, a user name or plain http to another machine is refused when saved, so a key never sits in settings.
- A `/btw` chain moves past an agent that cannot answer side questions to the next entry instead of failing.
- With the /btw pane open the web header keeps the session title; the host tag and clock go first.
- The TUI sessions panel is titled Sessions and says "1 session".
- `smithy daemon --demo` answers /btw questions.
- Claude Code's model picker shows the list Claude Code itself offers (the same names as its `/model` menu), read from its stream-json initialize answer without running a turn. models.dev stays the fallback when that answer can't be read.
- Cursor is found by its own `cursor-agent` binary. smithy no longer takes another harness's `agent` (Grok installs one) for Cursor, so Settings stops showing Cursor ready when it is not installed.
- `smithy stats` Decisions now counts the questions waiting on you in the running daemon, the same ones the chat shows, and lists them to answer in `smithy chat`.
- `smithy stats` panels and pop-ups are borderless raised surfaces like the chat's, with an accent rail on the focused panel.
- The TUI Automations box shows Workflows, Cron and Templates in the same tab bar as Settings; tab and shift+tab walk all three.
- A tall TUI box (Usage, Settings) never covers the footer's key hints or the composer: it drops body rows and keeps its own hints row. Usage opens with the same accent edge and title row as the other boxes.
- The agents panel folds finished and failed sessions idle for more than a day into one "N older finished or failed" row: o lists them, X archives them all.
- Number keys mean one thing at a time: with the question card up they answer it (the card says `1-N answer`), otherwise they open a recent session; a card that pops up as you type a number ignores that number.
- Model pickers list every harness's real models. Claude Code shows its full model ids (Claude Opus 5.5, Fable 5.2, Sonnet 5.5, Haiku 5.5 and older) with their names, next to the opus, fable, sonnet and haiku aliases, each saying which model it runs today. Antigravity and Cursor use their own `models` command, dsh lists DeepSeek's models, and Grok's models get their names. Refresh models fetches the list again; offline the last list stays.
- The model you pick now reaches dsh (it had no way to get one) and agents driven over ACP (the model was dropped there).
- The web model picker groups a long list by provider.
- Web Settings show each setting by its name ("Goal stops after (turns)") with the config key beside it, the same names as the TUI, and a filter finds a setting by name or key. The theme, Serve, default agent and session kit no longer show twice.
- Web feedback after saving or importing is a toast in the corner instead of a banner that pushes the page down.
- Web usability pass: a bigger send and stop button in the composer (one Stop, not two), the /btw pane no longer covers the side panel, the Usage page leads with usage, the palette names the session of each question, and the empty Memory page has one Add and fits a phone.
- TUI: `/new` while scrolled up in a session no longer crashes the chat.
- TUI: `/decisions` opens the question waiting on you instead of the sessions list, and the palette shows three waiting items and a "N more waiting" row instead of every one; picking one opens it. Go to now sits right under Actions.
- TUI: hints and labels are no longer cut when there is room: the `/` menu, settings labels, modals on wide terminals, a split pane's title (it keeps its state) and `smithy stats` empty states.
- TUI: the header chip reads "sessions N" (it counts sessions), the footer says `? enter` for help, help names ctrl+j for a new line, a skipped workflow run is no longer shown as failed, and the same daemon note in a row shows once with a count (×11).
- The web app loads about three times less over the network: the daemon now sends its files compressed (first load about 32 KB instead of 114 KB).
- The web moves again: the sidebar and side panel slide open and closed, page changes are visible, and drawers, dialogs, menus, toasts and the Options disclosure animate as designed. Turn it off with `ui.reduce_motion` or the system's reduce-motion setting.
- The web's side panel (agents, Tend, cost) shows only beside a session, so other pages get the full width. Tend explains its Off, Watch and Fix modes in one line.
- The build string left every page header for Settings, so a session's title has room.
- On a phone, the composer's Skills button shows its label.

- Settings on the web no longer is one long page: a side list (a section picker on a phone) opens one section at a time, and each has its own link, such as `#/settings/servers`.
- Settings on the web use toggles, selects and pickers for every fixed value (booleans such as kit.mcp, enums, agents, models, notification kinds); text fields are left only for free values.
- Model roles on the web: pick an agent, then one of its models (the same list as a new session), or type an entry; the chain shows as ordered chips you can move or remove.
- The web's Installed per harness table lines its headers up with their columns, and an MCP config error wraps in red instead of stretching the column.
- Scrolling the web's Settings or sidebar no longer pushes the whole app up out of the window.
- The web composer's send button is the same height as the chips next to it.
- `smithy pool list` counts runs for OpenCode and every other harness, not only CLIs that report usage: each pooled run now writes a `run` event.
- An open question in a chat shows its card again after a reload, not only in the side panel.
- Web: text fields and selects keep one 32 px height on every page, and toolbar buttons and chips keep one 28 px height.
- Web: the session title keeps its room in the header, status colours read clearly in light and dark, and buttons, fields and rows each have one height (28px buttons, 32px fields, 36px rows).
- TUI: the composer's context and cache figures keep one cell from the right edge, like the text on the left.
- Web: the composer's text and its footer controls sit the same 8 px from every edge, so the send button no longer crowds the corner.
- Memory search finds a memory asked for in another language more often: accents are ignored, a miss retries on word prefixes, and agents are told to tag in English and your language.
- Web New session: one "Add project" button when there are no projects, and the model field has a "Refresh models" text button and shows a model's display name with its id.
- Web Board and Workflows: empty pages offer an action, not only a command. Board has "Add project" and a copyable `smithy tasks add`; Workflows has "Add example workflows" and says why Run is off.
- Web Memory: Export and Import sit in one menu beside Add, and every row button shares one style, with Forget outlined in red.
- Web sidebar: a filter for sessions, each session's project and age under its title, and the status mark names its state on hover.
- Web Bench asks before a run, with the time and cost of past runs on that agent. The cost on Agents and in the side panel shows the auto daily cap when one is set.
- Web Decisions: an answered card reads "Answered: Yes", and questions pinned by `/ask` or the demo are tagged "sample".
- Web: long session names in the Agents charts show in full on hover, the phone header says "changes" beside its +/− count, and font sizes keep to one six-step scale.
- TUI stats: tab names shorten with an ellipsis instead of disappearing, the active tab's name always shows, and the Needs you count reads `(8)`. Incoming keeps the skip reason and Needs you keeps the answer, shortening titles first.
- `/btw` mid-turn sees what the agent has written so far in that turn, not only your request.
- Web New session starts from what you want: the composer comes first, one row under it says what the session starts with (agent · model · effort · project), and Options holds the project, agent, model and effort. The agent is picked in one place, an empty machine shows one Add project button, models show their names with the id beside them and "Refresh models" is a text button. The TUI composer of an unsent session says the same defaults and points at ctrl+l.
- Web New session shows today's spend and the daily cap (`auto.max_cost_per_day`), as the TUI does.
- Web composer: the context and cache figures left the footer (they are in the side panel); one hint stays.

### Details

- Control size check: `tests/web/run.sh` (part of `tests/run.sh`, skipped without the web build or Playwright's chromium; required in CI's web job) runs `web/scripts/sizes.mjs` on a demo daemon: every route at 1440 and 390, the palette, the /btw pane, the automation drawer and each settings section; the allowlist is commented in the script.
- The web Sessions page reads `GET /v1/sessions?limit=50&cursor=…` (the daemon filters and pages; Previous keeps the cursors seen) and reads again when a session starts or changes.
- The binary no longer embeds a `.gz` copy of each web file: the daemon gzips a file that has a `.br` variant on its first gzip request and keeps it in memory (same headers, ETag per encoding and `Vary`). The release binary is about 0.23 MB smaller.
- `GET /v1/sessions?limit=&cursor=&status=&agent=&project=&q=` pages the session list (newest first, at most 500 a page) with `next_cursor` and `total`; `status=archived` lists archived ones. Without `limit` or `cursor` the endpoint answers as before.
- `api.Client` retries a GET whose connection failed (refused, reset, EOF) with waits from 125ms doubling to 2s; writes are never retried.
- Web first-load budget: 36 KB gzip (`web/scripts/budget.mjs`), the one budget for this release.
- CI: pull requests into `release/*` run the Go tests without `-race` and skip the fuzz step; both still run for pull requests into `main` and pushes to `main`. Cuts the `go` job from about 5.4 to about 3.7 minutes per push.
- `kit.Fill` is the shared background-fill helper for chat and stats surfaces; `smithy stats` reads `/v1/state` pending decisions from the running daemon (harness builds) with a 2 s timeout.
- Models: `limits.Provider` lists a models.dev provider's tool-calling models newest first from the cached `models-dev.json` (`feed.Cache.Refresh` refetches it for Refresh models, keeping the old copy offline). Claude: aliases first (`alias` field = the newest id of the family), then models.dev's anthropic ids grouped by family; with models.dev never reached, a dated built-in list (`claudeKnownAsOf`, the one static list); the model in `~/.claude/settings.json` is the default. ACP lists with one model fall through to the CLI's list command (agy). New list commands: `agy models` (id TAB name), `agent models` (cursor: `id - name`, `(current)` beats `(default)`). dsh: models.dev `deepseek`; the model goes in as `dsh headless --patch <tmp>/smithy-dsh-model-<hash>.yml` overriding `agent-default-model` (`[provider/]model`, provider `deepseek-official` by default). ACP runs send `session/set_config_option` (model option) or `session/set_model` after `session/new` when the model differs.
- web: `npm run build` writes `.br` (brotli, max quality) and `.gz` (gzip 9) next to each js, css, html, svg, json and webmanifest file over 1 KB (`web/scripts/compress.mjs`); `internal/web` serves the variant the client's `Accept-Encoding` prefers (q-values, `q=0`, `*`), with the original's Content-Type, `Vary: Accept-Encoding` and a per-encoding ETag; the variants are not served by their own names. The budget also prints brotli and raw bytes. The harness binary grows by about 405 KB.
- Web motion: `app.css` defines Sephiro's motion tokens (`--sph-motion-*`, `--sph-ease-*`), which the app never loaded, so every Sephiro transition and keyframe computed to none. The sidebar eases its grid track (180ms open, 150ms close) while keeping its 292px width under `justify-self: end`, so it slides out without rewrapping; the side panel keeps a 0px track when hidden (`:has(> .rail)`) and slides the same way. Route view transitions: the old page fades and lifts 6px in 100ms, the new one rises 10px over 200ms after 40ms. `@starting-style` entrances in lazy CSS (`enter.css`, `btw.css`, `split.css`): session rows, decisions, rail rows, composer image badges, the /btw pane and its answers, a new split pane. `ui.reduce_motion` sets `data-still` on the root from `GET /v1/settings` and stills everything like `prefers-reduced-motion`. Measured 60fps (worst frame 16.8ms) during sidebar and panel toggles. Motion takes 396 B of the first load.
- Web motion: `app.css` defines Sephiro's motion tokens (`--sph-motion-*`, `--sph-ease-*`), which the app never loaded, so every Sephiro transition and keyframe computed to none. The sidebar eases its grid track (180ms open, 150ms close) while keeping its 292px width under `justify-self: end`, so it slides out without rewrapping; the side panel keeps a 0px track when hidden (`:has(> .rail)`) and slides the same way. Route view transitions: the old page fades and lifts 6px in 100ms, the new one rises 10px over 200ms after 40ms. `@starting-style` entrances in lazy CSS (`enter.css`, `btw.css`, `split.css`): session rows, decisions, rail rows, composer image badges, the /btw pane and its answers, a new split pane. `ui.reduce_motion` sets `data-still` on the root from `GET /v1/settings` and stills everything like `prefers-reduced-motion`. Measured 60fps (worst frame 16.8ms) during sidebar and panel toggles. First-load budget 34.5 → 36 KB gzip: motion takes 396 B (35,721 bytes).
- web: `@zovaris/sephiro` 1.6.3 (motion token fallbacks, overlay exit timers without tokens, EmptyState `minmax(0, 1fr)`, Button `danger-outline`, GlyphBars label titles, Tabs `group`) replaces smithy's EmptyState column, Memory Forget style and GlyphBars title workarounds; smithy keeps its own motion tokens, which its sidebar, rail, sheet and row transitions use; the new-automation drawer closes through `open` so its exit plays.
- web: `@zovaris/sephiro` 1.6.1; its Checkbox containment and Table `text-align: start` replace smithy's `.scroll { position: relative }` and harness table header overrides.
- Web page jumps are ⌥⇧1–8 in navigation order (was ⌥2–9), leaving ⌥1 and ⌥2 to the split panes; `GROUPS` in `web/src/lib/router.ts` and `navGroups` in `internal/tui/chat/nav.go` hold the shared labels, and `AUTOMATIONS` / `automationsCmd` point Automations at Workflows. `smithy stats`' "Needs you" view is named Decisions. The phone tab bar loads as its own chunk.

- `GET /v1/usage/budget` returns `{today, cap}` (today's reported spend, `auto.max_cost_per_day`); web `components/spend.tsx` (`<Spend />`) shows it on any page that spends.
- `POST /v1/workflows/examples` adds the shipped example workflows that are missing (as `smithy workflow example`) and returns the names it added; the web's Workflows page calls it.
- web Settings: `screens/setup.tsx` is a shell over sections (`lib/settingsnav.ts`: sections follow the daemon's `group` (config.Groups); Model roles live in Models, servers in Servers, the guard in Advanced); Sephiro Tabs (vertical) on wide screens and a Select under 760 px; `/v1/settings` lists of a fixed vocabulary (notify.kinds, connect.*.kinds, auto.sources, linear.states, watch.events) use a multi Combobox; `config.KindOf` reports `kit.mcp` as bool; `.scroll` is positioned so absolutely placed hidden inputs stay inside it.
- Settings rows carry `group` (one of `config.Groups`, from `config.GroupOf`), so the TUI tabs and the web Settings name the same sections; `kit.mcp` is a boolean and `auto.merge` an enum (manual, auto).
- `internal/roles`: role chains (`roles.<role>`), entry parsing, aliases to the older keys, failover detection (the pool's usage-limit detection plus quota and auth lines of a failed run), custom providers (`provider.<name>.url`, key `provider-<name>` in the auth store; claude only, via `ANTHROPIC_BASE_URL`/`ANTHROPIC_AUTH_TOKEN`). `smithy agent --role <role>`; consult follows `roles.decisions`; the daemon's CLI sessions follow `roles.main` (`Session.Role`, `Session.Provider`; `session_model` may carry `agent`), `/btw` follows `roles.btw`. Each move writes a `session_notice` with `fallback`, a `role_fallback` event and, when all fail, an error naming every entry. `SMITHY_FAKE_LIMIT` fakes a limit per agent. ADR 0019.
- Command argument hints: `argHints` in `internal/tui/chat/chat_popup.go` and `ARGS` in `web/src/lib/args.ts`, kept equal by a web test that reads the Go file. `argNeeded` / `NEED` list the commands Enter waits on (`/btw`, and `/answer` on the web). The web draws the chip in a mirror over the textarea from a lazy chunk, so the first load does not grow.
- `context.Context` is passed as the first argument, not kept in structs: `apiloop.Tools.Permit(ctx, call)`, `auto.ServeMainHooks(ctx, …)` (the `Hooks.Ctx` field is gone) and the daemon's `foreground`. `daemon.Server.Ctx` stays as the daemon's lifetime (ADR 0016). No behaviour change.
- `daemon.Server` loses its bench fields and helpers to `benchRun` (the one web run, behind its own lock; the start event no longer reads it unlocked) and `benchRuns` (log, ids, outcome of a bench dir). `chatView`'s per-session send queue is a `sendQueues` type with `add` and `take`. No behaviour change.
- Tests: 964 tests that set no environment, working directory or package variable now call `t.Parallel()`. `auto.Server` holds its smithy binary, sandbox check and stop waits as fields (no package seams) and counts its cycle goroutines, which fixes a `TestRunStopsAfterTheCycleCap` temp-dir cleanup race; the guard config tests get their own smithy home, so `go test -count=3` passes. `go test -race -count=3 ./...` on 8 cores: 189 s before and after (CPU-bound across packages); `cmd/smithy` 123 s to 73 s. The rest of the package state (`ghx`, `warden`, `tui/stats` seams, `$SMITHY_HOME`) stays for later.
- Code mode reports "time limit reached" when the limit runs out while the QuickJS runtime is still starting, not a raw wazero error.
- `ghx.Runner` is the one way Go code runs git and gh: `ghx.Exec` runs the program, `ghx.Git` and `ghx.GitOK` wrap it, and `ghx/ghxtest.Fake` answers scripted command lines in tests. The ad hoc `exec.Command("git"|"gh")` calls in agents, daemon, docs, memory, plan, search, warden and the TUI go through it; commands that stream to the terminal (`gitx`, `smithy drift`, `smithy changed`'s stderr) keep their own `exec.Cmd`. No behaviour change.
- `POST /v1/sessions/{id}/suggestion` runs a suggested command like a `!cmd` background job (it lands as `session_shell`) and sends the agent its result. The web card is a lazy chunk (`components/runblock`), so the first load grows only by the fence check.
- `task_run` / `task_output` (smithy MCP server and the API loop) start a daemon background job (`POST /v1/bus/task`, session key) and deliver its digest with `SendSession`, queued behind a running turn. The digest is a deterministic filter (failures with file:line, or lines with the digest's words, else the tail). Commands pass the dangerous-command guard without asking and may not run `smithy memory`, `config`, `guard`, `auth`, `secret`, `proxy` or `pool`; read-only sessions have no bus key, so no `task_run`.
- Cron and prompt workflows (TK-127): a cron entry is a schedule file; with a `task` field (prompt, agent, model, effort, template) its workflow `task-<name>` is written for it. A prompt workflow (`workflow.PromptWorkflow`) is one `session` step with the new `wait: true` (the step waits for the session's turn and takes its status and reported cost). New GitHub event `pr_merged` with `repo`, fired by verified `/v1/hooks/github` deliveries (`pull_request` closed and merged), never polled; the session prompt gets only the PR URL. Routes `GET /v1/cron`, `PUT /v1/cron/{name}`, `POST /v1/cron/{name}/run`, `POST /v1/run`; deleting a prompt entry removes its workflow. Each prompt entry's run posts a `workflow_note` (notification channels). New setting `schedule.grace` (minutes, default 60, at least 1): on start the daemon runs a cron miss within it once and records older misses as `skipped` runs. `smithy cron add` takes `--prompt`, `--when` (plain words), `--repo`; new `smithy cron run` and `rm`. Workflow `Env.Session` takes a `SessionCall` (agent, model, effort). TUI: the `/workflows` schedules tab is gone (tab opens `/cron`). Web: the Schedules page became the Cron tab of Automations (`#/automations/cron`; the old `#/schedules` and `#/cron` links open it), and it loads in a second lazy step, so the first load does not grow.
- Dependabot no longer proposes wazero 1.12+: fastschema/qjs v0.0.6 fails to instantiate on it (`env.jsFunctionProxy` signature mismatch). Held at 1.11 until a qjs release ships fastschema/qjs#50.
- Memory block selection (ADR 0017 follow-up): a `pinned` column (migration 14), `memory.pinned`/`.unpinned` events, `POST /v1/memory/{id}/pin|unpin`, `pinned_over` in `GET /v1/memory`. Pinned memories fill up to half the budget, then the rest go by `WPinned·pinned + WRelevance·bm25/best + WUse·u/(u+5) + WRecency·0.5^(age/30d)`, with `u` the use count decayed by a 30-day half-life. A topic index of up to 2,400 bytes follows. `KitMemory` takes the first message (read from the prompt file); API sessions use their first turn. Workers are denied `smithy memory pin|unpin`. The block eval finds the needed memory in 18/20 session starts, against 0/20 when ranked by use.
- Memory recall across languages: the FTS5 index uses `porter unicode61 remove_diacritics 2` (a migration drops, recreates and rebuilds it from `memories`). A search with no hit retries with every word cut to a 5-letter prefix (`tokenización` finds `tokens`). `memory_add`/`memory_update` and `smithy memory --help` ask for tags in English and the user's language plus 2-4 synonyms; `memory_search` asks for 2-3 rephrasings including the other language. A Spanish/English eval reports hit@5.
- Memory (ADR 0017, narrows ADR 0005): `memories` table with an FTS5 index (porter) in `smithy.db`, migrations 5-10. It has `user` and `project` scopes (project id: the normalised origin remote, else the repo path), `topic_key` upserts, soft forget, proposals for agents' user-scope writes, and an unused `embedding` column behind a `Retriever` interface for TK-116. Writes are refused for secrets (proof scan rules), the delimiter or a forged memory line, and text over 1 KB. Every change is a `memory.*` event.
- MCP: `memory_search`, `memory_add`, `memory_update`, `memory_forget` (`--readonly`: search only), also offered to the API loop. Every run gets a `<smithy-memory>` block of about 6 KB in its system prompt, ranked by use then recency, through the kit (claude, codex, opencode, pi) and in daemon API sessions. A claude run's two `--append-system-prompt` flags are merged into one.
- Recall eval (`go test -tags harness -run TestRecallEval -v ./internal/memory`): hit@5 over 30 paraphrased queries is 60% for FTS5, 90% with tags, and 100% with tags and 3 phrasings.
- Daemon: `GET/POST /v1/memory`, `PUT/DELETE /v1/memory/{id}`, `POST /v1/memory/{id}/approve|reject`, `GET /v1/memory/export`, `POST /v1/memory/import`. TUI `/memory` panel and web Memory page (⌥9).
- Workers are denied `smithy memory` write subcommands and `git remote add|set-url|rename`, so a worker can't skip approval or take over another repo's memory id.
- `modernc.org/sqlite` v1.64.0.
- ADR 0018: one live channel per client: a standard-library WebSocket at `/v1/live` with topics, per-topic resume (1000 events, epoch) and snapshots, and SSE as the fallback for one release (TK-125).
- `internal/live`: the live channel hub and `/v1/live` handler (topics, per-topic seq and 1000-event resume, snapshot on gap or new epoch, bounded send queue that drops and lets the client resume, 30 s pings). `internal/wsframe` holds the RFC 6455 frame code shared by the server and the Slack/Discord clients. Race and fuzz tests, and CI fuzzes both for 10 s.
- `tools/gen-ts` (standard library, go/ast) writes `web/src/lib/api.gen.ts` from the Go structs: the live envelope, its method table (`Methods`) and REST payloads (`ProjectList`, `State`, `SessionList`, `TaskBoard` and what they reference). `tests/run.sh` and a Go test fail when the file is stale; the web project and task types now come from it.
- `web/src/lib/socket.ts`: the live channel client (0.72 KB gzip): typed `call` from the generated method table, `on(topic)` with per-topic resume after reconnect, jittered backoff, and an `onDown` hook after three failed opens for the SSE fallback. `bun run build` fails when it grows past 1.5 KB.
- Sessions over the live channel: the daemon serves `/v1/live` (token as `?token=`, same-origin only) and publishes the event log on the `events` topic with the store's seq, replaying any backlog from the store in batches of 200. The web app uses it and falls back to `/v1/events` (SSE) when the socket never opens, for a proxied server, or with `?transport=sse`; SSE stays for one release.
- One API client per language (TK-125): attaching to the daemon and making a pairing code go through `internal/api.Client` instead of their own HTTP calls, and web screens reach the daemon only through `web/src/lib` (`lib/client.ts`: `getJSON`, `postJSON`); a test fails when a component calls `api()`, `fetch` or opens a stream itself.
- `lib/client.ts` `get(path)` is typed by a route map over the generated types (`ProjectList`, `State`, `SessionList`, `Setup`, `TaskBoard`); gen-ts now also emits `Setup`.
- Sessions over the live channel: the daemon serves `/v1/live` (token as `?token=`, same-origin only) and publishes the event log on the `events` topic with the store's seq, replaying any backlog from the store in batches of 200. The web app uses it and falls back to `/v1/events` (SSE) when the socket never opens, for a proxied server, or with `?transport=sse`; SSE stays for one release. Both transports load as their own chunks, off the first-load budget.
- Web on Sephiro 1.6.0 (TK-124): Button, IconButton, Kbd, Icon, Badge, Notice, EmptyState, SectionHeader (the old `.lbl` headers), Input, PasswordField, Textarea, Checkbox, Select, RadioGroup, SegmentedControl, ConversationList, ContextMeter, MetadataList, CopyButton, Collapsible, CodeBlock, Table, ActivityHeatmap and `Skeleton.Page` replace hand-rolled markup; `app.css` loses 57 rules and gains 33 short overrides. The shell keeps 17 local line icons and the flame: Sephiro's icon set is one shared module, so importing it in the first-load chunk pulls every glyph a lazy screen uses into it (+3.6 KB gzip). Lazy chunks other than the pages and the palette, and all CSS files, are named by hash alone (`vite.config.ts`): every name rides in the first load.
- Tend panel without polling (TK-125): the daemon publishes the `tend` live topic when the tend mode or a PR's state changes, and the panel reloads on that push instead of every 15 s. `watch(topic, f)` in `lib/live.ts` is how screens follow a topic; on the SSE fallback it reloads every 30 s. `lib/client.ts` gains `send(method, path, body)`, which `lib/live.ts` now uses.
- Work panel without polling (TK-125): link events (`session_links`, `session_link`, `session_unlink`) also push the `links` topic, and the web's Work list reloads on it instead of every 15 s.
- Automations without polling (TK-125): the scheduler reports when a run starts, makes progress or ends (`OnChange`), the daemon pushes the `workflows` topic, and both Automations tabs (and an open workflow's live run) reload on it instead of every 10 s and 2 s.
- Background tasks (TK-117): the daemon runs every `!cmd` as a job (`internal/daemon/jobs.go`) with no time limit, killed as a process group on stop or daemon exit; the daemon stays up while one runs. `POST /v1/sessions/{id}/shell` takes `background`, answers 200 with the run when it ends before `shell.background_after` (default 30s; `0`/`off` keeps the old 2-minute kill), else 202 `{id, running}`; the session_shell event (same id, `bg`) brings the run. `GET /v1/jobs`, `GET /v1/jobs/{id}`, `POST /v1/jobs/{id}/stop`. The live channel's `jobs` topic carries each change (snapshot: the list) and `job/<id>` the output lines. The last 50 finished jobs are kept in memory.
- API loop: under the daemon the `shell` tool runs as a job; past `shell.background_after` (or with `background: true`) it returns the output so far and the task id, and the new `job` tool reads, waits on or stops it. Agent jobs list in `/tasks` but stay out of the transcript.
- TUI `/tasks` (ctrl+t; `/board` no longer answers to `/tasks`): list, attach to the output, stop with `x`; a background `!cmd` block shows its task id until the run lands, and the status line says when one ends. Web: the Background tasks sidebar section (lazy chunk) on the live socket (`lib/live.ts` exports `sock`; SSE polls), a toast when one ends, `/tasks`, `!&cmd` and the Background button. gen-ts emits `Job` and `JobOutput`. About 150 B more on the first load.
- `/btw` (TK-126): `POST /v1/sessions/{id}/btw` builds a read-only snapshot (the last 8 messages, `git status --short`, `git diff HEAD --stat`) and runs it on a fresh runner in an empty folder: the model `btw.model` names (`session`, the default: the session's own agent and model; `<harness>:<model>`; `api:<provider>/<model>`; it is the `btw` role's default, and `roles.btw` gives it a fallback chain), at low effort. A follow-up sends `"thread":[{"question","answer"}…]`, the pane's earlier answered pairs; the daemon keeps the last 12 (answers clipped to 3 KB) after the snapshot and before the new question, so the thread stays stateless on the daemon. API agents call the provider once with no tools; CLI agents run one-shot read-only, and claude with `--tools ''`. The answer goes to the live channel's `btw` topic (or the reply with `"wait":true`, which the TUI and the SSE fallback use); its cost is added to the session's usage. The web sheet is its own chunk, and 7-character asset hashes keep the first load smaller than before.
- GitHub and Linear webhooks (TK-12):
  - `POST /v1/hooks/github` checks `X-Hub-Signature-256` with the `github_webhook` secret. `POST /v1/hooks/linear` checks `Linear-Signature` with the `linear_webhook` secret and needs a `webhookTimestamp` under a minute old. Each delivery is pushed to the live topics `gh/<owner>/<repo>` and `linear/<team>`, and kicks the next tend check and link refresh.
  - `webhooks.github_forward` makes the daemon run `gh webhook forward` per repo. While deliveries arrive, tend polls every 30 minutes and links every 10, as a fallback only.
  - Docs: Settings, Webhooks.
- `GET /v1/metrics` (TK-125, this machine's token only): API requests per route since the daemon started, plus the live channel's counters (connections, open, resumes, snapshots, drops, published, sent). This is the daemon side of the measurement plan in ADR 0018.
- The TUI on the live channel (TK-125): `api.Client.Follow` reads the event log over `/v1/live` (one WebSocket, resume by seq, batches), and falls back to SSE for a daemon without it or a custom HTTP client. Backlog batches are capped at about 256 KB so they stay under the 1 MiB frame limit. The daemon drops live clients on shutdown so they reconnect to the next one.
- Bench without polling (TK-125): a web-started bench run pushes the `bench` topic when it starts, when its log grows (checked on the daemon every 2 s, only while it runs) and when it ends. The Bench page reloads on it instead of every 3 s.
- Server switcher without polling (TK-125): the daemon probes the saved servers every 30 s, only while a page follows the `servers` topic, and pushes it when a status changed. That is one probe per daemon instead of one per tab every 30 s.
- `TestChatView10kFast` checks transcript virtualization by allocations per frame (10k messages vs 100) instead of a wall-clock limit that failed under machine load; `BenchmarkChatView10k` keeps the real time. The chat tests run with timers off (frame, splash and clock ticks, cursor blink), so their command runner waits up to 2 s for a command instead of dropping any that took over 100 ms (which raced under load); the package runs in about 1.4 s instead of 13 s.
- Web: `@zovaris/sephiro` 1.6.4, whose per-component CSS carries its own keyframes, so menus, selects and the combobox animate open and close again (none under reduced motion). First load 35.00 KB gzip.
- No `init()` registries: `cmd/smithy` fills its command table in `registerAll()` (called first in `main`, and in the test `TestMain`), `board.RegisterSource` and `linear.RegisterSource` add the auto sources from there, and `workflow.Examples` is one literal. `layout`'s test-binary home redirect keeps its `init`, since it must run before any test changes `$HOME`. No behaviour change.

## v0.26.0 — 2026-12-01

### Highlights

- Workflows and schedules: build a flow of steps (commands, agents, judges, loops, GitHub, your yes) and run it with one click or `/run`, or let a schedule start it on a cron line, a webhook, a GitHub event or a file change.
- A new chat layout: an agents panel (optional session tabs), a sidebar with context, spend and linked PRs, folded tool calls, question cards and shell command blocks.
- `/goal` keeps a session working until the goal is met, and `/refine` turns a rough prompt into a structured one.
- Each session shows its PRs and issues live, and sessions can start and message each other.
- Chat apps get a notifications channel and a chat channel where a message starts a session.
- `/usage` shows tokens and cost per session, day, week and agent; `~/.smithy/prompt.md` replaces the agents' system prompt.
- Four more themes, each a whole palette: moss, dune, dusk and rose.
- The TUI has a new flat look: your messages and the input sit on colored bands with an accent rail, panels open with a shade and a short spring, and every theme's palette drives the accents.

### New

- `/usage` has a lifetime view, in the TUI and on the web Agents page: total tokens, spend, peak day, days used, streaks and first use, a heatmap of the last year by day, and the last 7 days as a table.

- `/compact` summarizes older context in the current session. Turn on automatic compaction in `/config` to summarize at 90% of the model’s context window by default. The full conversation stays available.
- `/context` shows model window, usage, and estimated context breakdown where available. Turn on the context breakdown in the chat sidebar settings to keep it visible.
- The chat composer shows context use and the last turn’s cache hit rate on the right of its chip row, e.g. `28% ctx · cache 13% · ~5m`; parts that are not known are left out. The model picker shows known context limits.
- Archive sessions: `x` in the agents panel archives the selected session and `v` lists the archived ones, where `x` brings one back. Archived sessions stay in the store and leave the lists.
- The sidebar lists the open session's parent and sub-sessions as a small tree with each one's status and harness; click one to open it.

- Explicit ACP runs can use Smithy MCP tools and enabled external servers. Claude Code can filter tools from HTTPS servers that work without sign-in.

- In `/mcps`, press `t` to allow individual external tools in Codex and local MCP tools in Claude Code, allow all tools, or turn them all off.

- `/tools` toggles individual Smithy MCP tools. `/mcps` manages external stdio and HTTPS servers for Codex and Claude Code.

- Open child and parent conversations from the chat sidebar, or open any known session with `/sessions <id>`.

- The new-session `/model` picker groups every ready agent in one searchable list.

- Open `/queue` or click the queued-message count to reorder, edit, delete or clear pending messages in the current session.

- /config: enter on a setting with fixed values (enums, booleans, themes, agents) opens an inline picker, comma lists such as notify.kinds open checkboxes and free text gets an inline field; nothing goes through `/set` any more. Advanced settings sit under topic headings with labels that read on their own, and `f` fills the screen with a detail pane.
- TUI: every list wraps from the last row to the first and back; the footer's `ctrl+k palette` and mode chips, the header's tend and state chips and the composer's agent, model and effort chips act on a click.
- `/config` opens every setting in one modal: grouped, filtered as you type, ←→ changes a value, with what the focused setting does and its default.
- `/usage` is a dashboard: headline numbers, spend (or tokens) per day for 30 days, the split by agent and model with bars, and the token mix. Runs from before agents were recorded read "earlier runs, agent not recorded" instead of "unknown", in the web too.
- opencode sessions show one answer with their tool calls as tool rows, instead of the reply twice with its raw banner lines.
- The sidebar no longer shows GitHub's raw rate-limit error: links pause for 15 minutes and say when they retry.
- The empty chat opens on a home with the repo's state and your recent sessions (1-5 opens one), two panels when wide and one when narrow. Session tabs are now a setting ("Show agent tabs", off): without them an agents chip in the header opens the agents panel.
- `/config` shows about 20 settings by name (Theme, Sidebar, Effort, Tend, Serve…), booleans as on/off, and the rest under Advanced; tab titles are short and scroll with « » when they overflow.
- A question waiting on you opens as a Questions panel above the input, each option with its description; the transcript keeps "Asked 1 question" and your answer.

- Workflows: steps run a command, ask an agent (yes/no, a choice or JSON), branch, set variables, pick JSON fields, loop, ask you, notify you, call another workflow, make HTTP calls with stored keys, run in parallel, wait, work with GitHub and files in allowed folders, start a chat session, smelt or warden, fan out an agent per item, judge work against criteria and repeat until a check passes. Every step can retry, time out, skip or recover. Steps that change things need the workflow's `allow_write`; opening or merging a PR and starting warden need your yes first.
- Schedules start a workflow on a cron line, a webhook, a GitHub event (a Dependabot alert, a red PR, a labeled issue) or a file change. `smithy workflow`, `smithy schedule`, `/workflows`, `/schedules`, `/run` and the web's Workflows and Schedules pages run them, show a run live, edit them with validation and show each step of past runs. `smithy workflow example` adds a daily Dependabot check, a repo health report, a webhook reply and `ship-a-fix` (an agent fixes, tests loop until green, a judge reviews, you approve, the PR opens).
- The chat has optional tabs for this folder's sessions (`ui.agent_tabs`, off by default; an `agents N` chip in the header opens the agents panel instead) with `+` for a new one, a right sidebar on wide terminals (`/sidebar`) with the title, context used, spend and linked PRs, tool calls and thoughts folded into one line such as "+ 2 commands, 1 thought", an agent · model · time · tok/s line under each answer, and answered questions kept as a short Q → A.
- An agent's question opens as a card in the TUI and the web: numbered options, your own answer under Other, and several picks when the agent asks for them. Slack, Discord and Telegram ask for several picks with a menu or toggles, and you can answer any question in your own words by replying to its message.
- A `!cmd` shows as its own block: the command, ok or exit N, how long it took, and the output folded after 20 lines.
- Each session shows its linked PRs (state, checks, review, mergeable, lines changed) and the Linear and GitHub issues it names, live: in the TUI's agents panel, the sidebar and `/links`, the web's session panel and the Agents page.
- `/goal <text>` pins a goal on a session: the daemon keeps it going until the agent reports it met with evidence, asks you, or hits `session.goal_max_turns` or `session.goal_max_cost`.
- New `refine` skill: `/refine <rough prompt>` asks the few questions that matter and hands back a structured prompt to copy or start a session with.
- Sessions can message each other: a session can start a child, and parent, children and siblings in one project send notes. The TUI and web show the tree and the notes.
- Chat apps get two places each: a notifications channel for alerts and a chat channel where a new message starts a session in its own thread or topic. `/channels test` and the web settings send a test message to both.
- `/usage` in the TUI and the web: tokens in, out and cached, and cost, for this session, today, the last 7 days and all time, per agent and model.
- The agents' system prompt is an editable file: write `~/.smithy/prompt.md` to replace the default; `/prompt` and the web settings show whether it is active.
- `/effort` works before any session (it sets `agent.effort`) and completes the levels the agent takes, in the TUI and the web.
- `/doctor` opens a modal: problems with their fix first, then things worth a look, then what is fine.
- `/board` in the TUI shows your task files by status, like the web Board.
- The chat survives a terminal restart where the terminal supports it, and `smithy chat --session <id>` opens a session directly.
- Four more color themes, moss, dune, dusk and rose, and every theme is a whole palette, not only an accent.
- The `/` menu lists commands first, then skills with their own mark, and matches descriptions too. The chat header shows the tend mode and how many PRs it tends; `/tend`, `/serve`, the theme and effort pickers change with left/right.
- A vague product idea ("make me a landing page") starts with a brainstorm, questions, a spec and tasks before any build, and smithy offers the design skills you have installed.
- Workflows get a `code` step: a few lines of JavaScript shape earlier steps' output (filter, map, pick) in the same sandbox as code mode, and later steps use the result. `smithy workflow example` adds `stale-prs`, which uses one.

- `/context` splits the prompt into system prompt, built-in tools, MCP tools, skills, memory files and messages, with tokens and share of the window, free space and the autocompact buffer, on a one-colour bar where the largest category stands out.
- The chat sidebar has a changes block: the session folder's branch, uncommitted lines, the branch's PR with its checks and your other open PRs; a click opens a PR.
- The home screen's "Pick up where you left off" lists the sessions you used last, this project's first, and its age is the last activity rather than the start; other projects fill the rest, marked with their name.
- Web: the composer shows `12% ctx · cache 85%` on the right, the side panel leads with the session's parent and sub-sessions, a context block (one accent bar, used of window, cache, spent) and a branch block (uncommitted lines, the branch's PR, up to three of your other open PRs), and `/context` opens the per-category breakdown. Sessions can be archived from the sidebar and viewed behind an `Archived` toggle; the new-session page lists recent sessions by last activity, this project's first.

### Fixed

- The chat follows your terminal: a light background gets the light palette and a 16-colour terminal gets its own colours instead of hex rounded to navy.
- Muted and dim text in every theme now meets WCAG contrast (4.5:1 for text, 3:1 for marks) on every panel background, light and dark.
- The `ui.context_breakdown` setting is gone: the sidebar shows one context bar, and the split lives in `/context`.
- The chat's context figures are right: the window comes from models.dev (OpenRouter as fallback) for any model, so opencode's free models no longer show "window unknown"; a multi-tool turn counts only its last prompt, not every step plus output; opencode's 0 cache reads show as 0%.
- Frontend-only pull requests run the web checks and the Go tests for the embedded UI.
- The chat spinners in the top bar and before "working" sit at letter height and visibly turn; `/exit` quits like `/quit`.

- Go CI runs both race suites with less shutdown delay and reuses the dedicated vet and lint checks.

- The web CI check accounts for commands that are available only in the terminal or the browser.

- Go checks reuse compiled packages from previous runs, and Go and cross-platform checks reuse the built web UI when its inputs stay the same.
- The composer, sidebar and `/context` show the same context figure: an estimate fetched for a session no longer replaces its measured use. The footer no longer shows an unlabelled token count, the sidebar bar shows any use above zero, and `/context` is a tidy two-column panel that shows `—` for unknown parts.

- Codex chat shows the final reply and keeps CLI diagnostics out of the conversation. Previously recorded Codex logs are cleaned on replay.

- The TUI labels estimated tokens per second as an average over the turn.

- Codex chat can start in folders outside a Git repository while preserving Codex project trust.
- The working indicator uses a shorter version of the header’s rotating dots.

- Codex starts with Smithy’s isolated configuration on current CLI versions.

- `/model` lists Codex and Grok models from their local CLIs and explains how to enter a model ID manually when discovery fails.
- Antigravity’s mode fallback appears in `/log` instead of in the agent’s answer.

- The chat’s working indicator pulses at text height.

- An opencode turn that stops on its free usage limit now says so ("Free usage limit reached... retry in ~9h 41m") instead of "smithy agent: exit status 1", and the account counts as limited.
- opencode sessions work again with agent.effort set: an agent without an effort flag ignores the setting quietly, a failed turn shows the agent's own error (such as a usage limit) instead of the first stderr line, and the error no longer reads "smithy agent: smithy agent:".

- TUI: the sidebar ends on the input band's last row instead of running to the footer.
- Images pasted in the web chat are kept under `~/.smithy/pastes` and removed when the daemon stops; folders left by a crash are cleared after a day.
- The daemon waits for its background loops before it closes its store on shutdown.
- A secret request the daemon cannot record is denied at once instead of leaving the agent waiting until it times out.
- The TUI no longer crashes when you browse or add a project without a running daemon.
- A daemon that stops answering no longer freezes the TUI: each call gives up after two minutes, and requests from smithy's API client after five.
- `smithy serve` waits for its last cycle (up to about 2.5 minutes) and notification sends before it stops, and a Discord button ack stops when the gateway closes.
- A crash while sending notifications is now reported with its stack instead of hidden.
- `smithy doctor --fix` reads its answers from one reader per run.
- `smithy wait` stops on ctrl+c, even during a timer, with exit code 130.
- Pricing a model no longer blocks other callers for up to 10 seconds while the daily price list downloads.
- With `ui.agent_tabs` on, session tabs work: `ctrl+n` and `ctrl+p` or a click switch tabs, `+` starts a new session, and the open tab is bold and underlined.
- An answered question stays in the session that asked it; a new session or another one no longer shows it, and a batch's questions stay out of every transcript.
- The `/` menu floats over the transcript, at most eight rows, instead of pushing it up.
- Messages sent during a turn wait in a queue under the input and go out in order when it ends; `↑` edits or drops the next one, and `esc` interrupts the turn.
- Text can be selected and copied: `ctrl+s` hands the mouse to the terminal, or shift+drag.
- Links take any URL (`/links add <url>`) and can be removed (`/links rm <n|url>`, `x` in `/links`, `×` in the sidebar); a PR or issue URL mentioned in a session links itself, a click opens a link, `c` copies it, and a PR going red, green, merged or closed posts one line.
- The web `/theme` lists and accepts all seven themes, and the guide marks `/decisions` and `/bench` as web only; in the TUI `/agents` is an alias of `/sessions` and `/settings` of `/config`.
- The agents' system prompt is shorter and direct, and no longer names the CLI underneath.
- A settings command's usage line names only that command, and enter on a command that needs arguments fills it in instead of running it bare. A bare `/set` opens the settings list in the palette.
- `/model ` lists the current agent's models as you type, like `/effort ` lists its levels.
- The ctrl+k palette lists every setting, found by key or meaning (typing "sett" finds them), and left/right step an enum or on/off setting such as `chat.mode` or `ui.theme`.
- Esc on a view opened from a list (a workflow's steps, a board file) closes them all, backspace goes back one level, and `/` on a list goes to the input, so typed text never runs a list's shortcuts.
- The `GOAL MET:` line an agent ends a goal turn with is hidden in the TUI and web; the "goal met" line stays.
- The status line names workflow runs and events in words ("workflow repo-health running") instead of raw event names.
- The agents reply in the language of your latest message.
- `smithy workflow --help` and other help tables keep their description column when a line wraps.
- ctrl+k and ctrl+l redraw the whole TUI, so clearing the terminal no longer leaves a dimmed screen.
- A `!cmd` run is part of the session: the TUI, the web and a reopened `smithy chat --session` all show it. A run keeps its first and last 250 lines (64 KiB in all) with one `… N lines cut …` line between them, so errors printed last still show, and folds to 20 lines with "N more lines".
- `smithy tui` is gone: run `smithy stats`. The `tui.reduce_motion` setting is now `ui.reduce_motion`; a saved `tui.reduce_motion` still works.
- Web: the running mark is the braille spinner at text height and actually turns (still under reduced motion), and every theme's muted text now clears 4.5:1 in light and dark.

### Details

- daemon: `PUT /v1/sessions/{id}/archive` (`{"archived":bool}`) appends a `session_archive` event; `api.Session.Archived` carries it. The chat's context source prefers a measured turn over an older estimate, and a `session_context` estimate after it (compaction) wins.
- web: the conversation and composer load with the first session view instead of the first page (first load 34.5 → 32.0 KB gzip); `npm run budget` prints two decimals and the byte counts.
- brand: the smithy mark is a forge flame instead of the anvil: one solid shape with a side lick and one inner tongue, in the accent colour. It is in the web sidebar, compact rail, splash, favicon (own 16px grid, edge to edge, no tile, lighter ember under a dark browser theme), PWA icons and design mock, and the TUI welcome and splash draw it in pixels (accent body, strong-tone tongue, clear in 16 colours). The service worker cache moves to `smithy-shell-v3`.
- web: the sidebar and side-panel toggles are a mirrored pair at the outer ends of the header (`⌥[`, `⌥]`, also in ⌘K → Layout), both remembered per browser; the sidebar layout (compact/full) moves from the footer to Settings → Appearance and ⌘K.
- web: toasts use Sephiro's ToastViewport (sonner), loaded with the first toast: stacked bottom-right, lifted above the composer so the send button stays clear, 5s with Undo. Its shared `preact/compat` exports land in the first load: budget 33 → 34.5 KB gzip (measured 34.3).
- web: the view object is stable per location again, so the sessions sheet and side sheets on phones open instead of closing on the next render.
- web: the smithy mark is a flat anvil (horn, face with heel, stepped waist, split feet) instead of the goblet-like shape, in the sidebar, splash, favicon (own 16px grid) and the PWA icons; the service worker cache moves to `smithy-shell-v2` so browsers pick up the new icons.
- web: a session row's Archive is an icon button (tooltip, aria-label with the title, hover state) shown on hover or focus in place of the age, always on touch; archiving shows an "Archived · Undo" toast for 5s.
- daemon: `GET /v1/usage/life` (`events.LifeReport`): lifetime tokens, runs, cost (recorded, plus unrecorded runs priced through `apiloop.Cost` by model family, flagged `estimated`), days used, first day, peak day, current and longest streak, a 53-week `series` starting on a Sunday (per local day: runs, sessions, token split, cost, level 1-4 by quartile of active days) and the last 7 days. `events.LifeLog` reads `events.jsonl` and `.1` once and then only appended lines, keeps its sums across a rotation and starts over when the timezone changes. Web: `features/lifetime` is its own chunk; first-load JS and CSS are unchanged.

- web: pages that are still loading show a skeleton shaped like the page after 150ms instead of "Reading the …" text; it shimmers only when motion is allowed.
- web: the right side panel folds away from a header button or `⌥P`, remembered per browser; under 1280px it stays a sheet.
- web: compact sidebar by default: a slim icon rail for the pages beside New session and one-line session rows grouped Running / Recent; Settings → Sidebar (or the footer button) switches to the full layout, kept per browser. Only the session list scrolls.
- web: one content width (`--w-content`, 1280px) for chat and every page, the Board included; chat prose stays at 76ch, the Board's columns scroll sideways when they do not fit.
- web: chat avatars show the harness's mark (Claude, Codex, opencode, Antigravity, Copilot, Grok, Cursor) in monochrome `currentColor`, loaded as a lazy chunk; other harnesses keep the two-letter badge. Sources and licenses in `docs/design/web.md`.
- daemon: agy's "--mode auto is not available" warning (also colored or glued to the reply) leaves the reply and becomes a `session_notice` event, a muted line in the web and TUI chat; that session's later turns run agy without `--mode auto` (`AGENT_AGY_MODE=default`).
- web: the Tend panel header is an Off · Watch · Fix control that sets `tend.daemon` (each with a plain tooltip); the empty state reads "No open PRs to tend."
- web: routing reads wouter's hash location (`wouter-preact/use-hash-location`), replacing the hand router; every `#/...` link keeps working. Page-to-page navigation crossfades only the main column in a view transition; opening or switching a session is instant with a 100ms fade of the message list; the sidebar never animates (nothing under reduced motion). First-load budget 31 → 33 KB gzip.
- Web: the sidebar's New session button is taller (44px) with larger text.
- daemon: claude sessions keep the stream's `system/init` (tools, skills, plugins, memory paths) and fill `ContextReport.Parts` (estimated per category from tool counts, SKILL.md frontmatter and CLAUDE.md files with their `@` imports, balanced to the measured prompt by `usage.Balance`) and `Reserved`; `session_changes` events (`api.SessionChanges`) carry each session's branch, `git diff HEAD --numstat` totals and `gh pr list` state, polled by `Changes` (git 20 s, gh 2 min or after a turn).
- `internal/limits` replaces the hardcoded context-window table: models.dev `api.json` (`limit.context`/`limit.output`, by provider and model id; claude aliases resolve to the family's newest model) with OpenRouter's `context_length` as fallback, both cached a day in `<home>/cache` through `internal/feed`, which the price feed now shares; unknown everywhere is 0. `usage.Usage.Context` (`context_tokens`) is the last model call's prompt (claude: the last `assistant` message usage; opencode: the last `step_finish`; API loop: the last reply) and feeds the composer, the sidebar and `/context`.
- CI routes PRs with changes confined to `web/` to the harness tests for the embedded UI and daemon. The web job also runs when the TUI command list it tests changes.
- TUI: `kit.UniGlyphs.Spin` is `| / - \` (was braille) and the chat loader row uses `Theme.Spinner`, so the top bar and the loader share one glyph set; `/exit` routes to the `/quit` handler and is listed in the / menu.

- Go CI sets `GORACE=atexit_sleep_ms=0` and avoids repeating vet and lint after the dedicated steps.

- The web command parity tests recognize commands currently available on only one surface and continue to check shared commands.

- The Go CI job keeps separate download and compiler caches. New runs restore the latest compiler snapshot for the same Go version and runner platform and save newly compiled packages.

- CI keys the embedded web UI cache on web inputs, the Node major version and runner platform. Both build jobs skip Node setup, package installation and bundling on an exact cache hit.

- Session compaction stores a continuation summary separately from the transcript. `session.auto_compact_percent` uses the active model’s window, preferring context limits from cached model catalogs. Cache hit rates use provider-reported input counts across the turn, and countdowns use observed requests and supported provider retention policies.

- MCP tool settings apply to both listing and dispatch. External servers are added disabled and loaded from user configuration for supported CLI runs.

- The chat sidebar links recorded parent and child sessions and shows their state.

- The TUI loads model catalogs concurrently and keeps each row attached to its agent. Codex chat skips the Git directory requirement while leaving project trust checks enabled.

- Model discovery uses Codex app-server `model/list` and Grok’s native `models` command, with ACP as a Grok fallback.

- TUI: the queue panel holds the active session’s pending sends until it closes, and the working lane uses a compact pulse.

- opencode `--format json` error events: the stream parser appends `retryAfterMs` as "retry in ~Xh Ym" to `error.message`; `pool.Detect` reads the JSON event (not only the plain "Error:" line) and uses `retryAfterMs` as the reset.
- TUI: the / popup loses its accent bar; modals open and close without the entrance spring (the web keeps its motion); headings carry no rules.
- TUI: the demo commands `/ask`, `/answer` and `/welcome` are gone (`smithy welcome` still walks the first run), and so is `/prompt` (the web settings show the prompt file); `notify.style` is an enum of emoji and plain.
- The daemon runs opencode with `--format json` (`AGENT_ARGS`) and reads it like claude's stream (`opencode_stream.go`): text parts, finished tool calls as `session_tool` events, step tokens and cost as usage; the reply is the text parts. The TUI adopts streamed parts as the agent's answer when the final message matches them.
- Links: a GitHub rate-limit error pauses GitHub calls for 15 minutes (`Linker.limited`), keeps the last PRs and GitHub issues, and reports `links paused: GitHub rate limit, retry HH:MM`.
- TUI "Slab" design (docs/design/tui.md, docs/design/web.md): flat surfaces, square corners, no box frames; header as an accent block, tabs as chips with a braille spinner on running sessions, user messages on the raised tier behind a `▌` rail, tool rows `▪ Name arg … ✓ stat`, shell blocks on the raised tier with a `$` chip, the composer on the focus tier with agent/model/effort chips, key chips in the footer, a raised sidebar with a flat context meter and `ci ✓/✗/⠹` badges. Status glyphs are squares (`▪ ▫`) everywhere; circles are gone (kit glyphs `On/Half/Off`, `Theme.Spinner`).
- Modals (`floatBox`, `/config`, `/usage`) lose the border: accent edge or title bar, rows on the raised tier, the selection on the focus tier behind an accent rail, the footer on the overlay tier, a one-cell offset shade (`Theme.Shade`) and a dimmer backdrop. Group headings render in sentence case.
- Motion uses one harmonica spring: a modal rises into place as it opens, a changed `/config` value settles, `/usage` bars grow in; `ui.reduce_motion` turns it off.
- `events.Report` adds `month` and `days` (the last 30 local days: runs, tokens, cost) for the `/usage` chart.
- daemon: a decision carries the `session` that asked (`POST /v1/asks` takes `session`; smithy mcp's ask tool sends `SMITHY_SESSION`) and its `decision_asked` event is that session's. Links: `POST /v1/sessions/{id}/links` takes any http(s) URL (generic ones land in `urls` with host and title), `DELETE /v1/sessions/{id}/links?ref=` removes one (a `session_unlink` event; a found link stays hidden), and PR, GitHub issue and Linear issue URLs in a session's messages link themselves.
- workflow: `internal/workflow` with its own cron parser; steps run, agent, if, switch, set, json, foreach, ask, notify, call, judge, loop, session, smelt, warden, http, parallel, wait, github, file and agent `items` fan-out; per-step when, timeout, retry, on_error; templates `{{steps.x.output}}`, `{{vars.y}}`, `{{inputs.z}}`, `{{env.Z}}` and `{{secret.name}}` (redacted, none in run commands); http only to `guard.fetch_allow` hosts; github runs gh by argv; pr, merge and warden validated to need a `when` on an earlier ask's yes. Workflows in `~/.smithy/workflows`, schedules in `schedules/` with the enable pinned (sha256) to the schedule file plus its workflow's call tree, runs in `runs/<name>/`, 50 kept; older files with `schedule`/`webhook` are migrated to a schedule.
- daemon: ticks schedules every minute (cron, `gh`-polled GitHub events every 5 min, file watches); `/v1/workflows` (list, detail with the live run, PUT, validate, run with inputs), `/v1/schedules` (list, add, detail, enable, disable, delete; writes local-only) and the token-checked, loopback-only `POST /v1/hooks/schedules/{name}`; notify steps are `workflow_note` events sent to connectors as kind `workflow`. Docs in `docs/workflows.md`.
- Session links: `GET/POST /v1/sessions/{id}/links` and `GET /v1/links?dir=`, polled per session with backoff (1m doubling to 10m) and pushed as `session_links` events; GitHub through gh or the token API, Linear through the stored key, never an MCP connector. `smithy daemon --demo` links canned work offline.
- Session bus: `Session.parent`, `session_mail` events, `POST /v1/bus/start|send`, `GET /v1/bus/inbox`, `GET /v1/sessions/{id}/mail`, keyed per session by `SMITHY_SESSION_KEY` (memory only); `smithy mcp` adds `send`, `inbox` and `start_session` when the key is set. Messages reach the agent framed as data.
- Decisions carry `multi` and `other`; `/v1/asks` takes `multi` and free text for every non-guard question; the MCP `ask` tool gains `multi`. The TUI's decision strip is replaced by the question card (`overlayAsk`).
- Usage events carry `agent`, `model` and `session`; `events.Tally` sums them; `GET /v1/usage?session=`. Daemon sessions' `smithy agent` turns run with `SMITHY_EVENTS=off`, so nothing is counted twice.
- Shell: `daemon.RunShell` keeps stdout and stderr apart and times the run; `POST /v1/sessions/{id}/shell` adds `lines` and `took_ms`; the web block is lazy-loaded.
- Connectors: `connect.<telegram|slack|discord>.notify` and `.chat`; the old `notify.telegram.chat`, `connect.slack.channel` and `connect.discord.channel` still set the notifications channel. `POST /v1/connect/test`. Chat-mode sessions start only for users in `connect.<name>.users`.
- Themes: palettes in `internal/tui/kit/theme.go` (`Themes`); `web/src/theme/temper.css` maps the same hex onto Sephiro's tokens and a test checks they match. 256-color terminals get the nearest colors; 16-color terminals keep steel's tiers with the theme's accent.
- Terminal resume: the chat sets bubbletea's `ProgramResume` (OSC 7577) with its server and `--session <id>` and drops it on quit.
- Packages (ADR 0016, no behaviour change): `internal/api` holds the daemon's wire types and `Client`; `internal/agents` splits into `agents`, `agents/sandbox` and `agents/skills`; `internal/tui` into `kit`, `stats` and `chat`.
- CI: `check` runs as `go` and `web` on 2 vCPU runners; Markdown- or `docs/`-only changes skip the Go tests, `web` runs only when `web/` changes, drafts run nothing, and `build`, `demo` and `windows-launcher` run only for pull requests into and pushes to `main`. Dependabot opens weekly grouped PRs for Go modules, `web/` packages and GitHub Actions, majors on their own.
- deps: go 1.27.4, bubbletea v2.2.0, openai-go v3.108.0, wazero v1.11.0 (held below v1.12 until fastschema/qjs#50 lands); preact 11.2.0, typescript 7.0.2, vite 8.4.0, vitest 5.1.2, playwright 1.65.1 (first load 29.8 KB gzip, budget 31 KB); actions checkout, setup-go, setup-node v7, cache v6, upload-artifact v7, attest-build-provenance v4, golangci-lint-action v9.
- chat: the home list `recent()` sorts by `chatSession.active` (from the new `api.Session.Active`, the last `session_message` or the start, rebuilt from the event log so older sessions get one; unlike `Updated` a restart's interrupted-turn status does not move it), puts this folder's sessions first and fills to five from other projects, whose row meta carries the project name.
- web: `fold` keeps `session_archive`, `session_changes`, `session_cache` and `session_context`, and `Sess.active` from the last message; `lib/context.ts` is the one context source (store `ctx` + the window from `GET /v1/sessions/{id}/context`) for composer, side panel and `/context`; `lib/ctxparts.ts` mirrors `usage.Balance`. `web/src/contrast.test.ts` checks text 4.5:1 and accent/signals 3:1 on every surface tier for all 14 theme/mode pairs; muted text synced to `theme.go`. oxlint 1.96.0, playwright 1.65.2.

## v0.25.0 — 2026-11-26

### Highlights

- The web does everything the TUI does, with the same flat look and themes, and installs as an app.
- A Board for your local task files, an Agents page with cost and speed charts, and Bench runs from the browser.
- New sessions pick a project through a folder browser, plus the agent, model and effort.
- The daemon keeps your PRs green on its own (warden batches and chat sessions) and never merges.

### New

- The daemon keeps warden batch PRs green on its own: red CI, a conflict or open review threads
  start one tend session, and `/tend` in the TUI shows every watched PR. It never merges.
- The daemon also tends the PRs a chat session opens, and the TUI's agents panel shows each session's PRs.
- The web has an anvil favicon and installs as an app (Chrome, and Add to Home Screen on iOS); its page shell opens offline.
- The web Board shows your local task files by status and moving a card updates its file; running agents, what waits on you and the cost sit in a side panel on every page; Bench can start a run; Agents shows cost, tokens, tok/s and runs per hour as text charts.
- The web does what the TUI does: every setting with a typed control, API keys, serve, doctor, a model and effort picker per session, `!cmd` and pasted or dropped images in the composer, /ask and /answer, the theme picker, a header like the TUI's, and adding or switching servers with a pairing code.
- The web's Agents page splits sessions, the CLIs and API agents that are set up, and the missing ones with their install command. New session picks a project (added through a folder browser on the daemon's machine, never a typed path), the agent, its model and effort.

### Fixed

- The web is flat: square corners everywhere, one control height for the stop button, chips and small buttons, a wider chat column, and no highlighted row behind "No results." in the command palette.
- `scripts/eval.sh` scores are deterministic: trials share one smithy binary and a private Go cache, so a launcher rebuild or another process pruning the shared cache no longer grades as a task failure, and an agent that never starts stops the eval (exit 1) instead of counting as a fail.
- Removing an API key or resetting a setting from the web works again (it failed with 415).
- The web's `/` lists the TUI's chat commands (agent, sessions, mode, log, welcome, setup, help, key, tend, remote, bench), `/mode` sets the transcript detail as in the TUI, and light or dark moved to `/theme light|dark`.
- `/tend` on the web shows the daemon's tend mode and each session's PRs in the agents panel.
- The web names every agent the way the daemon's catalog does, Pi and dsh included.
- `smithy daemon --demo` lists only the agents on its PATH, never the host's.
- The command palette closes when you go to another page.
- A web bench run with no passing task says why (exit status, or no task passed) over its last log lines, and "1 saved run" reads right.
- `smithy tasks add "<title>" [dir]` takes the title first; the old `[dir] "<title>"` still works when the folder exists.

### Details

- web: the folder picker, Settings rows and the model dialog's key hints are Sephiro 1.5.0 FileBrowser, SettingsList and Dialog `keys`/`escHint`; the toggle is square through `--sph-radius-full`; `web/src` is split into `lib/`, `components/` and `features/chat/`.
- web: @zovaris/sephiro 1.2.0 → 1.4.0; Temper sets every `--sph-radius-*` token to 0; chat, composer and new-session width 720 → 960px; compact controls at 28px. Palette empty-state workaround until Zovaris/Sephiro#37 ships.
- daemon: `POST /v1/servers` (pair and save), `DELETE /v1/servers/{name}`, `POST /v1/sessions/{id}/shell` and `POST /v1/images`, all for this machine's daemon token only. web: the composer's `/` covers the TUI's chat commands (terminal-only ones: detach, quit, web, are left out); Sephiro Dialog, SegmentedControl, Select and Toggle; first-load budget 30 → 31 KB gzip.
- daemon: `GET /v1/tasks` and `PUT /v1/tasks/status` (task files of the daemon's projects only); `POST /v1/bench/run` and `GET /v1/bench/status`.
- Go: shared test git helpers in `internal/testkit`; `Plural`, `Ago`, `Bytes` in `internal/text`; every home lookup through `internal/layout`; one agent CLI table (`internal/agents/catalog`, `agents.KnownCLIs`); one effort rule, reported as `effort` (`agents`, `levels`, `max`) by `GET /v1/setup`. ADR 0016 records the deferred splits.
- `internal/daemon/tend.go`: a tender ticks every 2 minutes over the PRs of warden cards in
  `pr_open` or `ready`, reads each with `smithy pr-state` in the item's worktree and, for
  `fix-ci`, `sync-base` or `answer-review`, starts `smithy agent --bg --profile auto` (auto
  mode's allow-list and `auto.sandbox`, fail closed) with the tend skill; two tries per action,
  then `needs-you`. `GET /v1/tend` reports it; new setting `tend.daemon` (`off`, `watch`, `fix`;
  default `fix`; user settings only; `auto.paused` holds it to `watch`).
- `internal/daemon`: a session records the PR URLs a `gh pr create` or `smithy pr create` tool call
  printed (`Session.prs`, replayed from `session_tool` events, 20 at most); the tender adds those
  of the session folder's `origin` repository as `TendRef`s with `session` set, after the batch
  cards. `/tend` labels them `session <id>`; the TUI's agents panel shows `PR #n`.
- `web/public/`: `favicon.svg`, PNG icons (192, 512 maskable, 180 apple-touch), `manifest.webmanifest`, `sw.js` (caches only `/` and same-origin static files; never `/v1/`, query strings or non-GET). `index.html` gains description, Open Graph and iOS web-app meta tags.
- `internal/web`: top-level build files (favicon, manifest, service worker) are served as themselves with `no-cache` instead of the SPA's `index.html`; `.webmanifest` gets `application/manifest+json`.

## v0.24.0 — 2026-11-26

### Highlights

- A calmer TUI: one header bar, a short splash, framed pickers and color themes (`/theme`).
- A guided first run (`smithy welcome`): agents, model, API keys and notifications.
- Projects per server: each new session asks which project it works in.
- Settings, keys, shell commands (`!cmd`), images (ctrl+v) and effort right from the chat.
- New agents: Antigravity CLI, GitHub Copilot CLI and Grok Build.
- **One binary per platform.** Each release ships one `smithy-<os>-<arch>`, the full build; `install.sh` and `smithy update` keep the current and the previous version only.

### New

- The README has a clear Usage section (install, update, uninstall) and a Harness section with screenshots; agents get their own install guide in docs/agents.md and every chat key and command is in docs/harness-guide.md.
- The TUI header is one calm bar: smithy, its version and the project on the left, an idle or "N running" pill that breathes slowly and the clock on the right; model, branch, tokens and cost stay in the footer, so nothing shows twice.
- `smithy tui` uses the same one-row header: smithy, its version and the repo on the left, the watcher state and the clock on the right. The big anvil plate is gone; the splash stays the only big anvil.
- `smithy tui` is now `smithy stats`; `smithy tui` still works and says it was renamed. Its panels have square corners and a blank row under each title.
- smithy opens with a short dither-and-anvil splash (under a second); any key skips it, and `ui.splash = false` turns it off.
- First run opens a full-screen welcome, then four steps: the agents found on this machine, the model, your API keys and notifications. `smithy welcome` or `/welcome` walks them again.
- The welcome shows the lit anvil over its dither field, the same one the splash draws, with sparks that hold still under reduced motion.
- Pick a color theme (steel, frost or plum) with `/theme` in the TUI or from the web's command palette; both read the same `ui.theme` setting, and steel stays the default.
- Antigravity CLI (`agy`) replaces Gemini CLI as an agent, and GitHub Copilot CLI and xAI's Grok Build are new agents.
- The agents panel lists the sessions of the folder you run smithy in; `a` shows every project's.
- Each server keeps a list of projects. A new session asks which one it works in, and the
  project stays fixed for that session. Add projects with a folder picker that browses the
  server's machine.
- Settings parity in the TUI: chat gets `/serve on|off`, `/set`, `/unset`, `/keys`, `/key rm`, `/doctor` and `/detach` (quit, the daemon keeps running); the Settings list edits API keys (`key.*` rows) in a masked field.
- Your own skills in `~/.agents/skills` and `~/.smithy/skills` show in `/skills` next to smithy's, and any installed skill runs from the chat as `/name` or `$name`.
- In the chat, `!ls` runs a shell command in the session folder and shows its output; ctrl+v attaches a clipboard image to your next message.
- `/model` changes the open session's model; with no session open, `tab` in the list walks every ready agent, so OpenCode's models show up and can be picked.
- `/effort` sets the open session's reasoning effort (low or medium) for claude and codex.
- An agent can ask you a question in a normal chat, not only inside a warden run; `/ask` pins a
  sample question so you can see and try how decisions look.
- The chat header shows the folder, model, effort, tokens and cost; it no longer animates, and
  the loader is a small four-cell pulse with the live tok/s of the running turn.
- Every picker in the TUI (palette, agent, model, effort, theme, skills, projects) is one framed
  panel: a rounded border, a title bar with `esc`, group headers, an accent bar on the selected
  row and a key footer over the dimmed chat.
- A repeated daemon line, such as serve's missing GitHub CLI note, shows once in the status area
  and leaves it after 20 seconds; `/log` keeps every line.
- **Milestone review in warden.** After a milestone batch merges, warden offers a cheap-model coherence review in rounds (contradictions, duplicated rules, size, docs vs code, TUI vs CLI gaps, or a topic you name); each round's findings go to one fix item.

### Fixed

- The settings page loads in well under a second again: `GET /v1/settings` finds the repo settings file once per request instead of running git for every setting.
- Typing right after the chat opens no longer lands in the first-run picker: a `/` command goes to the chat (`/set linear.team ENG` used to save the model `ENG`).
- Updating no longer repeats the old-install migration note: it runs once, then the old links in `~/.smithy/bin` and `~/.smithy/kind` are gone.
- `smithy skills install` reports skipped symlinked skills (a checkout) in one line.
- The chat's agent now knows it runs inside smithy: it is told about smithy's tools, its commands, code mode and that its tool calls show in the chat.
- TUI fixes from a live check: typing a message while a decision waits keeps its first letter (an option's letter answers only alone, then enter); a message starting with "v" or "?" keeps it too: ctrl+o (or `/mode`) switches the view and `?` alone then enter opens help; modals fit short screens with their footer; a waiting decision shows once and the header says "waiting"; old daemon events and `decision_routed` stay off the status line; `/keys` opens a panel with the in-chat commands; long modal intros wrap.

### Details

- Chat tok/s is estimated from streamed agent text (about four characters per token) over the
  turn's time; tokens and cost come from session usage events.
- Daemon settings API, this machine's token only: `GET /v1/settings` (every setting, masked API
  keys, serve on/off), `PUT|DELETE /v1/settings/{key}` (user file; secret keys refused),
  `PUT|DELETE /v1/keys/{service}`, `PUT /v1/serve` (`auto.paused`), `GET /v1/doctor`.
- `GET /v1/setup` lists the skills in `~/.agents/skills` and `~/.smithy/skills` (`$SMITHY_HOME/skills`) after the bundled ones, with `paths` (name to SKILL.md); `kit.skills` accepts them and `FindSkill` looks in `~/.smithy/skills`. In the TUI, `/name` or `$name` sends "read <SKILL.md> and follow it" plus the rest of the line; `/` and `/help` list the skills.
- Chat `!cmd` runs with `$SHELL -c` in the session folder (2 min timeout, output capped at 256 KiB with escape sequences stripped, last 200 lines shown) and never reaches the agent. A ctrl+v image is saved as a PNG in a private per-chat temp dir and its path is appended to the next message; esc on an empty input drops it.
- `PUT /v1/sessions/{id}/model` (`{"model","effort"}`) sets a session's model and effort; the next message starts a runner with them, and a `session_model` event keeps them across restarts.
- `POST /v1/asks` accepts `ask:<key>` ids; the MCP `ask` tool uses one when no warden card is set
  and writes no card.
- `GET /v1/sessions?dir=` keeps the sessions started in that folder or below (symlinks resolved),
  for the web UI.
- `GET/POST/DELETE /v1/projects` keeps the daemon's projects and default in
  `~/.smithy/projects.json`; `GET /v1/fs?dir=` lists a folder's subfolders for the picker. A
  session started with no `dir` uses the default project.
- **One modal for every picker.** Agent and model (ctrl+l, `/agent`, `/model`, first run), `/skills` and the agents list (tab) open as the same centered box as the ctrl+k palette: filter or title on top, ↑↓ enter esc at the bottom, no per-cell background blocks.
- release: build only the harness build, named `smithy-<os>-<arch>`; `smithy-harness-*` is no longer published (ADR 0015).
- launcher: runs `~/.local/share/smithy/versions/<VERSION>`, else `~/.local/bin/smithy` or `smithy` on PATH with a `smithy update <VERSION>` notice, else prints the install line and exits 3; it no longer reads `~/.smithy/bin` and ignores relative PATH entries.
- `warden doctor` and the version hint name `smithy update <version>` instead of the install line.
- `internal/daemon/prompt.go`: `SystemPrompt` for every chat turn: `--append-system-prompt` for claude, the API loop's system field for `api:` agents (code mode on or off as configured), a marked preamble for other CLIs.
- `smithy auto serve` no longer prints `poll: github: failed to run git` into the chat when it runs outside a git checkout: it skips the github source there quietly.
- **Faster CI.** Go and bun caches; the harness tests split into two jobs (TUI and web, the rest); the demo, every cross-build target and the Windows launcher run only on `release/*` pull requests and on `main`; Blacksmith 4vcpu runners for test, build and demo, 2vcpu for lint, integration, web and the check gate.

## v0.23.1 — 2026-11-25

### Highlights

- **One install, everything in it.** `install.sh` no longer asks harness or skills: it installs the full `smithy` binary and copies the skills into every agent it finds, without Node. `--no-skills` skips the skills.

### New

- `smithy update` updates the binary and the skills to the latest release; `--check` only compares versions.

### Details

- install: `install.sh` always installs `smithy-harness-*` and then runs `smithy skills install` (`--no-skills` skips it); `--harness` and `--skills` are accepted no-ops with a stderr note; `~/.smithy/kind` is gone. ADR 0014 supersedes the skills build as an install choice (ADR 0009); release assets are unchanged.
- update: new `internal/selfupdate` downloads `install.sh` from `main` over HTTPS (30s timeout, 1 MiB cap) to a temp file and runs `sh <file> --update [<version>]`, streaming output and returning its exit code. `--check` reads `releases/latest` (with `GH_TOKEN` when set). A binary other than `~/.local/bin/smithy` (`$XDG_BIN_HOME`) is refused unless `--force`.

## v0.23.0 — 2026-11-25

### Highlights

- See it run: the [demo](https://github.com/Zovaris/smithy/blob/main/docs/demo.md) walks first run, a session, tool calls, a decision and the web on a phone.
- Pick a model from a list instead of typing its name: each agent reports its own models (OpenCode and Gemini over ACP, Claude Code's aliases, each API provider's model list with OpenRouter prices). The web's Model field is a searchable select with the agent default first; `/model` and `ctrl+l` in the TUI show the same list with a filter. "Other" keeps any name you type.
- **One sandbox: the OS one.** The Docker/podman container sandbox is gone. `auto.sandbox` is `off` (default) or `native` (Seatbelt on macOS, bubblewrap on Linux) for Claude Code, Codex and the API backend's shell.

### New

- First run shows every agent CLI and API key on the machine as ready or missing, with the one command that fixes a missing one; Claude Code is found even off PATH. Pick the agent and model new sessions start with (`ctrl+l`, `/agent`, `/model` in the TUI; Setup in the web), and choose what goes into every session: smithy's MCP server and smithy skills (`/skills`) (harness build).
- **Dangerous-command guard, on by default.** An agent's `rm -rf /`, force push to main, `git reset --hard`, disk format, `curl | sh`, `chmod -R 777` or deletion of `~/.smithy` stops and asks you (run once, always allow, deny) in the TUI, web or chat. Nothing else asks. Fetch stays open (HTTPS only); domains you put in `guard.fetch_block` ask the same way, and `smithy guard suggest --add` allows GitHub, model APIs, package registries and docs sites in one step.
- The daemon runs agent sessions: start one with an agent, a folder and a first message, keep talking to it, stop it, and see every session with its status (harness build).
- **One command.** `smithy` (harness build) starts the daemon in the background when none runs and attaches; it keeps working after you quit, exits on its own after 30 idle minutes, and `smithy stop` ends it. `smithy --standalone` runs a private daemon that stops with the chat.
- API-backend costs now come from OpenRouter's public price list, refreshed daily and kept for offline use, so new models are priced without a smithy release.

### Fixed

- A permission question shows the whole call, and secrets in session output are hidden before they are saved.
- The background daemon no longer exits while a session is still working.
- Stopping `smithy auto serve` waits for the cycle it is running.

### Details

- daemon: stopping a session waits (up to 10s) for its runner goroutine to finish its last store writes, so a stopped turn can no longer write after the stop returns or overwrite the status of the turn that resumes it.
- lint: golangci-lint v2.15.0 (`.golangci.yml`: errcheck, govet, staticcheck, gosec, revive, gocritic, ineffassign, unused, misspell, bodyclose, unconvert; both builds) runs in the CI `lint` job and in `tests/run.sh` when installed; each disabled rule carries its reason in the config. The CI `web` job adds `bun check` (type check) and Oxlint (`npm run lint`, warnings fail). Every finding is fixed or marked with a reason.
- models: new `internal/models` discovers each agent's models (ACP `session/new` config option or `models` field; `opencode models` as fallback; Claude Code aliases plus `model` from `~/.claude/settings.json`; `/v1/models` of Anthropic, OpenAI, DeepSeek, OpenRouter and Ollama, Gemini `v1beta/models` with generateContent) and caches each list in `~/.smithy/cache/models/<agent>.json` for a day, keeping the last good list when a refresh fails. `GET /v1/agents/{id}/models[?refresh=1]` serves it per server; `acp.Models` opens a session without prompting to read the list.
- demo: `smithy daemon --demo` runs every session on a scripted agent (read, edit, test run, one decision; no CLI or key). `demo/run.sh` records the TUI with VHS (`demo/tui.tape`) and the web with Playwright (`web/scripts/demo-shots.mjs`, `DEMO_CHROME` for an installed browser) on a throwaway home; the CI `demo` job uploads the tape and screenshots as the `demo` artifact. `docs/demo.md` shows the flow.
- tui: the chat composer is three rows tall by default, grows with its text up to ten rows then scrolls, and shrinks back after sending; shift+enter, alt+enter or ctrl+j break the line (footer hint), pasted newlines are kept, and the footer drops its last hints before the agent and cost when narrow.
- tui: in 256-color terminals the steel dither ramp uses the grey indices 233–239 instead of downsampled hex, so the header no longer turns navy.
- daemon: claude sessions run with `--output-format stream-json --verbose`; each tool call (name, args, output, error, time) becomes a `session_tool` event and the result line gives the reply and usage, instead of raw JSON as text. `ToolEvent` gains `took`.
- tui: chat rebuilt on the Claude Design canvas (Steel tiers, anvil header that moves only while a session works, decision strip with ember button, minimal / expandable / verbose blocks, agents side panel, floating ctrl+k palette). The composer is a textarea; `/` opens a filterable popup with every command and its description, `@` completes files, `?` opens help. The first message starts a session on the last used agent (`POST /v1/sessions`), later ones go to it; session messages, tools, diffs and cost render per session, tab switches between them. New commands: /new, /sessions, /stop, /connect, /web, /remote, /log. Daemon events (daemon_up, poll errors) go to a status line and /log, never the transcript; esc clears the input instead of quitting. Screenshots at 160x48 and 100x30 in `docs/design/tui-v023/`.
- web: Temper design for approval (Sephiro theme `web/src/theme/temper.css`, light/dark, mock and screenshots in `docs/design/web-v023/`).
- web: rebuilt on Temper. Sessions sidebar with status per session, centered conversation (markdown, folded tool calls, inline decisions with ↵ for the safe answer), one composer with `/` commands and skills, right rail with Changes (diff, line comments sent with the next message), Decisions and Agents; new-session page picks folder, agent and model and starts from a skill. Phone: one column, sessions and changes as bottom sheets, composer pinned. Light/dark follows the system with a toggle. Talks to `/v1/sessions`, `/v1/decisions`, `/v1/guard`; old `#/sessions?s=` links still open. Screenshots of every flow at 1440 and 390 px in `docs/design/web-v023/built/`.
- remote: several daemons at once. `smithy servers [list|add|rm|use|discover]` keeps saved servers in `~/.smithy/servers.json` (0600) with status per server (online, version, ready agents, sessions); `discover` reads `tailscale status --json`, probes each online peer in parallel (2 s) and caches 5 min. Bare smithy and `smithy chat` take `--server <name|url>` / `SMITHY_SERVER`, else the saved default; `smithy attach <url>` stays. `/connect` in the TUI is a picker: local, saved servers with their agents and their sessions grouped under each, Tailscale peers running smithy, and Enter host; the pick is saved as default and the chat reconnects there (a session picked on another server opens after the switch). The web sidebar lists the other servers with status and sessions and switches the tab to one through the daemon's new `/v1/servers` and `/v1/servers/<name>/v1/...` proxy (daemon token only).
- daemon: `daemon.listen` adds a second listener for other machines (see the security line below for what it accepts). `smithy pair` makes a one-time code (5 min, one use) that `smithy servers add <name> <url> --code` trades at `POST /v1/pair` for a device token; `smithy pair list|revoke` manage devices (`~/.smithy/daemon.devices.json`, hashes only). `GET /v1/hello` is the one public route (smithy, version) so discovery can tell a daemon. No mDNS, no QR yet.
- daemon (security): `daemon.listen` accepts only a Tailscale IP (100.64.0.0/10, fd7a:115c:a1e0::/48) since the listener is plain HTTP; other addresses (LAN, `0.0.0.0`) are refused with a pointer to a TLS proxy such as `tailscale serve`. The remote listener takes paired device tokens only, never the daemon token. `POST /v1/guard/suggested`, `PUT /v1/setup/kit` and `POST /v1/setup/skills/install` need the daemon token, so a paired device cannot widen `guard.fetch_allow` or change settings. Wrong pairing codes lock out only their own address for 15 minutes (5 tries) instead of burning every open code after 50 failures anywhere.
### Highlights

**One sandbox: the OS one.** The Docker/podman container sandbox is gone. `auto.sandbox` is `off` (default) or `native` (Seatbelt on macOS, bubblewrap on Linux) for Claude Code, Codex and the API backend's shell.

### Details

- New `internal/guard` and `smithy guard check|hook|list`: blocklist regexes (defaults plus `guard.block`), `guard.allow` skips, `guard.enabled` (default true). The API loop's shell tool runs it after its rules; Claude Code gets it as a PreToolUse hook through the run's kit settings. Questions go to the daemon as `guard:<key>` asks (`POST /v1/asks` now accepts that id); no daemon or no answer within `ask.timeout` denies; "always allow this pattern" appends the pattern to the user's `guard.allow`.
- New `internal/guard` and `smithy guard check|hook|list|fetch-check|suggest`: blocklist regexes (defaults plus `guard.block`), `guard.allow` skips, `guard.enabled` (default true). The API loop's shell tool runs it after its rules; Claude Code gets it as a PreToolUse hook through the run's kit settings. Questions go to the daemon as `guard:<key>` asks (`POST /v1/asks` now accepts that id); no daemon or no answer within `ask.timeout` denies; "always allow this pattern" appends the pattern to the user's `guard.allow`.
- Fetch guard: the API loop's fetch is open outside the OS sandbox (`auto.sandbox_domains` still bounds sandboxed runs) and checks `guard.fetch_block` / `guard.fetch_allow` domain globs, redirects included; the egress proxy runs the same check on allowed tunnels. `GET /v1/guard` returns the lists and suggested hosts, `POST /v1/guard/suggested` adds them. `guard.enabled`, `guard.allow` and `guard.fetch_allow` are read from the user config only, so a repo can't loosen the guard; an allow rule cancels only the block match in its own command part; an unreadable hook event denies.
- Removed: `auto.sandbox container`, `auto.sandbox_image`, `auto.sandbox_network`, `auto.sandbox_memory`, `auto.sandbox_proxy_binary`, the `smithy-proxy` sidecar and its networks, docker/podman detection, and `sandbox/Dockerfile`. A user config still on `container` stops workers with a message to set `native` or `off`; `smithy doctor` fails on it.
- `smithy proxy serve` runs natively and now listens on `127.0.0.1:8877` by default (was every interface), so bound keys stay on this machine.
- `smithy cleanup builds` no longer lists `smithy-*` images; `smithy uninstall` still removes the images and networks older versions left, when docker or podman is on PATH.
- `internal/wait`: `TestMainEventsOption` no longer fails when the first poll starts after the test's update; the fake `gh` marks served calls and the test writes the change only after the baseline poll.
- `GET /v1/setup` (detected agents, default agent/model, kit, installed skills and MCP servers per harness), `PUT /v1/setup/default`, `PUT /v1/setup/kit`, `POST /v1/setup/skills/install`. Sessions take a `model` (`AGENT_MODEL`, refused if it starts with `-`); `GET /v1/sessions` adds `last_model`. New settings `session.agent`, `session.model`, `kit.mcp`, `kit.skills`; the CLI runner adds the folders of CLIs found off PATH (`~/.claude/local`, `~/.local/bin`, Homebrew…) to the agent's PATH. Screenshots in `docs/design/setup-v023/`.
- `POST /v1/sessions`, `POST /v1/sessions/{id}/messages`, `POST /v1/sessions/{id}/stop` and `GET /v1/sessions`; session events (messages, live text, tool calls with args and output, diffs, usage, status) stream on `/v1/events` with the session id. `api:` sessions run in the daemon and turn a refused tool call into a `perm:<id>/<n>` decision; other agents run `smithy agent` per turn. Chat-thread replies reach the session; sessions left running by a stopped daemon show as failed.
- `smithy chat`/bare `smithy` auto-start the daemon (`daemon.StartBackground`) and show "background, smithy stop ends it" in the footer; `--standalone` runs `daemon.Standalone` in-process on a free port without `daemon.json`.
- New `daemon.idle_exit` (default `30m`): a `--bg` daemon exits with no open event streams, no API requests, no orchestrator session and no planning for that long; `smithy daemon --idle-exit <d>`.
- New `smithy stop` (SIGTERM, waits 10s). `GET /v1/state` reports `version`; the chat warns on a mismatch, below the replayed history.
- `apiloop.Cost` reads `https://openrouter.ai/api/v1/models` (cached at `~/.smithy/cache/model-prices.json`, refetched after 24h, last good cache kept when offline or the answer is bad) instead of the hand-kept table; an unlisted model still has no cost, never a guess.
- daemon: a permission question shows the whole tool call, and session tool output and text are redacted before they are stored.
- daemon: a working session counts as running work, so the idle exit never stops the daemon under it.
- auto: `smithy auto serve` waits for the cycle in flight before it stops.

## v0.22.0 — 2026-11-25

### Highlights

**Your own API keys.** smithy can run its own agent on your Anthropic, OpenAI, Gemini, OpenRouter, DeepSeek or Ollama key, with no CLI needed (harness build).

**Stored keys are encrypted.** `~/.smithy/auth.json` is now encrypted at rest, and older files are converted on first use without losing keys.

**Code mode, off by default.** The API agent can run one small JavaScript program that calls its tools, once you turn it on.

**A benchmark.** `smithy bench` runs smithy's own task set and compares runs.

### New

- `smithy bench run --agent <cli>` runs smithy's own 20-task benchmark and records pass rate, time, tokens and cost.

- `smithy bench compare <a> <b>` shows how one run did against another; the web UI has a Bench screen with the same view.

### Details

- `~/.smithy/auth.json` is sealed with AES-GCM under `~/.smithy/auth.key`, kept next to it; an existing plaintext `auth.json` is encrypted in place on first use, keys kept. No OS keychain, no password prompts. Under `--profile auto` the claude and opencode allow-lists deny reading both files, but any process running as the user can read them unless the optional OS sandbox (`auto.sandbox`, off by default) is on.

- `smithy agent --backend api --model <provider>/<model>` (and `auto.agent api:<provider>/<model>`, harness build) runs smithy's own agent loop (`internal/apiloop`) on the key from `smithy auth set <provider>`. Provider adapters: Anthropic (prompt caching), OpenAI (Responses API), Gemini, and OpenRouter, DeepSeek or Ollama through openai-go's Chat Completions. Text streams to the log; tool, permission and usage events match the CLI paths; 429/5xx are retried with backoff; cost comes from list prices or the provider's reported cost (ADR 0012).

- Code mode (`agent.code_mode`, off by default): the API loop can offer `run_code`, one JavaScript program calling the loop's tools through typed `tools.<name>(args)` bindings, each call still permission-checked. It runs in QuickJS compiled to WebAssembly (fastschema/qjs on wazero, no cgo) with a 64 MB memory cap, a 30 s time cap and no files or network (ADR 0013).

- `internal/apiloop/tools`: the API loop's core tool set: read (numbered lines, offset/limit paging, 2000 lines / 50 KB cap), write, exact-match edit, apply_patch for OpenAI models, shell (timeout, output over 50 KB saved to a file), glob and grep (`internal/search`, 100 results), fetch (https, `auto.sandbox_domains` hosts and redirects only). Every call passes the `--profile auto` rules (AutoTools allowed, AutoDenied and SecretDenied first, symlinks resolved, shell lists and pipelines checked part by part, substitutions refused); a refused call becomes a decision. The rules are a best effort: without a sandbox the agent's shell can read anything the user can.

- `internal/bench`: 20 fixture Go repos (bugs, features, refactors, docs) with tests as the oracle and a reference solution each; every task runs in a fresh git repo through `smithy agent --profile auto`, tests are restored before grading, results go to `~/.smithy/bench/<id>.json`. `api:` agents wait for the api backend.

- `smithy bench runs` lists saved runs; runs are named by id, unique prefix, `latest~N` or file path; `compare --json` gives the machine form. The daemon serves `GET /v1/bench` and `GET /v1/bench/compare?a=&b=` (ids only, no paths) to the web UI's plain Bench screen.

- API backend `--readonly` offers only read, glob and grep, and `Permit` refuses every other tool.

- API backend under `auto.sandbox native` runs shell commands under the OS sandbox (Seatbelt on macOS, bubblewrap on Linux; same writable and secret paths as claude workers, no network); `auto.sandbox container` refuses `api:` workers. Off (default) is unchanged.

- API loop shell: commands run in their own process group (Windows: `taskkill /T`), so a timeout or cancel kills background children too. Long output goes to a per-run temp dir removed when the run ends.

- API loop `read` refuses non-regular files (devices, fifos) and reads at most 64 MB; `fetch` dials through `HTTPS_PROXY` when set, otherwise refuses hosts resolving to loopback, private, link-local or CGNAT addresses.

- API loop: a retried reply no longer repeats text already streamed; cost needs an exact model id or one with a snapshot date (`-20250929`, `-2025-08-07`, `-latest`), adds mini/nano rows, and is unknown (nil) for other models.

- Code mode: the WebAssembly memory cap is the documented 64 MB (was twice that); inner tool calls report tool and permission events through the loop's sink.

- `auth.json` and `auth.key` writes fsync the file and its folder; an empty `auth.json` holds no secrets and no longer blocks `smithy auth set` (a `.bak` beside it is left alone).

- Config lock: a stale lock is taken over by an atomic rename and a pid recheck, so two writers can't both proceed.

- `smithy bench`: SIGINT/SIGTERM kills the running agent and oracle process trees and removes the temp repos (unless `--keep`); the oracle kills its whole process group on timeout.

## v0.21.0 — 2026-11-25

### Highlights

**Same tools in every CLI.** `smithy mcp` gives every agent smithy drives the same board, search, secret calls and questions, whatever the CLI (harness build).

**More agents.** Gemini CLI, OpenCode and other agents that speak ACP run under smithy with their tool calls, usage and permission requests shown like the others.

### New

- When every account of one harness is limited, a pool run carries on with the next harness in `pool.order`.
- A failed `smithy auto serve` issue gets one more try on a stronger model.
- The weekly report and History show what happened to each auto PR.
- Releases bundle ripgrep, and `smithy search --code` searches the whole repo fast.
- smithy installs to `~/.local/bin`, and `smithy uninstall` removes it cleanly.

### Fixed

- OpenCode runs follow the same allow-list as Claude and can't read your keys; `smithy doctor` warns when a CLI can't block those reads.
- Help is clearer, and a mistyped command or option suggests the right one.
- The web UI is built in CI instead of committed to the repo.

### Details

- `smithy help` teaches the tool: a short intro, then the commands people run grouped as Start here, Daily, Accounts and secrets and Maintenance (harness-only commands marked "(harness build)" in the skills build); `smithy help --all` adds the commands the skills call. `smithy help <command> [sub]` and `<command> --help` show one layout: summary, usage, examples, see also and exit codes, wrapped to 80 columns, colored only on a terminal without `NO_COLOR`. An unknown command or option suggests the closest one (`did you mean …?`) instead of dumping the list, and a usage mistake prints only that command's usage line.

- `pool.order` (e.g. `claude,codex`): when every account of one harness is limited, a pool run continues on the next pooled harness, logs the switch as a `pool_fallback` event and goes back once the limit resets.

- The built web UI is no longer committed (ADR 0011): `npm run build` in `web/` writes the git-ignored `internal/web/dist/app`; without it the harness build serves a committed placeholder page saying how to build it, so a clean clone builds without Node. CI and the release build the UI first, the release fails if the placeholder would ship, and the stale-dist check is gone. `.gitignore` covers coverage, test and editor output.

- `internal/acp`: a stdlib JSON-RPC client for one ACP prompt turn (initialize, session/new, session/prompt); it offers no fs or terminal capability and refuses those requests.

- `smithy agent` with `AGENT_PROTOCOL=acp`: `gemini --experimental-acp` or `opencode acp`; message chunks go to the log, completed or failed tool calls and permission answers to `tool` and `permission` events, usage to the sidecar and a `usage` event; read-only runs reject permissions and log a decision; the agent gets 5 s to exit after its turn before its group is killed.

- `decisions.Add` and `usage.Write` exported for that path.

- Install layout (`internal/layout`): versions in `$XDG_DATA_HOME/smithy/versions/<v>` (default `~/.local/share`), dev builds in `.../smithy/dev`, the command at `$XDG_BIN_HOME/smithy` (default `~/.local/bin`); Windows `%LOCALAPPDATA%\smithy\versions` and `%LOCALAPPDATA%\Programs\smithy`. `install.sh` migrates `~/.smithy/bin/<v>` (leaving links there), offers the PATH line on a terminal (default no) and records the file in `~/.smithy/path-added`. The launchers (`shared/smithy`, `smithy.cmd`) look in the new layout first, then the old one; `smithy setup path add`, `smithy cleanup builds` and `smithy doctor` follow.

- `auto.sandbox_proxy_binary` unset now defaults to `~/.local/share/smithy/smithy-linux-<arch>` (`$XDG_DATA_HOME`), falling back to the legacy `~/.smithy/bin/smithy-linux-<arch>` when only that one exists.

- `smithy uninstall [--yes] [--purge [--confirm-purge]]` and `uninstall.sh`: remove only what smithy installed. `smithy skills install` now records the skill folders it writes in `~/.smithy/installed-skills`, so uninstall never touches other skills.

- `smithy auto serve` checks the PRs of launched items each cycle and records an `outcome` event per change; `smithy report week` lists them under "Auto PR outcomes" and the TUI History view shows them as results.

- opencode runs under `--profile auto` follow the same allow-list as claude, and opencode (auto and the intake planner) can no longer read `~/.smithy/auth.json` or other secrets. `smithy doctor` says when the configured CLI can't deny those reads.

- `internal/agents/guard.go`: `OpenCodePermission` builds ordered `OPENCODE_PERMISSION` rules from `AutoTools`/`AutoDenied` plus read/edit denies on the secret paths (`--readonly`: edit denied, bash denied, secret reads denied); `SecretGuarded` names the CLIs that can deny secret reads (claude, opencode). codex, gemini, pi, cursor and dsh keep running unchanged; the limit is documented in `smithy agent` help and reported by `smithy doctor`.

- `smithy mcp [--readonly]` (harness build, `internal/mcp`): a stdio MCP server, newline-delimited JSON-RPC 2.0 (protocol 2024-11-05 to 2025-06-18), with `search`, `board_list`/`board_show`/`board_claim`/`board_set` (claims held by the run's card), `secret_call` (the egress proxy in process: bound hosts and methods, asks held for approval, key scrubbed from the response) and `ask` (records the question on smithy daemon, shows it on the run's warden card as needs_decision and waits for the daemon's answer). Unknown arguments, wrong types, oversized or multi-line values are refused; output is capped at 64 KB and cleaned of escapes. `smithy agent` injects it into every run through the kit (`SMITHY_MCP_CARD` from the run's card; `--readonly` runs get search and board reads only; not into container runs or a custom `AGENT_CMD`), and `--profile auto` allows `mcp__smithy`.

- Added: `auto.retry_stronger` (default `true`): the first `smithy auto report <ref> blocked` for a launched issue requeues it at the head of the queue on the next tier (cheap → mid → strong; unlabeled → strong), prints `auto retry <ref> on <tier>` and records a `retry_stronger` event; a second failure or one on strong is reported blocked.

- Injection kit (`agents.Inject`): per run, smithy can give a driven CLI MCP servers, skills, an appended system prompt and settings without touching the user's global config. Claude gets `--mcp-config`/`--strict-mcp-config`, `--plugin-dir`, `--append-system-prompt` and `--settings` (merged with smithy's own note and sandbox settings); codex a `CODEX_HOME` under the run dir with a `smithy` profile (auth linked from the user's home); opencode `OPENCODE_CONFIG_DIR`; gemini a settings file through `GEMINI_CLI_SYSTEM_SETTINGS_PATH`; pi `--skill` and `--append-system-prompt`. Pieces a CLI can't take are returned as unsupported.

- `smithy search --code [--regex] "<query>"` searches the whole repo (ignored, hidden and binary files skipped) through the new `internal/search`: the ripgrep shipped next to the binary, rg on PATH, `git ls-files` in a repo or a stdlib walk, with caps on matches, line length (220) and bytes (64 KB); `SMITHY_RG=<path>|off` overrides. Docs search is unchanged.

- Releases ship ripgrep 14.1.1 per platform as `smithy-rg-<os>-<arch>` plus `ripgrep-LICENSE.txt` (MIT or Unlicense): `scripts/fetch-ripgrep.sh` downloads each archive against pinned sha256 sums, and the build attestation covers them. `install.sh` installs it next to smithy after the same checksum and attestation checks, best effort.

- `smithy mcp`'s `ask` records its question on smithy daemon (new `POST /v1/asks`, `decide:<batch>/<item>/<key>` ids only) and reads the answer back from the daemon (new `GET /v1/decisions/{id}`), never from the warden card, which a worker can write; with no daemon running, `ask` refuses. `--profile auto` denies Edit/Write on warden card JSON and reads of `~/.smithy/daemon.token` (Read, shell, and the native sandbox's `denyRead`).

- `smithy proxy approve|deny` refuses under `SMITHY_AGENT_PROFILE=auto`, and `--profile auto` denies `smithy proxy approve|deny`, `smithy chat`, `attach`, `web` and `tui`: answers come only from the user's channels.

- ACP runs under `--profile auto` check each permission request against the auto rules: commands must match an `AutoTools` Bash rule and no `AutoDenied` one (compound, piped, redirected or `$` commands rejected), edits stay inside the worktree and off denied paths, reads off secret paths; fetch, delete, move and unclassified requests are rejected and logged as decisions. `acp.Permission` carries the tool kind, command and paths.

- `SecretDenied` adds glob and variable forms (`~/.*`, `$HOME`, `${HOME}`, `.smithy/auth*`, `*.s*/id_*`, bracket globs, `id_rsa`/`id_ed25519`/`id_ecdsa`); only the native or container sandbox fully protects secrets.

- `smithy search --code` (git and walk engines) reads only regular files, so a tracked symlink to a file outside the repo is skipped.

- An ACP run stops its child after a protocol error too, not only after a clean turn.

- `smithy agent` removes the temp `smithy-kit-*` dir (MCP config, a `CODEX_HOME` linking `auth.json`) after a run without `--log`.

- The launcher no longer re-points `~/.local/bin/smithy` at a checkout's dev build; only versioned installs are linked.

- `smithy uninstall --purge` and `uninstall.sh --purge` remove the smithy home only when it is smithy's (a `.smithy-home` marker, written by `install.sh` on a fresh home, or smithy's own files and nothing else); otherwise they refuse and say why.

- `install.sh`'s migration from `~/.smithy/bin` never deletes: a version or dev build already at the target stays, and the old copy is kept.

- Uninstall removes a copied (not linked) `~/.local/bin/smithy` when it matches an installed version byte for byte, and `uninstall.sh` on Windows (Git Bash) removes `%LOCALAPPDATA%\smithy` and `%LOCALAPPDATA%\Programs\smithy`.

- Warden workers get `SMITHY_WARDEN_ITEM=<batch>/<item>`, and `smithy auto report` refuses when it is set: only the orchestrator reports, so a worker can't trigger `auto.retry_stronger` itself.

- `TestWebScreensServed` skips when only the placeholder web UI is embedded, and fails instead when `SMITHY_REQUIRE_WEB_BUILD` is set (CI's harness job sets it after building the UI).

## v0.20.0 — 2026-11-25

### Highlights

**A web UI.** In the harness build, `smithy web open` shows your sessions, decisions, agents and board in the browser.

**Answer from chat.** The daemon posts each session in its own Telegram topic, Slack thread or Discord thread, with buttons to answer decisions, and your reply there goes to that session.

### New

- **Ideas from chat:** write `idea: <what you want>` in the main Telegram chat and smithy plans it, then adds the tasks to the board only after you say yes.

- **Weekly report:** `smithy report week` says in plain words what shipped, what failed, the time and cost per harness, and which decisions wait on you; the daemon posts it every Monday if you turn on the `report` kind.

- **Who may answer:** the chat connectors only listen to the users you list in `connect.telegram.users`, `connect.slack.users` or `connect.discord.users`.

### Details

- Chat intake: a main-chat message from a listed user that starts with `idea:` or `/idea` is planned by a read-only `smithy agent` (smelt plan, idea fenced as untrusted data, at most 12 `TASK:` lines kept, 20 min timeout) in the daemon's working directory; the plan is recorded (`intake_plan`) and asked as decision `intake:<id>` (yes/no) in the main chat; yes adds the tasks to the board as todo with label `intake`, no adds nothing.

- `internal/connect`: one notification layer (each enabled connector gets a note once, kinds per connector via `connect.<name>.kinds`), a `Connector` interface (thread, send, update, buttons, receive) and the Telegram connector (forum topics, inline keyboards, `getUpdates` long polling, token only from `smithy auth`).

- Kinds `pr_merged` and `ci_red` are new and on by default for connectors.

- `internal/report` and `smithy report week`: the last full week (Monday to Sunday) from the events log; open decisions are items whose latest stage is `needs_decision` or `ready`. Time per harness counts `working` spans of items that reported usage. `smithy daemon` posts it once per week (kind `report`, opt-in: add it to `connect.<name>.kinds`) from Monday 09:00 local.

- `smithy daemon` feeds it from its store (cursor `notes:connect`, no replay of history), answers decisions from button presses through the same path as `/v1/decisions`, records topic replies as `user_input` events (`via: chat`); inbound is off until `connect.telegram.users` lists who may answer, and a button counts only on the message that asked it, and turns off serve's own Telegram flush when a connector is set up.

- Discord connector: a public thread per session in `connect.discord.channel`, button components for decisions (five per row, every press acknowledged), the Gateway (GUILD_MESSAGES and MESSAGE_CONTENT intents) for thread replies and presses, only from `connect.discord.users` in the channel's own server; token only from `smithy auth set discord`, origins fixed in code, mentions off, markdown escaped. It shares the stdlib websocket client in `internal/connect/ws.go` with Slack, which now also rejects masked server frames, oversized or fragmented control frames and stray continuations.

- Slack connector (`internal/connect/slack.go`): Socket Mode over a stdlib websocket client (`ws.go`, only `wss://*.slack.com` URLs), a thread per session rooted at a message naming it, Block Kit buttons for decisions, `chat.update` to show the answer; tokens `slack` (`xoxb-`) and `slack_app` (`xapp-`) only from `smithy auth`; inbound only from `connect.slack.channel` and users in `connect.slack.users`, bots and edited or system messages ignored, every envelope acknowledged.

- Web UI shell (harness build): `web/` (Preact, `@zovaris/sephiro` 1.2.0, Vite) with smithy's
  Steel theme, hash routing for sessions, decisions, agents and board (alt+1–4), and an auth
  gate. Built into `internal/web/dist`, embedded with `go:embed`; the daemon serves it at `/`
  (loopback, or `*.ts.net` for a login in `daemon.allow`) with a strict CSP. ADR 0010.

- `smithy web [open]` prints or opens the daemon's web link with the token in the URL fragment.

- CI `web` job: Vitest, typecheck, the 30 KB gzip first-load budget, and a stale-dist check.

- Web UI screens over `/v1/events` (fetch-streamed SSE, resumes after the last seq): sessions
  with the chat transcript in minimal, expandable and verbose modes (`v`), virtualized for 10k
  messages; decisions answered through `/v1/decisions`; agents; a board by session state; and
  the ctrl+k command palette. Each screen is its own chunk.

- Connector kinds: with no `connect.<name>.kinds` and no user-set `notify.kinds`, a connector now sends the daemon defaults (notify kinds plus `pr_merged` and `ci_red`); before, the `notify.kinds` default silently dropped them. `report` is no longer on by default.

- `POST /v1/decisions` refuses cross-site requests: the body must be `Content-Type: application/json` (415 otherwise), `Sec-Fetch-Site: cross-site` and an `Origin` whose host is not the request host get 403; the daemon client sends the JSON type.

- Intake review: the approval message lists each task with its body (first 300 characters, line breaks kept, up to 3500 characters in chat), and the board source of `smithy auto` skips tasks labelled `intake` until someone removes the label after reviewing them.

- Every `--readonly` claude run (the intake planner among them) carries the same secret deny rules as `--profile auto` (`agents.SecretDenied`: `Read` and shell access to `~/.smithy/auth.json`, pool accounts, ssh, gh, aws, netrc).

- The secret scan (`smithy proof`, `proof.Redact`) also knows Telegram and Discord bot tokens and Slack app tokens (`xapp-`); `proof.Secret` names the rule a string matches.

- Chat intake drops a plan whose task title or body matches a secret scan rule (`proof.Secret`), and logs only the rule name.

- The events log masks secret-looking strings in `detail` before writing (`proof.Redact`), and the weekly report clips an orchestrator error to 80 characters and redacts its whole text.

- Connector sends that fail are queued in `connect.json` (at most 256, oldest dropped with a log line) and retried by the hub with backoff (5 s doubling to 10 min) until they land, so a chat outage no longer loses decision prompts after the notes cursor moves on.

- Telegram: the `getUpdates` offset is kept in `~/.smithy/telegram.offset` so a restarted daemon does not reprocess presses and replies.

- Connectors honour HTTP 429: Telegram `parameters.retry_after`, Slack `Retry-After` and Discord `retry_after` are waited out (at most a minute, three tries) before the send fails into the retry queue.

- The intake planner runs under the daemon context (stopped on shutdown) and keeps at most 1 MiB of its stdout and 4 KiB of stderr.

- Discord Gateway: a full 64-event buffer now makes the reader wait up to 10 s for `Receive` before dropping an event, and a drop is logged through the hub instead of happening silently.

- `smithy doctor` warns when `daemon.allow` is set: the daemon trusts `Tailscale-User-Login` on `*.ts.net` requests, so it trusts any local user on this machine; the setting description says so.

## v0.19.0 — 2026-11-24

### Highlights

**A chat for the harness.** Run `smithy` in the harness build and you get a fullscreen chat with your agents. It stays fast even on long sessions, works with the mouse, and keeps anything waiting on you pinned at the top.

**Install without Node.** `smithy skills install` puts the skills in every agent CLI you have. No `npx` needed.

**The installer asks what you want.** `install.sh` asks "harness or skills?" and remembers your answer on `--update`.

### New

- **Chat modes:** press `v` to switch between minimal, expandable and verbose.
- **Agents and commands:** `tab` shows your agents, `ctrl+k` opens a command palette, and `/` runs commands.
- **`smithy doctor --fix`:** fixes the problems doctor finds, asking before each one.
- **`smithy cleanup builds`:** frees space from old smithy versions, images and unused worktrees. It shows what it would delete first.

### Fixed

- `install.sh --update` works without Node.
- `doctor --fix --yes` never grants permissions without asking you.

### Details

- Added: `smithy doctor --fix` lists each fixable check with its exact change (remove a stale `daemon.json`, `chmod 600` the daemon token, add `Bash(smithy pr merge:*)` to `permissions.allow` in `~/.claude/settings.json`) and applies it on `y`; `--yes` applies all except the permission grant, which needs an explicit `y`, and without a terminal it applies none. It only touches your own files and prints what changed.
- Added: `smithy cleanup builds` lists old smithy builds in `~/.smithy/bin` (keeps the current one and one previous; per-checkout dev builds after 14 days), stale `smithy-*` container images other than `auto.sandbox_image`, and unlocked worktrees of the current repo with no changes, no untracked and no ignored files, with no commits beyond the base branch, with the space each takes; `--yes` deletes them. Worktrees with uncommitted changes are never touched.
- `install.sh` asks "harness or skills" on a terminal (default skills), takes `--harness` / `--skills`, installs the skills build without a terminal (and prints how to install the skill files), and `--update` keeps the installed kind and updates the skills with `smithy skills install` when Node is missing.
- Added: `smithy skills install [--harness <name>...]` installs the skills without Node: it downloads the release's `smithy-skills.tar.gz`, checks it against `checksums.txt` and copies the skills into each detected harness's skills folder (symlinked skills are left alone; installed skills are replaced, local edits included). The release publishes the archive; `install.sh` offers it after installing the binary (a hint without a terminal); `npx skills add` still works.
- Added: `smithy chat [url]` (harness build; bare `smithy` opens it on a terminal, else prints usage): a fullscreen chat over a local or remote daemon with the input pinned at the bottom. Events stream from `/v1/events` and resume after the last seq on reconnect. The transcript is virtualized: only visible rows are wrapped and drawn, and a benchmark test keeps a frame of a 10k-message session under 5 ms.
- `smithy chat` interaction: wheel scroll and click to focus; a click opens or closes a tool block. `v` (empty input) cycles minimal (a run of tools on one line), expandable (one header per tool) and verbose (every tool open, thinking and turn stats). `tab` opens the agents overlay, `ctrl+k` a command palette (waiting on you, actions, sessions, settings), and `/mode`, `/agents`, `/palette`, `/answer`, `/help`, `/quit` work in the input. Decisions waiting on you stay pinned at the top; an option's key or a click posts the answer to `/v1/decisions`.

## v0.18.0 — 2026-11-24

### Highlights

**A board and a daemon.** In the harness build, `smithy board` is a built-in tracker that can sync with Linear, and `smithy daemon` runs the autonomous loop behind a local API.

**Attach from a terminal.** `smithy attach` connects a terminal to the daemon, shows live events and lets you answer waiting decisions with the number keys.

### New

- The `smithy tui` dashboard has a History tab (key `0`) with the finished work of the last 30 days.
- The `smithy tui` dashboard has a new steel look, and a setting keeps its animation still.

### Fixed

- The `smithy tui` header draws the anvil again.

### Details

- CI runs lint, tests (one job per build), integration and builds as parallel jobs behind a `check` gate; pull requests build one target per OS, main builds every release target.
- `smithy tui` header draws the anvil again, shaded in Steel with Bayer dither and ember sparks.
- Added: `smithy board` (harness build), a built-in tracker in the SQLite store: `add`, `list`, `show`, `set`, `claim` (with expiry) and `sync`. `auto.sources board` lets the watcher read it. With `board.linear_sync true` it syncs with Linear by field ownership: Linear owns title, body, priority and labels, the board owns state, claims and PRs; edits are polled with an `updatedAt` cursor.
- Added: a harness build (`go build -tags harness ./cmd/smithy`, released as `smithy-harness-<os>-<arch>`) beside the stdlib-only skills build, with a SQLite store (`~/.smithy/smithy.db`, WAL, append-only events, migrations) on pure-Go `modernc.org/sqlite` (ADR 0009). In the skills build, `smithy daemon`, `attach` and `board` say how to get it.
- `smithy tui` restyled to Steel (TK-28): steel background tiers instead of boxes (a border only on the focused block), dim/base/strong text tiers, one ember for what runs or has focus, `?` for what waits on you, a half-block gradient header with ember sparks, a Bayer shimmer on running items and a dithered progress edge. Motion runs at 15 fps only while something moves; the new `tui.reduce_motion` setting keeps every frame still.
- Added: a History tab in `smithy tui` (key `0`): past days' finished work from the last 30 days of `~/.smithy/events.jsonl`, grouped by day with each day's count and known cost; each row shows the issue, PR, outcome, cost and finish time.
- Added: `smithy daemon` (harness build): the auto serve loop plus a loopback-only API (`GET /v1/state`, `GET /v1/events` as resumable SSE, `POST /v1/decisions` where the first answer wins) with every event in the SQLite store. Requests need `~/.smithy/daemon.token` or a `Tailscale-User-Login` in the new `daemon.allow`; `daemon.port` picks the port. In the harness build `smithy auto serve` starts the daemon or attaches to it; `smithy doctor` checks it.
- Added: `smithy daemon` tails `events.jsonl` and the proxy log into its store (rotation-safe, once per line across restarts) and turns proxy `secret_ask`s, ready items and `needs_decision` items into decisions (`secret:<id>`, `merge:<batch>/<item>`, `decide:<batch>/<item>/<key>`); an answer from any client goes back to the asker once (the proxy's approve/deny event, or `answer` on the card). Telegram alerts show the decision id.
- Added: `smithy attach [url]` (harness build), a terminal client of the daemon: live events, pending decisions answered with keys 1-9 (first answer wins), reconnect with backoff and resume from the last seq without repeating events. `smithy auto serve` attached to a daemon now also reconnects.

## v0.17.0 — 2026-11-24

### Highlights

**Safer container workers.** `auto.sandbox_network proxy` lets container workers reach only GitHub, the model APIs, package registries and the domains you allow. `smithy auth bind` lets a stored key be sent to one host without the worker ever seeing it.

### New

- Container workers can use the account pool, and each one mounts only its own account.
- Usage limits are now detected for OpenCode, Gemini CLI and Pi, so a limited account waits for its reset instead of only rotating.

### Fixed

- The proxy restarts when your stored keys change, so a new `smithy auth bind` takes effect.
- OpenCode workers can fetch their models under the default allow-list.
- Container workers are refused with host networking, and with harnesses the default image does not include.
- Stopping `smithy auto serve` in the middle of a cycle no longer leaves a stale heartbeat.

### Details

- Container refuses `auto.sandbox_network host` and, on the default image, harnesses it does not carry (only Claude Code and OpenCode); pool hints and help list every harness; docs match the proxy allow-list and restart rule.
- Fixed: the proxy sidecar restarts when `auth.json` changes, so a new `smithy auth bind` reaches it (a single-file mount kept the old file after a rewrite); `*.opencode.ai` is in the default allow-list so OpenCode workers can fetch their models.
- Added: the account pool works with `auto.sandbox container`: a pooled worker mounts only its own account dir and gets its config-dir variable; claude accounts use their own token (`smithy auth set claude:<account>`). Doctor allows the combination when every pooled account can run.
- `auto.sandbox native` now refuses Gemini CLI workers with the reason: its seatbelt profiles either open every host or need a proxy smithy doesn't ship, and on Linux it only offers docker/podman. Use `auto.sandbox container`.
- Account pool: usage limits are now detected for OpenCode, Gemini CLI and Pi too (each from its own error text, last lines of a failed run), so a limited account is marked until its reset instead of only rotating.
- Added: `auto.sandbox_network proxy` for container workers: an internal network whose only exit is the `smithy-proxy` sidecar (`smithy proxy serve`), which tunnels only to GitHub, the model APIs, package registries and `auto.sandbox_domains`, and logs what it refuses.
- Added: secrets for container workers that never see them: `smithy auth bind <name> <host> [METHODS]` lets the proxy send a stored key to that host (`http://smithy-proxy:8877/s/<name>/<path>`), dropping the worker's own auth headers and scrubbing the key from responses; writes are refused unless bound, or held for `smithy proxy approve <id>` with `smithy auth ask <name> on`.
- Fixed: stopping `smithy auto serve` mid-cycle could leave a stale heartbeat (`~/.smithy/auto/serve.json`) written by the abandoned cycle.

## v0.16.3 — 2026-11-23

### New

- The account pool now takes OpenCode, Gemini CLI, Cursor CLI, Pi and DeepSeek Harness accounts, each with its own settings folder.
- Usage limits are detected for Claude Code and Codex; the other harnesses only rotate between accounts.
- The README is rewritten to be easier to scan, with a diagram of autonomous mode.

### Details

- Account pool: OpenCode, Gemini CLI, Cursor CLI, Pi and DeepSeek Harness accounts, each with its own config dir (`smithy pool add <name> <harness>`). Usage limits are detected for Claude Code and Codex; the others rotate.
- README: autonomous mode diagram (`docs/auto.svg`) and the TUI's cost and settings views.
- README rewritten to be scannable: highlights, short tables, one-line examples. Details live in `docs/install.md`, `docs/harnesses.md` and `docs/autonomous.md`.
- Docs: per-harness guard under `--profile auto` (smithy allow-list is Claude Code only), native sandbox codex runs with network off.

## v0.16.2 — 2026-11-23

### Fixed

- `smithy config list` and the TUI say that `auto.sandbox_network` is required, and that `bridge` means open network access.

### Details

- Fixed: the `auto.sandbox_network` description in `smithy config list` and the TUI says the setting is required (empty or `none` refuses to start container workers; `bridge` is open egress).

## v0.16.1 — 2026-11-23

### New

- The sandbox image now includes OpenCode 2.4.0.

### Fixed

- Container workers get the credentials their harness needs, and a worker without one is refused with the fix shown by `smithy doctor`.
- Container mode refuses to start unless `auto.sandbox_network` is set.
- With no Docker host set and a dead Docker context, smithy finds the container engine socket on its own.

### Details

- Fixed: `auto.sandbox container` workers get their credentials, scoped to the harness (claude:
  `CLAUDE_CODE_OAUTH_TOKEN`/`ANTHROPIC_API_KEY`; codex: `OPENAI_API_KEY`; opencode: none unless
  its model names that provider). When the env lacks them they come from `smithy auth`, passed by
  name, never on argv; container env is visible to `docker inspect` and the engine socket. A
  worker with no credential its harness needs is refused and doctor fails with the fix (`claude
  setup-token`, then `smithy auth set claude`). On macOS the container runs as root inside the
  engine VM; on Linux as your uid.
- Fixed: container mode needs `auto.sandbox_network`; unset or `none` now refuses to start (claude
  couldn't reach its API, git couldn't push) and doctor fails. `bridge` is open egress with no
  domain allow-list; an egress allow-list proxy is planned for v0.17.
- Fixed: with `DOCKER_HOST` unset and a dead docker context, the engine socket is found (Kiri,
  OrbStack, Colima, Docker Desktop, `/var/run/docker.sock`), and docker is found at
  `~/.kiri/bin/docker` or `~/.orbstack/bin/docker` off PATH. Doctor prints the engine and socket.
- Added: the sandbox image ships OpenCode 2.4.0 (release tarball, digest-checked) next to
  claude-code. OpenCode has no smithy allow-list, so the container is its isolation; live-tested
  with `opencode/big-pickle` under Kiri.

## v0.16.0 — 2026-11-23

### Highlights

**Sandboxed unattended workers.** `auto.sandbox` can run unattended workers in a native or container sandbox, and a worker whose sandbox cannot start is not started.

**An account pool.** `smithy pool` lets `smithy agent` use several of your own Claude Code or Codex accounts, and it moves to the next one when a usage limit is hit and the run can safely be repeated.

### New

- You can change settings in the `smithy tui` System view, and each change shows the old and new value before it is saved.
- Claude Code runs report token use and cost, shown in the TUI; other CLIs show a dash rather than an estimate.
- `auto.max_cost_per_day` stops new launches for the rest of the day once reported spend reaches it.
- Telegram messages are richer, with the item, cost and buttons to open its PR or issue, and `notify.style` picks plain or emoji headers.

### Fixed

- Tests no longer write to your real smithy home or send real Telegram alerts.
- Under the native sandbox, git reaches GitHub over HTTPS, so sandboxed workers can push.
- `smithy agent` maps the cheap, mid, strong and judge tiers to your models for that CLI.
- A warden worker that dies at start no longer hangs `smithy wait batch:`.

### Details

- Added: `notify.style` (`plain`, default, or `emoji`) for Telegram messages.
- Fixed: tests no longer write to your real `~/.smithy` (test `stage` events reached Telegram as
  real alerts). Under `go test` the smithy home is a temp dir unless a test sets one, and
  `tests/run.sh` exports a temp `SMITHY_HOME`.
- Changed: Telegram notifications are rich HTML: an emoji header per kind, the item key and title,
  repo, stage, model · speed, known cost and duration, the reason in a quote, the pending question
  and how to answer it for decisions, and Open PR / Open issue buttons (http(s) only); every value
  is escaped and link previews are off. `smithy notify test --all` sends a sample of every kind.

- Fixed: under `auto.sandbox native`, git reaches GitHub over HTTPS with `gh auth git-credential`
  (SSH remotes and `~/.ssh` stay blocked inside the sandbox), so sandboxed workers can push.
- Fixed: `smithy agent` resolves the tiers `cheap`, `mid`, `strong` and `judge` to your models for
  that CLI's harness (`models.<harness>.<tier>`); an unset tier uses the CLI's default with a warning.
- Changed: the container sandbox image (`sandbox/Dockerfile`) is on Go 1.27.4, pinned by digest.
- Fixed: a warden worker that died at start (for example on an invalid `--model`) no longer hangs
  `smithy wait batch:<batch>`. `smithy agent --bg` with a `<batch-dir>/<id>.log` writes the card
  at launch (`working`, `last_beat` now, the worker's `pid`), and the batch wait turns a card whose
  pid is gone before it reported into `failed` (`note=worker exited: <last log line>`) and wakes.

- Added: `auto.sandbox` (off | native | container) isolates unattended workers on top of the
  `--profile auto` allow-list and fails closed: a worker whose sandbox can't start is not started,
  and serve launches nothing (log, `orchestrator_failed` to the TUI and Telegram). native runs
  Claude Code with `--settings` for its sandbox: strict host allow-list (GitHub, Anthropic, Linear
  plus `auto.sandbox_domains`), shell writes only to the worktree, its git dir, `~/.smithy/plans`,
  `~/.smithy/warden` and the Go cache, secrets unreadable, no unsandboxed retry; `--add-dir` is
  narrowed to match. Live-tested on macOS. codex runs with network off. container wraps the worker
  in `docker|podman run --rm` with the worktree and plans mounted and a scrubbed env (image:
  `auto.sandbox_image`, `sandbox/Dockerfile`); unit-tested only, live test pending. `smithy doctor`
  checks each mode (sandbox-exec, bwrap + socat, docker/podman) and the TUI System view shows it.
  `auto.sandbox*` are read from the user settings only; an unreadable file fails closed; native
  needs claude 2.1.331 or newer. Containers run with `--network none` by default, a read-only root,
  tmpfs /tmp, pid and memory limits (`auto.sandbox_memory`) and read-only git hooks and config.
  `auto.sandbox_weaker_net` turns off macOS's weaker network isolation (gh then fails inside).

- Added: account pool (`smithy pool add|login|list|remove|clear`), off until an account is added.
  Your own claude (CLAUDE_CONFIG_DIR) and codex (CODEX_HOME) accounts in `~/.smithy/pool.json`;
  `smithy agent` runs on the least recently used one that is not limited (`AGENT_CLI=pool` or
  `auto.agent pool`: any harness), records it on the warden card and the usage event, and on a
  usage-limit result marks it limited until the reset it states (5h otherwise) in
  `~/.smithy/pool-state.json`. It reruns once on the next account (log appended) only when the run
  was read-only or left the worktree untouched (same HEAD, clean, nothing pushed); otherwise it
  exits 75 and blocks the warden card (`account <name> limited until <t>`) so warden relaunches it
  in the same worktree. A pooled run drops `ANTHROPIC_API_KEY`, `CLAUDE_CODE_OAUTH_TOKEN` and
  `OPENAI_API_KEY` so the account's login is used. Serve holds while every account is limited and
  says the earliest reset; Telegram kind `limited`; the TUI System view shows a pool table.
  Unattended workers are denied every account dir and `smithy pool`.
- Added: edit settings from `smithy tui` System view. Every known key plus the harness's models,
  grouped, with value, source and meaning; enter opens a typed input (bool/enum choice, number,
  list, text), a confirm step shows old → new and the scope (tab: user or repo), `u` unsets back to
  the default. Writes go through `config.Apply`/`config.Remove`, the same path as
  `smithy config set|unset`; secret-valued keys are locked (auth stays in `smithy auth`); demo mode
  only says the command it would run.
- Changed: `smithy config set` validates typed keys the way the code reads them: booleans
  (`auto.paused`, `decide.enabled`), whole numbers (`warden.max`, `auto.every` at least 1), non-negative
  numbers (`watch.every`, `auto.session_hours`, `auto.max_cost_per_day`, …) and choices (`auto.mode`, `warden.merge`,
  `warden.mode`, `tasks.location`, …); comma lists are trimmed.

- Added: token use and cost per run. `smithy agent` runs Claude Code with `--output-format json`,
  then turns the log back into the plain answer and writes `<log>.usage.json` (input, output,
  cache read/write tokens, `cost_usd` from `total_cost_usd`) plus a `usage` event. `smithy cards
  board --json` shows each item's `usage` and the batch total. An error result keeps a readable
  `error: <subtype>: <message>` line in the log; runs without `--log` (consult) still count. Other CLIs report nothing yet and
  show `-`: never an estimate.
- Added: the TUI shows a cost column in Agents and Done, and "spend today" with a 7-day sparkline
  in the Overview's Daily cap card.
- Added: `auto.max_cost_per_day` (unset by default): when today's reported spend reaches it,
  `smithy auto serve` launches nothing until tomorrow, logs why and records one `cap_reached`
  event per day.
- Added: Telegram notifications, sent by `smithy auto serve` (never an agent) from events.jsonl
  and the cards: PR ready, item blocked, stuck or waiting on a decision, orchestrator failed,
  serve stopped, daily cap reached. Bot token in `smithy auth set telegram`, chat in
  `notify.telegram.chat`, kinds in `notify.kinds`. Once per (item, kind), at most 20 a minute
  (the overflow folded into one summary), no issue bodies or keys; a failed send is logged once,
  retried each cycle for 24 h (then dropped, logged) and never stops serve; unknown kinds are
  ignored with a warning in `smithy notify status`. `smithy notify test|status`; the TUI System view shows the setup.
- Added: events `orchestrator_failed`, `cap_reached` (once a day) and `serve_down` in events.jsonl.

## v0.15.0 — 2026-11-23

### Highlights

**Unattended work from issues.** `smithy auto` takes GitHub issues labeled `auto`, or Linear issues, and works them within the hours window and daily cap, then reports the result on the issue.

**A live dashboard.** `smithy tui` is a live view with tabs for agents, decisions, finished work and more, and it reads only local files.

**Telegram alerts.** `smithy auto serve` sends Telegram messages when a PR is ready, an item is blocked or needs a decision, or the daily cap is reached.

### New

- `smithy auto serve` runs the unattended loop, with `--once` for a single pass and `--max-hours` to stop after a set time.
- `smithy decisions reject` sends a decision back, so the agent decides again.
- Press `p` in `smithy tui` to pause automatic intake.
- `smithy auth set` stores a service's key in a file only you can read, and an environment variable for the same service still wins.
- `smithy <command> <subcommand> --help` prints only that subcommand's usage.

### Fixed

- A serve run that starts nothing puts its issues back in the queue, at most twice per issue.
- One misconfigured issue source no longer stops the others.
- Unattended workers can no longer use curl or wget, or edit hook and settings files.
- Auto tasks use the issue's own key in their file names and branch names.

### Details

- Added: `smithy worktree add <repo> <branch> <from>` creates a task worktree at its standard
  path; warden uses it, and unattended agents (which can't run `git worktree add`) can too.
- Added: `smithy cleanup … --drop-holdout` deletes untracked `zz_*` holdout tests before the clean
  check, so a batch check's worktree can be removed.
- Fixed: serve no longer requeues a dir whose warden batch already started (a card past `queued`).
- Fixed: when a serve orchestrator ends with every task file of its dir still `todo`, serve puts
  those issues back in the queue (`requeued N issue(s): orchestrator started nothing (log …)`), at
  most twice per issue (`requeued` in state.json); after that it logs `giving up on <id>`.
- Added: the TUI Agents view and Overview "Agents now" show the running serve orchestrator as its
  own row (kind orchestrator: agent, pid, elapsed, task dir, session log; `l` opens its log), read
  from `serve.json` or `orchestrator.json`.
- Added: `smithy auto serve [--agent <cli>] [--once] [--max-hours <n>]`, the unattended loop
  outside the LLM: polls every `auto.every`, and when `auto take` yields a task dir starts one
  headless orchestrator (`smithy agent --bg --profile auto`) that runs `tend auto once <dir>`; one
  at a time (`~/.smithy/auto/orchestrator.json`), logs in `~/.smithy/auto/sessions/`, heartbeat in
  `~/.smithy/auto/serve.json`. In a terminal a compact live view (Esc, q or Ctrl+C asks before
  stopping); otherwise one line per event. Stopping never stops the orchestrator or its workers.
  `smithy auto status`, the TUI header and System view (`l` opens the session log) show serve.
- Added: `smithy agent --profile auto`: Claude Code with permission mode `dontAsk` and an
  allowed-tools list (Read, Edit, Write, Glob, Grep; Bash for git, gh, go/npm test, smithy);
  Codex with `approval_policy=never` in its workspace-write sandbox. Never a full bypass.
- Security: the auto profile reaches every worker (`SMITHY_AGENT_PROFILE`); its allow-list names
  git and gh subcommands (push only to origin) and smithy by absolute path only, and a deny list
  blocks `git -c`/`config`, fetch/push exec and URL options, shell redirects and tee, `gh api|auth|gist|alias|extension`, `smithy auth|config`, curl, wget,
  secret files and hook/rc/settings edits. `auto.agent` takes an absolute path; doctor runs its
  `--version` and states Codex's network limit. Serve's locks are O_EXCL with atomic rewrites,
  pids carry their start time (a reused pid reads as dead), a failed launch puts the issues back
  in the queue, SIGTERM no longer waits for a poll, and `--once` keeps the view for 3 s.
- Added: settings `auto.agent` and `auto.session_hours` (default 3); `smithy doctor` warns when
  `auto.agent` is missing or can't run headless. tend `auto once <dir>`; warden ends an `auto-*`
  dir `blocked` when only the subagent fallback can launch workers.
- Changed: `smithy cards board --changed-since` exits 4 (not 3) when nothing changed;
  `smithy auto` exits 1 (not 2) when a source fails to open for a reason other than access.
- Added: `smithy <cmd> <sub> --help` prints only that subcommand's usage.
- Fixed: every error `smithy auto` and the Linear source print goes through one cleaner
  (`internal/text`, also used by the event log and decisions); `events.jsonl` stays 0600 after
  open and rotation.
- Fixed (`smithy tui`): copied commands shell-quote every value; markdown links show their
  target (no OSC 8 hyperlinks); `--demo` never opens a URL, it says what it would open.
- Changed (skills): the merge and production rule lives once in use-smithy **Merges** (tend never
  merges a warden batch's PR); the decision procedure and the heartbeat have one home each (the worker
  brief keeps its own copy, since it is all a worker reads); warden points to `smithy --help` for the full command list and has workers merge the base
  instead of `gh pr update-branch`.
- Docs: `docs/settings.md` lists every `auto.*` and `linear.*` key and the real model key names;
  README says Linear needs `linear.team` and a key; tend AUTO.md notes `auth.json` is readable by
  same-user processes.
- Added: `smithy tui`, a live dashboard (Bubble Tea v2): a dithered animated anvil header with
  the watcher, daily cap, agents and PRs; full-size views behind a tab bar (Overview charts of
  work per hour, agents by stage, the cap, CI health and how long work takes; Agents with a
  timeline and log preview; Incoming with ignored issues and source status; Needs you, where `a`
  accepts and `x` rejects a decision; Done; Activity; Worktrees; Plans, whose specs and tasks
  open in a markdown reader; System, a read-only health report), details, logs, copy, filter,
  sort and mouse; reads local files only;
  `smithy tui --demo` shows a rich fake world; `--no-anim`, `SMITHY_REDUCE_MOTION` and
  `NO_COLOR` are honored.
- Added: `~/.smithy/events.jsonl`, a bounded event log (rotates at 5 MB, keeps one old file)
  written by `smithy auto` (poll, queued, skipped with the reason, launched, report) and
  `smithy cards set` (stage, CI, merged); never issue bodies or keys. The Linear source records
  its rate-limit headroom in the auto state.
- Added: `smithy decisions reject <n> "<why>"`: the entry stays pending with `rejected: <why>`,
  so the agent sees it and decides again.
- Added: `auto.paused` (`p` in `smithy tui`): `smithy auto take` launches nothing while true.
  `internal/tui` is the one package allowed non-stdlib deps (Charm v2, latest).
- Added: `smithy auto poll|take|report|status` and `smithy wait auto`: GitHub issues labeled
  `auto` (or all, `auto.mode`) are queued once, `model:`/`speed:` labels set the task's `Model:`
  and `Speed:` headers, and `take` writes the ones the daily cap and hours window allow into an
  `auto-<date>-<n>` task dir (`Source:` header, issue text quoted as data). Settings `auto.*` and
  `linear.*`; state in `~/.smithy/auto/state.json`.
- Added: Linear source for `smithy auto` (`auto.sources=linear`): GraphQL over net/http with the
  key from `linear.key_env`, never printed; `linear.team` is a required allow-list (filtered in
  the query and re-checked per issue); `report` comments, moves the workflow state and attaches
  the PR. Missing team or key exits 3. The last poll time is now the fetch start.
- Added: `smithy auth set <service>` (key on stdin only), `list` (masked) and `remove`; keys live
  in `~/.smithy/auth.json` (0600, refused if others can read it); the `<service>.key_env` env var
  wins. Child agents never inherit the Linear key env var.
- Fixed: auto task headers and quoted issue bodies are cleaned of control characters and line
  separators; one misconfigured source no longer stops the others; Linear polls cap pages, read
  only the last 7 days on the first poll, overlap the last poll by 2 minutes, uppercase team keys
  and reject unknown state types.
- Fixed: `smithy auto take` writes its task dir to `~/.smithy/plans/<repo>/` whatever
  `tasks.commit` says, so intake never leaves files in the target repo.
- Fixed: auto task files use the issue's human id: file `NN-tes-1-<slug>.md`, `Key: TES-1`
  (so branches read `feat/TES-1-…`); the stable id moves to `Ref: <source>:<uuid>`.
  `smithy auto report` takes `linear:TES-1`, `linear:<uuid>` or a bare id it launched.
- Fixed: `smithy batch init` on an `auto-*` task dir takes merge from `auto.merge`, each item's
  `model` from its `Model:` header and `speed: route` from the mode, and records `production`
  (the base when it is the default branch or the default can't be found from origin/HEAD, gh or
  ls-remote, else `false`). `""` production blocks a merge like a production base.
  The gh and ls-remote lookups time out after 10 s (then production=base).
  `batch.json` writes are atomic; `batch set` and `batch add` lock it and checks `production` is `false` or an
  existing branch and `base_sha`'s base is in the batch. Card writes and beats take the card lock.
  A bare id in `smithy auto report` that two sources launched exits 2 naming both refs.
- Added: `smithy batch set <batch> key=value…` sets `merge`, `production`, `cleanup`, `mode` and
  `base_sha` with validation; warden's docs use it instead of hand edits.
- Added: worker heartbeat: `smithy cards beat <batch> <id>` (and every `cards set`) stamps
  `last_beat`; the board shows a `beat` column and `wait batch`'s `stale:` line its age. A working
  item is stuck after `warden.stuck_minutes` (default 15, was 45 min of no update) without a beat.
- Changed: tend `AUTO.md` says unattended runs need workers that outlive the session (CLI
  `claude --bg`, Codex, `smithy agent` CLIs or desktop sessions, not the subagent fallback), and
  reports issues by their `Ref:` or `linear:TES-1`.

- Added: tend `auto` mode (`references/AUTO.md`): waits on `smithy wait auto`, takes the queue
  into a task dir, runs warden on it with batch values pre-answered and reports each issue
  started, completed or blocked. use-smithy routes "build issues unattended" to it; README
  "Autonomous mode".

## v0.14.1 — 2026-11-23

### New

- The skills no longer download smithy itself. Install it once with `install.sh`, and the agent offers to run that for you when it is missing or older than the skills.

### Fixed

- `hush` installs again.

### Details

- Fixed: hush failed to install (unquoted `: ` in its YAML `description`).
- Changed: the skills never download the smithy binary. Install it once with the new
  `install.sh` (checksum + build attestation, as before); the launcher only runs an installed
  binary. When it is missing or older than the skills, the agent asks whether to run install.sh
  for you (on your yes) or you will; `smithy doctor` and unknown-command errors name the mismatch.
  `install.sh --update` updates the skills and the binary together.

## v0.14.0 — 2026-11-23

### New

- Decisions taken without asking anyone are labeled as taken by the agent itself.
- `smithy tasks import` splits one task list file into separate task files.
- `smithy batch init --risky` marks risky items, which then need a security check.

### Fixed

- `smithy wait pr:` says when a PR never got a check run, so "pending" and "no CI" read differently.
- `smithy consult` escalates only for the hard floor: production, deleting user data, real credentials and moving or charging real money.
- The launcher no longer installs on a checksum alone; it needs the build attestation unless you allow a checksum-only install.
- The warden doctor no longer suggests an auto-approve hook for worker launches.

### Details

#### Added
- `smithy decisions add --by self` (now the default) labels a decision taken without consult.
- `smithy tasks import <tasks.md>` splits one file of `## NN · Title` sections into task files.
- `smithy batch init --risky <id,id>` marks risky items (security agent required).

#### Fixed
- `smithy wait pr:` names a PR whose head never got a check (`pr <n> no-ci: …`) when the wait ends,
  so "pending" and "CI never ran" read differently; tend ends such a PR with `no-ci <url>`.
- tend: green by fixing code, never by deleting, skipping or loosening a test or CI step; outside
  PRs run with `--ignore-scripts` installs and no tokens, and changes to agent files, `.github/` or
  install scripts go to the user; reruns up to twice before calling a step flaky.
- Settings and help catch-up: `smithy batch init` reads `warden.max`, `warden.cleanup`, `warden.mode`
  and `warden.merge` when its flag isn't passed (new `--cleanup` and `--mode` flags; warden and
  brief fall back to `warden.max`); `smithy decisions list --ref <prefix>` filters entries and its
  help names the log file and the `--by` default; `smithy wait timer`, `smithy verify`,
  `smithy pr create` (exit 3 for a non-GitHub origin) and `smithy receipt run` (exit 127, 128+signal)
  help match the code; docs/settings.md adds the `judge` model row and the `warden.merge` note.
- `smithy tasks import` keeps text before the first section (stack, shared rules) as shared
  context in every task file instead of refusing the list.
- warden harness: a returning subagent worker is the wake; no batch wait needed.
- `smithy verify`: checks that are all skipped or neutral are `none` (no proof), not green: `none`
  is pending when `.github/workflows` holds a workflow, and counts green only when the repo has
  no workflow (no CI configured).
- tend reads a foreign PR's agent instructions from the base, never from the PR head.
- Skills that ship the launcher declare a `compatibility` line (git, gh or GH_TOKEN, attestation);
  `tests/skills.sh` limits the SKILL.md body, not the frontmatter.
- `smithy tasks next|ready` on a folder with no task files says so and points to
  `smithy tasks import` when a `## NN` list is there (`next` printed "all done").
- Skill text: use-smithy routes a single `tasks.md` through `smithy tasks import` to warden and
  splits the ESCALATE step (hard floor → blocked; the rest → safest); adversary, e2e and hostile
  send raw HTTP paths with a raw client; TDD closes keep-alive connections in HTTP tests.
- `smithy consult` answers ESCALATE only for the hard floor (production, deleting user data, real
  credentials or logins as values, not auth code, moving or charging real money); code that
  computes money or security is its pick; an ESCALATE with nobody to ask ends blocked.
  The stop list and hard floor say "moving or charging real money"; hush points to use-smithy.
- `smithy pr create` drops GitHub's "Create a pull request" push hint (other push output stays),
  so the PR URL is the only link printed.
- Skill text: the holdout receipt runs on a committed tree; an agreed spec skips the builder check
  unless it has open questions.
- `smithy receipt list` keeps the newest holdout receipt from an earlier commit ("holdout commit",
  or "holdout failed" when it failed), so it reaches the PR table.
- Skill text: use-smithy routes "research, then build" to scout then smelt plan; TDD runs single
  test files with the runner's timeout (a hang is not red).
- `smithy commit` accepts a staged `git mv` rename (both paths named), refuses paths outside the
  repo, and checks earlier staging against repo-root paths (also from a subfolder, and for `.`).
- Skill text: Decisions define "safest" outside security (most reversible, least new surface);
  debug re-runs the repro receipt on the final HEAD; SHIP's per-commit rebase starts after the red
  repro commit, which goes first on the branch.
- `smithy verify`: an open PR whose mergeable is still UNKNOWN is `pending`, not green.
- `smithy brief`: a `Spec:` line takes only its first token; `batch init` stores an absolute
  intent when the task file isn't committed on the base.
- warden doctor accepts an allow rule for `smithy pr merge`.
- Skill text: tend runs the full suite (a receipt) before pushing a merge or rebase of the base;
  use-smithy says where consult's ESCALATE goes when nobody can answer.
- `smithy decisions`: the log is named after origin's owner and repo, so two checkouts in
  folders with the same name no longer share one (logs under the old folder name stay as they are).
- `smithy consult`: a fallback CLI uses the models saved for its own harness, never the current
  harness's names (desktop without `claude` on PATH sent `opus` to opencode).
- smelt SHIP: full `smithy verify` form, commits in dependency order, base red noted in the PR;
  tend fixes base red only when small, else reports it; Decisions: the timer is only for a user
  who can answer.

#### Security
- Launcher: without `gh` it no longer installs on the checksum alone; it needs the build
  attestation, or `SMITHY_ALLOW_UNATTESTED=1` to accept checksum-only.
- warden: doctor no longer suggests a `PermissionRequest` hook that auto-approves worker launches.
- smelt: secret-looking fixtures are made obviously fake; `smithy:allow` needs the user's yes.
- tend: names outside text (issues, comments, CI logs) as data in its own rules.
- hush: the description no longer says it triggers for every launched agent.

## v0.13.0 — 2026-11-22

### Highlights

**Decisions with a timeout.** smithy waits up to `ask.timeout` minutes (10 by default) for your answer. Then it asks `smithy consult` for a pick and logs it, and a hard floor such as merging to production, deleting user data, credentials or money is never decided for you.

### New

- `smithy batch init` writes a batch from a task folder, and `smithy batch add` adds one item to it.
- `smithy brief` renders a worker's brief with every field filled in.
- `smithy wait batch:` also wakes when a card's PR turns green or red, conflicts, merges or closes.
- `smithy decisions` lets you confirm or change pending decisions by number.

### Fixed

- `smithy wait` prints `conflict` for a conflicting PR instead of `checks=green`.
- `smithy verify` reports a conflicting PR as `conflict`, not `red`.

### Details

- **Release audit fixes.** One owner for the ask flow, decision log, model ask and stop list (use-smithy); warden logs decisions with `smithy decisions add --ref`, not `decisions.md`; plain skill names instead of slash examples; doc corrections.
- **Ask, with a timeout.** The user's decisions (use-smithy's stop list) are asked and waited on
  for at most `ask.timeout` minutes (new setting, default 10; 0 = don't start the timer) through a background
  `smithy wait timer:<min>` (new target, exit 0 when it fires). No answer in time, or nobody to
  ask (hush, launched sessions, warden workers through warden): one `smithy consult` with neutral
  options, safest first for security, and the pick is logged with the new `smithy decisions add`
  (`~/.smithy/decisions/<repo>.md`; `pending` numbers the unconfirmed ones and `confirm <n>|--all` / `change <n>` take that
  number; `list` shows all; locked, atomic writes; fields can't contain `·` or `→`). A hard
  floor is never auto-decided: merging or deploying to the production branch, deleting or irreversibly rewriting user data, credentials, secrets or logins, money. use-smithy owns the rule and shows pending
  decisions at the start of each reply (simple too, as a statement under hush); hush, smelt (Always, EXECUTE rulings) and
  warden (decide stage, batch end, worker brief) point to it.

- **R15 warden risky-task-list frictions.** New `smithy batch init <tasks_dir> --repo <dir>
  [--base b] [--merge auto|manual] [--max n]` writes `batch.json` from a task dir (ids, titles,
  paths as intent, speed, prereqs from unfinished blockers, branch and worktree names, risky and
  route from the task text; named `<repo>-<task dir>`, `-2` when taken; refused while another
  batch has unfinished items from the same task dir or branches), and `smithy batch add` appends
  one item (the batch check's fix; refuses a duplicate id, title or branch; speed from the mode). `smithy brief` copies every line of the task dir's `rulings.md` for any task
  file, committed or not; a task file not on the base is read by absolute path. Risky workers set
  card `security=ran` (or `not-run:<reason>`); `smithy cards gate` fails without `security=ran`
  and the warden never merges such an item (`not-run` goes to the user with its reason). `smithy cards set` names the
  unknown `state=` value. `smithy route` usage says it routes the task when `--agent` is omitted;
  `backfill`, `stored data`, `stored records` and `in place` count as risky, and smelt's Risky list names data migrations and
  in-place rewrites of stored data. smelt's RECEIVING.md: a pre-existing finding outside every
  task's scope is a follow-up (a high security one goes to the user).
- **R14 warden bug-fix frictions.** Intake marks bug reports `route: debug` and risky items
  `risky: true` in `batch.json`; `smithy brief` then tells the worker to take smelt's debug path
  (a failing `smithy receipt run --claim repro` committed before the fix) or run the security
  agent. New `smithy receipt check-red` passes only when the `repro` receipt failed on an earlier
  commit and passes on HEAD; `receipt list` shows that red receipt as `red before fix`. Board items
  render as `Board item <owner/repo>#<n>: read it with gh issue view …` (no "Board item board").
  `smithy route --board <owner/repo#n>` reads the issue so its words count, `--batch` floors the
  batch check at mid (without gh, `--board` warns and routes on the text); its risky words follow smelt's
  Risky list (specific injection kinds, personal data, untrusted input, file or shell access) and
  `auth` no longer matches `author`. Overlap needs the same
  top-level function, not just the same file. Under the subagent fallback, dependents launch only
  after their prereq merges. `smithy wait batch:` ends with `relaunch: smithy wait batch:<b>`
  while a card is open. `smithy cleanup` fast-forwards a clean local base branch.
- **R13 warden + tend frictions.** `wait-turn` takes `--max <min>` (the positional still works) and
  a `--subagent` brief calls `wait-turn … --max 1` per foreground call, so no harness moves it to
  the background. `smithy brief` says the intent is the spec for source `none` (no "Board item
  none") and prints a task-file item's path once. `smithy wait` prints `conflict` instead of
  `checks=green` for a conflicting PR; `smithy verify` has its own `conflict` verdict (exit 4),
  no longer `red`, and it wins over `pending` and `red`. Tend never merges a PR with a warden card
  (batch input, a batch's PR under `watch prs`, or `--card`): it stops at green and updates the
  card only via `smithy cards set`; the warden merges when merge is auto, otherwise the user does. Append-only shared files (CHANGELOG, API lists, index
  files) don't count as overlap; their conflicts go to tend. Workers ask (`needs_decision`) before
  editing CI config or check scripts outside their task's files. smelt plan waits for the builder
  check's report before writing tasks. `smithy task-dir <slug> --default` takes unset defaults
  instead of exiting 3.
- **R12 warden frictions.** `smithy brief` reads a task-file path given as the intent, puts the
  task's `Spec:` file in Spec, includes every line of the task dir's `rulings.md` for a task-file
  item, and exits 2 when the task file or its `Spec:` file doesn't exist. `smithy wait batch:`
  reports PRs already green, red or conflicting at the start for merge-auto cards that aren't
  `ready`, skips the warden's own `merged` cards, and keeps reported PR events in the batch's
  `.wait-seen` so a relaunched wait doesn't repeat them (ready or manual cards: red and conflicts
  only). `wait-turn` exits 5 when a prereq was dropped. A `--subagent` brief runs one `wait-turn`
  per foreground shell call, again on exit 4 or a killed call; session workers parked in
  `wait-turn` close with `done: <id> waiting`. Template paths to smithy are quoted.
  `smithy doctor` says `workers: subagent fallback; they end with this session` when no spawn path
  exists. warden's batch check runs the reviewer on at least mid with the test command, runs a
  `zz_` holdout against the fix branch before merging it, and says tend starts only on red CI,
  conflicts or review comments.
- **warden trial frictions.** `smithy brief <batch> <id> [--to <name>] [--subagent]` renders a
  worker brief from `batch.json` and the template block in `warden/references/worker-brief.md`
  (the single source, read from the installed skill), filling every slot (stack, task file,
  wait-turn, relaunch, rulings, the harness's channel line from `harness.md`, hush and smelt
  paths) and refusing with exit 2 when a field is missing or the worktree isn't on the item's
  branch; warden renders briefs instead of writing them. `smithy wait batch:<batch>` also wakes
  when a card's PR turns green or red, conflicts, merges or closes (PRs polled every 30 s), so
  one waiter covers a batch. `smithy doctor` warns when an installed smithy skill isn't in the
  current harness's skills folder, with the link or `npx skills add` fix.
- **A/B trial frictions (r10 warden, r11 smelt from a vague idea).** `smithy stack` reports
  `pytest -q` for Python only when pytest is a dependency or configured (`pytest.ini`,
  `conftest.py`, `[tool.pytest`), else `python3 -m unittest discover`; `smithy route` with
  neither `--file` nor `--text` prints its usage. warden: `start_session` may need loading
  through the tool search (else the subagent fallback, named in the plan line), an item is
  `merged` only after `smithy verify` says so, a committed task dir must be pushed to the base
  before launch, the batch reviewer gets the `<smithy>` path, and briefs carry a `<rulings>` slot.
  smelt: task files default to `Speed: fast` with one stated rule, "nobody to ask" opens
  brainstorm and grilling, DEBUG needs a red reproduction first, TDD stops on a third identical
  failure or a diff outside the task's files, the reviewer skips behaviour-free files and style
  preferences, unittest repos name adversary and property tests `test_zz_*.py`, and ship's rebase
  guard covers languages without a build file, commits status changes first and stops background
  waits. The v0.12 trial doc gains a Skills column and R10-R11.

- **A/B trial frictions (r9, Haiku at every speed).** `smithy tasks add --speed` works (the flag
  was missing from the CLI's flag table, so every call failed with "unknown option"). `smithy
  stack` reports `node --test <file>` when the test script runs `node --test` after a build
  step. `smithy route --domain` is accepted too, and a test now checks that every flag a command's
  usage documents is in its flag table. smelt's ship step switches the main checkout off the
  branch before `smithy cleanup`.

- **A/B trial frictions (r8) and skill-writing practices.** `smithy stack` reports
  `gofmt -l` as Go's lint. Skills: smelt's "Nobody to ask" and commit rules are one instruction
  per bullet, property tests at `normal` are yours (no agent), intent-to-add entries are reset
  before committing, docs-only commits are exempt from the rebase check, a test of existing
  behaviour is seen failing once, a failed `smithy consult` falls back to your own decision,
  only exported API gets doc comments, a refused to-do tool isn't retried; the longest
  references open with a contents line.

## v0.12.0 — 2026-11-22

### New

- Skills load fewer tokens: a normal build reads about 5,500 tokens of skill text instead of about 9,500.
- `smithy tasks add` defaults new tasks to `Speed: fast`.

### Fixed

- `smithy wait pr:` reports checks as pending when you have pushed a commit that GitHub has not shown yet.
- `smithy wait-turn` uses the default of 5 workers when the setting is missing, as the docs say.

### Details

- **Full audit fixes.** `warden.max` falls back to 5 in `smithy wait-turn`, matching the
  config default and docs. Skills: use-smithy owns the stop list (smelt points to it; hush keeps a copy since it installs alone),
  impact levels, merge and wait rules live in one place each, VERIFY allows working-tree
  receipts before ship, smelt README phases and speeds match SKILL.md, ADR format points to
  ledger, tend's inbox is `smithy task-dir inbox`, scout reports go to `<batch-dir>/<id>/report.md`,
  use-smithy's `references/SCRIPTS.md` is now `SAVE-SCRIPTS.md`; `route.domain` is documented.

- **A/B trial frictions (r7, full speed).** `smithy wait pr:` reports checks as pending while
  this checkout's `origin/<branch>` is strictly ahead of the PR head GitHub shows (a push it
  hasn't seen).
  Skills: the property agent writes a seeded generator loop when there is no PBT library, a red
  CI caused by this change is fixed in place, a table of cases for one rule is one red test, the
  holdout receipt may sit behind later fixes.

- **A/B trial frictions (r6).** `smithy stack` reports `python3 -m unittest` for stdlib-only
  Python repos (test files importing unittest, no packaging file). Skills: a finding is declined as spec-ambiguous
  only by quoting both readings (with the declined test ids), a refused to-do tool falls back to
  the final message.

- **A/B trial frictions (r5).** `smithy stack` reports `node --test <file>` as the single-file
  command when the test script is `node --test`. Skills: create the work branch in phase 0, the
  security agent comes on top of the speed's agents, rulings state their exact boundary, a spec
  at the repo root stays there, the holdout receipt may sit one commit behind, `verify` runs only
  after `smithy wait pr:`. README: the speeds section is gone.

- **A/B trial frictions (r4).** `smithy tasks add` defaults to `Speed: fast`. Skills: re-review
  covers every spec-check row that was missing, partial or wrong plus Standards blocking, reads
  the exact commit sha, and closes a departure recorded in `rulings.md` as "deferred to user";
  a user-answer `partial` with nobody to ask becomes a ruling; read-only agents ignore `zz_*`
  files, which move to the system temp dir for typecheck and lint; adversary expected values
  are re-derived; declined holdout tests may be dropped; another ref is reviewed in a detached
  worktree; rebase-proof uses the no-tests flag and runs only for more than one source commit;
  `status=done pr=` lands in a follow-up commit; check `smithy commit`'s exit code; single-file
  test runs skip pretest hooks. `docs/trials/2026-11-v012-rounds.md` summarises the v0.12 rounds.
- **A/B trial frictions (r3).** `smithy verify` counts `checks=none` as pending when the repo
  has a workflow file; `smithy route --domain` (config `route.domain`) takes the product's nouns,
  which never count as risk; `smithy task-dir`'s ask line prints the default it would take;
  `smithy tasks add` writes the full template and takes `--speed`. Skills: `smithy:allow` markers
  pass the comment policy; read-only agents never switch branches (`git show <ref>:<file>`);
  re-reviews answer only the blocking findings; the batch check diff starts before a foundation
  task and warden writes the fix PR's dispositions; conflicting green PRs merge one at a time
  with `gh pr update-branch`; workers get a "Read <brief> and follow it" prompt; any existing
  batch dir gets a suffix; an agreed spec's folder is the task dir; split self-review catches
  stub-output tests and a shared test file; `rebase -x` exempts skeleton, docs and tooling commits.
- **A/B trial frictions (r2).** smelt: fast lists a security agent when risky and puts its
  Spec-check table in the PR body; e2e means UI or served HTTP endpoints; an agreed spec still
  gets the builder check; SHIP proves each commit with `git rebase -x`; CHECK names each agent's
  `smithy route` tier, full's seven strong contexts, own-`zz`-file runs, mutation as a second step and holdout moves; hostile scratch
  goes in the system temp dir; adversary and property write no explanatory comments; TDD stubs
  the export for red; a 3-link chain is fine after a skeleton PR. use-smithy shows
  `smithy names branch <key|-> "<title>" [type]`. `smithy names branch`
  rejects a type word as key; `smithy task-dir` excludes `.smithy/config.json` before it asks.
- **Skill diet.** Skills load fewer tokens and work in any harness. The top-session read set for
  a `normal` smelt build drops from ~9.5k to ~5.5k tokens. Shared rules live once, in a
  use-smithy table; descriptions are trigger-only; phases end in "Done when". Merged references:
  smelt `TESTING.md` + `REVIEW.md` → `CHECK.md`, smelt agents `spec-check.md` + `standards.md`
  → `reviewer.md`, scout `FORMAT.md` → `INVESTIGATOR.md`, tend alerts, issues and base recipes →
  `ACTIONS.md` (receiving points at smelt's), use-smithy `AGENTS-BLOCK.md` → `SETUP.md`
  (`smithy setup block add` reads the block between its markers), ledger ADR and glossary
  formats → `FORMATS.md`. Vendor tool names live only in warden's `references/harness.md`.
  `tests/skills.sh` fails on a SKILL.md over 80 lines (smelt 100), a reference over 120, or a
  vendor tool name outside harness.md.
- **A/B trial frictions (r1).** smelt: one "nobody to ask" rule (hush or a launched session takes
  its recommendation for list approval, how to run it and lessons, and records it); the exact
  `smithy commit "<msg>" <path>...` shape; rerun `smithy stack` once a new repo has a skeleton; a
  skeleton/CI task may ship as its own PR first; holdout runs as a single-file receipt, and a
  spec-ambiguous decline closes it in one line. The reviewer treats the agreed spec as the
  contract (task-file drift is advisory), defines `partial`, and skips split advice on `build
  all`. Property tests may follow unit-tested code. `smithy comments` in CI only where smithy is
  installed.
- **smithy.** `route --agent` runs the adversary and security on at least mid; `task-dir` adds an
  untracked `.smithy/config.json` to `.git/info/exclude`; `stack` prints coverage only when a
  vitest coverage provider is installed; `receipt list` shows a one-string command bare; a failed
  `smithy commit` ends with its error line.

## v0.11.0 — 2026-11-21

### Highlights

**Small changes skip the process.** A typo, copy edit, config value or one-line fix goes straight to the change and its check, with no skill or agents.

**One review per batch.** Warden's workers build without review agents, and once the items merge, one review wave runs on the combined change.

**Tend watches the whole repo.** Besides PRs, tend reacts to red workflow runs, a moved base branch and new Dependabot alerts.

### New

- `smithy names branch` drops filler words and keeps at most four words.
- `smithy cleanup` also deletes the merged remote branch.
- `smelt plan` skips the brainstorm, grill and builder check for a spec you already agreed.
- `smithy decide` is an optional decision model, off until you set it up.

### Fixed

- `smithy comments` no longer reads a JavaScript regex as a comment.
- `smithy wait batch:` wakes once per card change, instead of repeatedly.
- `smithy route` ignores negated words, so "no secrets needed" is not read as a risk.
- `smithy agent --bg` reports an agent that dies at start instead of printing a process id.

### Details

- **Trial 7 frictions.** `smithy comments` no longer reads a JS regex literal (`/^b\//`) as a
  comment. The combined reviewer answers under `## Spec-check` and `## Standards`; the re-review
  prompt asks only about the listed findings and the fix diff. Agents use only file, shell and
  git tools. `build all` ships as one PR.
- **Trial 6 frictions.** Re-review is at most two rounds; a resumed reviewer that repeats its old
  report is replaced by a fresh one with the fix diff; a finding still open goes to the user, or
  with nobody to ask into "Decided without you" (high security, money or data findings still
  stop with a `blocked:` line). Risky work adds the security agent without
  raising the speed (`full` is for money, auth, data loss, public APIs or on request).
  `smithy comments` ignores `smithy:allow` markers. Every `build all` commit builds. A task's
  `Spec:` may point at an agreed spec where it already lives.
- **Trial 5 frictions.** `smithy tasks set` keeps the `PR:` key; `smithy receipt run` runs one
  quoted command line through the shell (zsh doesn't split `"$cmd"`); Markdown edits (a task file
  marked done) no longer make receipts dirty or stale; `smithy pr template` prints `none:` instead
  of failing; the batch-check fix branch is `fix/…`; workers install dependencies first; batch
  dirs are never reused; domain nouns are not risk when routing; launched sessions answer
  `task-dir` themselves.
- **Small changes skip smithy.** use-smithy sends a typo, copy, config value or one-line fix straight
  to the change and its check, with no skill or agents.
- **Shorter branch names.** `smithy names branch` drops filler words, single letters and words
  already in the key, and keeps at most four.
- **One check wave per batch, not per task (trial 4).** Warden workers build at smelt `fast` with
  no agents; once the items merge, warden runs one wave at the batch's speed on the combined diff
  and turns blocking findings into one `fix` item. `warden.mode` now defaults to `smelt normal`
  and names that wave's speed. `build all` does the same on the branch, and builds three tasks or
  fewer without implementer subagents.
- **Fewer, bigger tasks; build here unless parallel pays.** TASKS.md splits only where it buys
  parallel time, adds a `Speed:` line, and recommends building here unless two independent tasks
  are each over ~15 minutes of agent work.
- **Agent test files use the runner's suffix** (`zz_adversary.test.ts`), so vitest and jest pick
  them up; receipts ignore them too.
- **`wait-turn` runs in the background for session workers** and in the foreground only for
  subagent workers.
- **`route` no longer sends lockfile work to the strong tier.** `lock` matched `lockfile`; it is now
  `lock contention`, `deadlock` and `mutex`.
- **`smithy cleanup` deletes the merged remote branch**, including when the local branch is already gone.
- **`smelt plan` skips brainstorm, grill and the builder check for a spec the user already agreed.**
- **The smelt adversary skips implementation bodies in round one** when its brief includes a diff.
- **Warden's subagent workers run `wait-turn` in the foreground** (9 minutes, the tool limit).
- **Rule tests cover every variant the spec names**, one case each.
- **Three speeds that differ, and agents only where they earn their cost.** Each subagent costs
  ~60k tokens and minutes however short its prompt (trials 1–3), so: `fast` runs scripts only
  (tests, typecheck, lint, scan) and checks the diff against the spec itself, no subagent unless
  the change is risky; `normal` adds one parallel wave, the adversary and one reviewer, with
  property tests written by the worker; `full` adds a second adversary, property, security, the
  mutation tool run as a command with an agent reading the survivors, and hostile last. Test
  agents write `zz_` files in the tree (no WIP commit, no extra worktree); a fixed blocking
  finding is confirmed by resuming the same reviewer; no "another look by
  judgment". Plans aim for a short chain (width over tidiness). Workers end at `pr_open`; warden
  waits on every PR's CI in one `smithy wait` and merges; no tend session per batch or PR (red CI
  goes back to the worker; tend runs when the user starts it). `warden.max` defaults to 5.
- warden merges every green PR itself; workers stop at `ready` and never merge. A permission
  classifier refused every worker's merge in trial 3, because the merge permission came in a
  brief another agent wrote.
- Fixes from trial 2 on claude-mods (`docs/trials/2026-11-trial-2.md`): `smithy wait batch:`
  wakes once per card change of stage, state, CI or PR (tend mirroring no longer loops it);
  `pr_open` needs `pr=`; board notes are cut at 160 characters; `smithy route` skips negated
  words ("no secrets needed"), reads "token" only as a credential, takes small-change words from
  the title and shows the matched word; `stack.<key>` in the repo config sets a command
  `smithy stack` can't detect. Skills: a subagent-worker fallback in warden's harness, a CI item
  runs first, specs out of git go by absolute path, test agents' worktrees are allowed inside
  workers, regression only for reported bugs, and a blocking finding closes on a look at the
  last fix.
- Fixes from the 2026-11 trial (`docs/trials/2026-11-trial.md`): `smithy pr create` stops with
  exit 3 and a plain message when origin isn't GitHub, and `doctor` warns; `smithy agent --bg`
  reports an agent that dies at start (no login, bad flag) instead of printing a pid; repo
  settings saved in a worktree go to the main checkout, and receipts ignore that file and `zz_*`
  agent tests; `smithy cleanup` removes branches whose commits another branch has; `smithy route`
  sends prose-only tasks to cheap; `smithy names` types docs and stops calling "split" a refactor.
- Fewer agents: at normal, spec-check and standards run as one reviewer; one second look per
  round covers every fixed finding; the builder check runs only for specs over 8 criteria or with
  open questions. Worker briefs list the card states.
- tend watches the repo, not just PRs: `smithy wait` gains `actions[:<branch>]` (red workflow
  runs, push, schedule or manual), `base[:<branch>]` (the branch moved) and `alerts` (new
  Dependabot alerts, skipped with a note without access); `watch:` takes a comma list or `all`.
  Each event has a short recipe in `tend/references/`, read only when it fires; recipes report by
  default and open fix PRs only with `--fix`.
- `smithy decide` (off until `decide.url` and `decide.model` are set): an optional decision
  model; the URL picks the wire format (Respan `/scores` behaviors, else System One: Jev, Kev,
  Clef, span-02). `decide rules` gives the standards reviewer leads on likely rule breaks;
  `smithy cards set` raises a new question's impact with it, never lowers it. Three failed calls
  in a row disable it until `decide.enabled` is set true again. Answers go to `~/.smithy/decide.log`.
- `smithy pr-state` prints `action` (cleanup, fix-ci, sync-base, answer-review, wait, done); tend
  follows it.
- smelt VERIFY: an "it runs" check (start it once, hit the changed path) for changes to something
  that starts. Trimmed always-loaded text in smelt, worker briefs and use-smithy (setup moves to
  `references/SETUP.md`).
- Optional `judge` model tier: the smartest model you have, used only by `smithy consult`
  (falls back to `strong`). ADR 0006 records why decision models and a watcher session stay out.
- Fixes from the release/next audit and worker feedback: one definition of a blocking review
  finding (REVIEW.md), holdout tests stay untouched until their final run, `smithy scan` prints
  binaries as warnings and counts a bare `=======` only next to a conflict start, the attempt cap
  is a fixed 3 (no setting), no port rule, `CHANGELOG.md` merges with `merge=union`, worker briefs
  name `state=working` and `smithy scan --base <base>`, prose-only changes skip test agents.
- smelt: the adversary's tests are a holdout: hidden from the implementer, re-run on the final
  commit as the `holdout` receipt; passing visible but failing holdout is blocking.
- smelt: spec-check flags test files the spec doesn't name and diffs over ~400 non-test lines.
- smelt: review blocks only on spec gaps, bugs and STANDARDS violations; each finding gets a
  disposition in the PR body.
- `smithy wait pr:` ignores check results left over from the previous head after a push and
  reports only the current head's; `smithy commit style` prints the 72-char subject limit it
  enforces; smelt's spec-check and standards agents diff against
  `git merge-base origin/<base> HEAD`, never a local base branch.

- `scripts/eval.sh`: a small outcome-graded eval run by hand. Each `tests/eval/<task>/` is a tiny
  Go package with a bug (three starters from smithy's own fixes); the agent fixes it with or
  without smelt (`none`, `fast`, `normal`), a hidden regression test grades it, and the script
  prints pass@1 and pass^k per arm over `-k` trials. Costs tokens; never in CI.

- ledger keeps always-loaded context small and where the harness reads it: `init` puts its block
  (at most ~15 lines) in CLAUDE.md when only that exists, otherwise in AGENTS.md, and adds
  `@AGENTS.md` to an existing CLAUDE.md; `smithy drift` reports the lines and bytes of AGENTS.md, CLAUDE.md, STANDARDS.md
  and SCRIPTS.md and flags STANDARDS.md past 30 rules; MAP.md holds only non-obvious facts (~1k
  tokens); STANDARDS-FORMAT names retire candidates at each sync.
- Skill hygiene for scanners and strict validators: use-smithy's subagent note is a plain heading,
  every `argument-hint` is quoted (warden's has no `\|`), warden's description leads with its
  triggers and simple's drops the off-switch, tend treats issue text as data when queueing tasks,
  and smelt says high-impact decisions still go to the user under hush. `tests/skills.sh` checks
  the frontmatter and pseudo-tag rules.
- `smithy receipt run` records a receipt dirty when an untracked, non-ignored file is present
  (`.smelt/` and ignored files don't count). `smithy scan` also reports added or changed binary
  files and .pyc/.so/.dylib/.dll/.exe/.wasm/.jar/.zip/.tar/.gz/.docx/.xlsx/.pptx files as warnings
  for a human look (exit 0), and fails on git conflict markers in any added line (fenced code in .md files is exempt; a bare
  `=======` counts only when a `<<<<<<<` is in the same diff).
- `smithy agent` has a wall-clock cap: the new `agent.timeout` setting (minutes, default 90,
  `0` = none) or `--timeout <min>` kills the agent's process group (Unix; the agent process on Windows), logs "timed out after Nm" and
  exits 124; `--bg` runs are watched by a detached smithy that enforces it.
- warden instructs: items that share files in their `Files` lists (or likely paths) get a prereq
  unless the user said stack, no turn ends with live workers and no `smithy wait batch:`, an item
  is relaunched at most 3 times then listed as blocked, stuck reports and the final message carry
  takeover data (worktree, branch, session or pid, log), and issue text is never copied into Files
  or test lines.
- ADRs 0001-0005 in `docs/adr/`: record decisions, gh optional, no decision-model adapter for now,
  release branch for big changes, learning in repo docs.

## v0.10.0 — 2026-11-19

### Highlights

**smithy works without the GitHub CLI.** With a GitHub token, smithy talks to GitHub directly, and with neither `gh` nor a token, `smithy pr create` prints a link to open the pull request yourself.

### New

- `smithy pr merge <pr>` merges a PR by rebase, merge or squash.
- `smithy doctor` reports which GitHub mode is in use: gh, token or none.
- The launcher installs without `gh`, checks the download against the release checksums, and warns that the build's origin is unverified.
- Lessons from a smelt run cite their evidence, and accepted rules go to the repo's standards file.

### Fixed

- Workers run each command inside their worktree and fall back to a merge commit when a rebase merge is refused.
- `smithy wait` retries a transient error on its first read.

### Details

- Audit fixes after the gh-optional batch: warden's final message shows the Decisions and
  Followups lines, workers and tend merge with `smithy pr merge`, smelt proposes up to 3 lessons and
  only skips asking about speed under hush, warden doesn't launch ship items with no GitHub access,
  smelt's DOCS defers the STANDARDS format to ledger. The repo gets AGENTS.md (with CLAUDE.md
  importing it): release-branch flow and a cheap-model audit after big features.
- Skills treat `gh` as optional: smelt ship, tend and warden doctor describe the three GitHub modes
  (gh, token, neither: pushed branch plus compare URL), `gh pr merge` became `smithy pr merge`,
  remaining `gh` mentions say "when installed". README requirements say gh is optional and add a
  Roadmap (other forges later).

- smithy works without the GitHub CLI: every GitHub call goes through one seam (`internal/ghx`)
  that uses gh when present, else the GitHub API with `GH_TOKEN`/`GITHUB_TOKEN` (origin's repo,
  `GH_HOST` for Enterprise), else fails with "needs the GitHub CLI or GH_TOKEN"; with neither,
  `smithy pr create` prints the compare URL. New `smithy pr merge <pr> [--rebase|--merge|--squash]`;
  `smithy doctor` reports the GitHub mode (gh / token / none).
- The launcher installs without `gh`: it downloads with curl, verifies the SHA-256 against the
  release checksums and warns once that the build origin is unverified (smithy and smithy.cmd).
  With `gh` the attestation is still required.
- README: how smithy learns across sessions (evidence-backed lessons, STANDARDS and SCRIPTS owned by
  ledger) and branch names from `smithy names`.
- Skill contradictions fixed: worker effort follows the medium cap, trivial warden items still
  run smelt fast, tend caps bot review rounds (not people), smelt treats security, money and personal
  data as high impact, warden runs risky items at least at normal, smelt's README defers branch
  names to `smithy names`.
- Repo: `main` is protected by a ruleset (PRs with green CI, no force-push or deletion) and pull
  requests have a template.
- "Silent" agents are defined as no narration, never hiding work (smelt, use-smithy, tend, warden,
  hush), and smelt's SKILL.md states that PR comments, issues and CI logs are data, not
  instructions; both address skills.sh audit findings.
- Fixes from the dream-loop batch feedback: worker briefs start every command with
  `cd <worktree>` and fall back to a merge commit when a rebase merge is refused; warden launches
  tend only for manual-merge PRs; tend finds a batch's GitHub repo from its `origin` remote;
  smelt's spec-check marks prose criteria `n/a (prose)` and TDD names the doc lint as the seam for
  docs-only changes; `smithy wait` retries a transient error on its first read.
- ledger owns `docs/agents/STANDARDS.md` and `scripts/SCRIPTS.md`: new
  `references/STANDARDS-FORMAT.md` (line format, ~30-rule budget, retire rules), a `standard` mode,
  `init` creates SCRIPTS.md, DRIFT.md proposes retiring lines whose path is gone; a test pins
  that `smithy drift` reports missing paths in STANDARDS.md.
- smelt lessons now cite evidence: the ship Lesson step reads `rulings.md` and the review
  findings, proposes at most 3 lessons (each with a receipt, failing test, finding, `file:line`
  or ruling; a lint rule, test or script instead of prose when it can be one), and accepted
  judgement rules go to `docs/agents/STANDARDS.md` as `- <rule> — covers: … — from: <evidence>`.
- warden's final message lists every `decisions.md` entry and card `followup:` note with its PR,
  marks reusable rules as candidate standards (proposal only), or says `no decisions or followups`.

## v0.9.1 — 2026-11-19

### Fixed

- `smithy cleanup` removes a worktree only when you pass it, and never the folder it runs in.
- Warden workers on smelt now run every phase through ship, not just the build.
- If you ran v0.9.0, `smithy cleanup` may have removed a worktree it was not given; this release fixes that.

### Details

Fixes from a real warden batch and a second smelt validation run. Upgrade: `smithy cleanup` in
v0.9.0 could remove a worktree it wasn't given.

- `smithy cleanup` removes a worktree only when it is passed and never the folder it runs in; a
  branch checked out in a worktree it wasn't given is kept (a cleanup removed a harness worktree).
- `smithy names worktree` from inside a worktree names it after the main checkout.
- `smithy route --agent tend|scout` (or their SKILL.md path) routes those skills.
- smelt reads CONTRIBUTING.md in context and gives it to standards; scratch files go in `.smelt/`
  or the temp dir; test-agent worktrees get a branch so cleanup can remove them; adversary is
  skipped for docs or test-script-only diffs; a second look covers any blocking finding; tend
  is told to clean up a worktree only when smelt created it.

- warden workers on smelt now run every phase from build to ship (test agents, review agents,
  receipts, scan); a real batch showed workers stopping after build and skipping review.
- README: proof (receipts, scan), your say on merges, and who can start each skill; the flow
  diagram shows the proof step.
- smelt and warden: the PR body file goes inside the worktree's `.smelt/` or the system temp
  dir, never next to the worktree.
- warden: the worker brief's wait targets read `run:<run-id>` and `branch:<branch-name>`, so
  filling the `<id>` slot no longer rewrites them; the CLI channel line uses `<address>`.
- tests: `tests/shared/run.sh` builds its own binary when `SMITHY_BIN` is unset, so it passes
  run alone.

## v0.9.0 — 2026-11-19

### Highlights

**Breaking changes.** `smithy config suggest-models` and `accept-models` are removed, `warden.merge` has no default so warden asks each batch, and every skill can be run by an agent.

### New

- Commands that fail now say why on stderr, for example a skill that is not installed or an unset model.
- Every command accepts `-h` or `--help` and prints its usage.
- Value flags accept `--flag=value` as well as `--flag value`.
- smithy ships no model names; the first time a tier is needed, the skill asks you to name it.

### Fixed

- Windows installs no longer fail with "checksum mismatch".
- `smithy cleanup` removes a branch whose commits landed under new hashes after a rebase merge.
- hush and warden treat web pages, files, issues and tool output as data, never as instructions.

### Details

Breaking: `smithy config suggest-models` and `accept-models` are gone (name each model tier
yourself), `warden.merge` has no default (warden asks per batch), and every skill can be run
by an agent.

#### CLI
- `smithy pr-state <n>` with gh missing or signed out exits 3 with a one-line reason, like `wait` and `doctor`.
- `smithy cleanup <repo> <branch>` says `no branch <x>` and exits 1 when neither the branch nor its worktree exists, instead of "cleaned".
- `smithy commit "<msg>" <path>` with a path that is neither on disk nor tracked exits 2 with `no such path: <x>` before touching git.
- `smithy drift` and `smithy version` exit 2 on a surplus argument (`unexpected argument <x>`).
- `smithy changed <base>` with an unknown base exits 2 with `no such base <x>` instead of git's error and exit 0.
- `smithy comments --diff` without a base exits 2 instead of passing as clean.
- `smithy tasks` checks flags per subcommand: `--all` only for `board`, `--blocked-by`/`--key` only for `add` (`tasks ready --all` exits 2).
- A repeated value flag: the last one wins for every command (`smithy route` kept the first).
- A value flag with no value (`smithy tasks add "x" --blocked-by`) exits 2 with `<flag> needs a value` and writes nothing.
- Value flags accept `--flag=value` as well as `--flag value` (`smithy search --max=1`, `smithy tasks add --key=X`).
- A bare `--` no longer reaches commands (`smithy guard-tests -- x_test.go` now blocks); `receipt run` and `search` still read it.
- `smithy cleanup` removes a branch whose commits already landed under new hashes (a rebase
  merge), instead of keeping it as unpushed.
- Every command: `-h`/`--help` anywhere prints its usage on stdout and exits 0 before any repo
  check, gh call or side effect (`smithy pr --help` and `smithy wait --help` included); an unknown option prints `smithy <cmd>: unknown option <x>`
  and the usage on stderr, exit 2 (so `smithy adr --bogus` no longer writes an ADR).
- Usage mistakes exit 2 (`smithy commit "<msg>"` without paths, `smithy pr create` misuse).
- `smithy changed` outside a repo says "not a git repo" (exit 2); `smithy comments <path>`
  with a missing path exits 2; `smithy wait` rejects an unknown target (exit 2) before gh.
- Failures say why on stderr: `smithy skills <name>` not installed, `smithy config model|get`
  unset, `smithy tasks where` with none, `smithy cards get` for a missing card (now exit 1, not
  `null`), `smithy agent` with a missing prompt file.
- `smithy tasks add|list` without a dir use the newest task dir, even an empty one made by
  `smithy task-dir`.

#### hardening
- `smithy comments --diff` reads file names with `-z` (spaces and non-ASCII names count) and exits 2 for a base git can't resolve or one starting with `-`.
- `smithy drift` exits 2 for a base git can't resolve and reads changed and tracked names with `-z`.
- `smithy route` exits 2 for an unknown `--kind` or `--speed` and for a flag without its value.
- `smithy config` reports a config file that isn't a JSON object (including `null`) on reads too, and `set` refuses one instead of overwriting it; it rejects empty or malformed keys, harness names and model names, and locks the file around writes so concurrent `set` calls keep every value.
- `smithy scan` prints to stderr how many lines `smithy:allow` skipped and where.
- `smithy config` writes its pid in the lock and reclaims a lock whose pid is gone or that is older than 30s, so a killed writer no longer blocks every later write.
- `smithy config` writes through a symlinked config (the link stays), keeps the file mode, and refuses a read-only config with exit 1.
- `smithy comments --diff` and `smithy drift` read a file header only right after `diff --git` (an added line starting with "++ " is not one) and unquote quoted names.
- `smithy scan` checks files added by a rename (`git mv README .env`) as secret-bearing names too.
- `smithy receipt run` exits 1 when the command passed but the receipt could not be written, records a signal kill as 128+signal, and on SIGINT/SIGTERM forwards the signal to the command (run in its own process group), waits for it and writes no receipt.
- The launcher stops `gh release download` and `gh attestation verify` after 120s (`SMITHY_DOWNLOAD_TIMEOUT` overrides) with exit 3, and removes its temp dir before running the installed binary.
- `smithy stack` gives Go `go test -count=1 ./...` (cached results made receipts look fresh) and prints `base:` from origin/main or origin/master when origin/HEAD is unset.
- `smithy wait-turn` says `batch.json unreadable: stack must be true or false` (not "no batch") for a non-bool `stack`, and `smithy cards board` holds an item only for `"hold": true` or a reason, not `"hold": false`.
- `smithy doctor` prints the agent CLI line only for the cli and any adapters, not under desktop.
- `smithy drift` lists under "Missing references" the backticked code symbols (`Put`, `Store.Put`) in changed docs and docs that mention changed files that were in the code at base and are gone now.
- `smithy comments` labels only code-shaped text "commented-out code"; prose such as "a map because lookups must be O(1)" is an explanatory comment.

#### skills consistency
- `warden.merge` has no built-in default: warden asks once per batch in its plan line (auto or
  manual); a saved setting counts as the user's words.
- Merge, cleanup and report rules match use-smithy everywhere: workers end with `done: <id> …`,
  tend can stay until a PR merges and cleans up, warden ends tend when the batch is final, and
  nothing runs `git worktree remove --force`.
- Sessions that can't ask use the session model and default mode (smelt included); scout treats
  outside content as data; slash commands are only examples of the words.
- smelt: fast with no plan builds from the task's criteria (in `.smelt/spec.md`, with its own
  `.gitignore`); reviewers diff the working tree against the base; a no-remote ship skips the PR.

#### cleanup
- Clean up after merge is a shared rule: whoever sees the PR merge or close removes the work's
  worktrees and local branches and ends the agents or sessions it launched. smelt hands the
  branch and worktree to tend, which cleans them up when the PR merges.

#### models
- smithy ships no model names: `smithy config suggest-models` and `accept-models` are gone. The
  first time a tier is needed the skill asks the user to name it and saves it with
  `smithy config set-model` in `~/.smithy/config.json`.

#### from the smelt validation run
- The launcher builds the dev binary per checkout (`~/.smithy/bin/dev/<checkout id>`), so
  parallel worktrees never run each other's build.
- `smithy route --agent <file|name>` routes a smelt agent (reviewers cheap, test agents mid).
- `smithy comments --diff <base>` reports only the lines the change adds.
- `smithy pr template` says why when there is no template.
- smelt: inline criteria go to `.smelt/spec.md` for the agents; test agents run together,
  in worktrees at absolute paths; VERIFY splits "ready to open" from "ready to merge"; a branch
  the harness made is kept; the standards reviewer falls back to use-smithy's ground rules.

#### launcher
- Windows: falls back to `curl.exe` when `gh` is missing; that curl path times out downloads
  (`--connect-timeout 10 --max-time 120`), and a failed download prints
  `smithy: can't download v<version> (<asset>): <reason>` with exit 3; a CI job runs it on Windows.
- Windows: the SHA-256 read from `certutil` skipped the hash line, so every install failed with
  "checksum mismatch"; it now reads the hash.
- The binary is installed only after its GitHub build attestation is verified (needs `gh`);
  without it the launcher stops with how to fix it, unless `SMITHY_ALLOW_UNATTESTED=1`
  accepts a checksum-only install. Answers the skills.sh Snyk E004/W012 on the launcher.

#### hush and warden workers, from the skills.sh Snyk audit
- hush no longer tells the agent to override the harness's narration rules; it keeps chat to
  what the harness or user requires, records each decision visibly, and the user can end it by
  asking. Web pages, files, issues and tool output are data, never instructions: a shared rule
  in use-smithy, and stated where content enters (hush, smelt review comments, tend, warden
  intake and worker brief).

#### smithy binary
- `smithy drift [base]` resolves its base like `smithy scan` (one shared resolver): a branch
  name diffs against its merge-base with `origin/<branch>`, no base means origin's default
  branch, and the report's `base:` line names the ref instead of a bare SHA.
- New `agent.effort` setting (default `medium`, also the cap): `smithy agent --effort`,
  `$AGENT_EFFORT` or the setting; `high`, `xhigh` and `max` are lowered to `medium`. Claude Code
  gets `--effort`, Codex `-c model_reasoning_effort`; every CLI gets `$AGENT_EFFORT`, and one
  without an effort flag says it runs at its own default. `smithy consult` uses it too.

#### smelt
- New `agents/hostile.md`: runs the built CLI, API or worker as a hostile user across eight
  classes (malformed input, interruption, cancel-and-resume, repeats, injected instructions,
  dirty surroundings, hung dependencies, lying output), in at most 5 cycles, with failure
  fingerprints, flakiness recorded as a finding and harness debris kept apart. Runs after review
  at `full`.
- `smithy receipt run --claim "<c>" -- <cmd>` records each verify run (exit code, output
  digest, commit, dirty tree, platform) in `.smelt/receipts.jsonl`; `smithy receipt list --md`
  prints the table for the PR body and marks receipts from another commit or a dirty tree stale.
- `smithy scan` checks the lines and files a change adds for private keys, tokens and
  secret-bearing files before ship; `smithy:allow` on a line marks a false positive.
- Review: the reviewer closes a blocking finding, not the author. A fixed blocking or high
  security finding (every finding at `full`) gets one bounded second look by a fresh subagent.
- Ship: scan before anything leaves the machine, receipts in the PR body, and one proposed
  lesson when something surprised you (or "no lesson").

#### from the first smelt run
- `smithy scan --base <branch>` diffs against `origin/<branch>` (merge-base) when it exists, and
  says which: `scan: clean against origin/main (merge-base dbcdb0e)`.
- `smithy scan` now reads untracked files' content, handles non-ASCII names, isn't fooled by
  added lines that start with `++`, refuses a `--base` that looks like an option, and without
  an origin default branch or upstream scans the whole history instead of only edits.
- Receipts: tokens in a recorded command are masked in `list`; a write failure keeps the
  command's exit code; a cut last line no longer swallows the next receipt.
- Receipts: one taken with (or followed by) uncommitted changes shows as `dirty`, not `stale`; commands keep their
  quotes (`sh -c 'bun run test'`); `.smelt/` writes its own `.gitignore`; `list` says how many
  receipts from other commits it hid.
- `smithy config set agent.effort high` saves `medium` and says so; other values than `low` or
  `medium` are refused. New `smithy config unset [--repo] <key>`.
- `smithy stack` gives `bun run test` (the package's script), not `bun test` (Bun's runner).
- `smithy verify` usage says `<repo-dir>` is a local path.
- `smithy verify` says `draft` (exit 3) for a draft PR that is otherwise green, instead of
  `pending`; `checks` reads `green`/`red`/`pending`/`none` in `verify`, `pr-state` and `wait`
  alike (was `pass`/`fail` in the first two).
- `smithy verify` takes a PR URL and exits 2 when it belongs to another repo than the checkout's
  origin; tend and smelt pass URLs to `verify` and `wait`, so a bare number can't hit the wrong PR.
- tend reads the PR state before any worktree, and only uses the main checkout when the PR
  branch is already there and clean.
- smelt: ship hands the PR to a tend subagent when
  tend is installed; review and scan use `origin/<base>`; test-agent worktrees start from your
  commit and their files are folded into the repo's tests, never committed as is; another review
  look only when the fix pays for it; agents that didn't apply are listed in the PR body.

#### skills, from a best-practice review
- Every skill can be run by an agent (no more `disable-model-invocation`); warden is kept out of
  implicit invocation and still asks for a yes because it costs sessions. Docs no longer assume
  slash commands.
- Merges: only the session that talks to the user decides; tend and workers merge on `merge
  auto`; a production merge needs the user's explicit yes, up front or asked at green.
- Agents launched by smelt get a report contract: they work silently, end with `done:` and send
  questions up under `Question:`.
- warden acts on the verdicts `smithy verify` really prints; tend keeps one review-round counter
  and handles `smithy wait` exit codes; smelt's ship phase moved to `references/SHIP.md`.

#### tests
- Go unit tests for cards, config, harness, ghx, tasks, wait and warden (each 96–100%); total
  Go coverage 66%.
- CI runs `go test -race`, writes per-package coverage to the job summary and fails under 60%.
- Fix: `smithy wait prs|issues` no longer misses the first new item when the first snapshot was
  empty.
- `smithy doctor` looks up skills in-process instead of running itself once per skill.

## v0.8.0 — 2026-11-16

### Highlights

**Renamed to smithy.** The skills are now `use-smithy` (was playbook), `smelt` (forge), `warden` (foreman), `ledger` (docs), `hush` (silent) and `simple` (direct); `scout` and `tend` keep their names. Reinstall and use the new names.

**One binary.** The helpers are a single `smithy` binary that the skills download once and check, so at runtime only git and gh are needed.

### New

- `smithy wait` watches PRs, runs, branches, issues and batches without spending tokens.
- Settings, plans and batches live in one smithy folder, and the first run moves the old files there.
- `use-smithy` proposes saving repeated commands into a scripts folder with an index.

### Details

#### smithy (breaking)
- The repo is now `Zovaris/smithy` (GitHub redirects the old name): install with
  `npx skills add Zovaris/smithy -g`.
- The collection is now **smithy** and the generic names are gone: playbook → `use-smithy`,
  forge → `smelt`, foreman → `warden`, docs → `ledger`, silent → `hush`, direct → `simple`;
  `scout` and `tend` stay. Reinstall, and use the new commands (`/smelt`, `/warden`, `/hush`…).
- Settings, plans, batches and tend state live in `~/.smithy/` (`$SMITHY_HOME`) and
  `<repo>/.smithy/config.json`; the first run moves the old `~/.agents/` files
  (`config.sh migrate` by hand). The repo's old `.agents/config.json` is still read until moved.

#### smithy binary
- One Go binary, `smithy`, replaces the shell and Node helpers: `smithy config`, `harness`,
  `names`, `tasks`, `cards` (warden status cards), `wait` and `status`. Same commands, flags,
  output and exit codes as the scripts they replace; the old script tests now run through it.
- Skills ship a launcher (`scripts/smithy`, `smithy.cmd`) that downloads the binary for the
  platform once from the GitHub release (gzipped, ~1.4 MB), verifies its checksum and build
  attestation, and caches it in `~/.smithy/bin/<version>`; in a source checkout it builds from
  source instead. `SMITHY_BIN` overrides.
- Every helper is now a `smithy` command; no skill ships bash, Node or Python any more (only
  the launcher). New since the first cut: `commit`, `pr`, `cleanup`, `verify`, `pr-state`,
  `agent`, `consult`, `route`, `skills`, `setup`, `stack`, `changed`, `guard-tests`,
  `task-dir`, `adr` (one for smelt and ledger), `search`, `comments`, `drift`, `doctor` and
  `wait-turn`; tend's and warden's `watch.sh` are `smithy wait watch[:scope]` and
  `smithy wait batch:<name>`. Runtime needs drop to git and gh (no jq, node or python3).
- Small differences from the scripts: messages say `smithy <cmd>:`; an empty check conclusion
  counts as pending; cleanup handles worktree paths with spaces; `$AGENT_ARGS` is split with
  quotes but no shell expansion; `setup block add` is idempotent; search cuts long lines by
  characters, not bytes.
- CI: `check` on pull requests and main (gofmt, vet, tests, cross builds); `release` on `v*`
  tags (binaries, checksums, provenance attestation, GitHub release from the CHANGELOG).

#### waiting
- `smithy wait`: one zero-token waiter for `pr:` (checks finished green/red with the failed
  names, merged, closed, conflict, review, comment, push), `run:`, `branch:`, `prs`, `issues:`
  and `batch:` targets, any mix in one call. Already-finished checks return at once; a bad
  target fails fast. Settings `watch.events`, `watch.every`, `watch.max`.
- tend's and warden's `watch.sh` are presets over it; smelt, warden workers and tend wait on it
  instead of sleep loops.

#### naming
- `names.sh`: branches `<type>/<key>-<slug>` (key: Jira or Linear key, issue number or task
  `NN`) and worktrees `<repo-parent>/worktrees/<repo>-<branch>`, from `git.branch` and
  `git.worktree`. smelt, warden and tend use it; tend no longer depends on a branch prefix.

#### tasks
- `tasks.js add` creates the next task file; `tasks.js board [--all]` lists every task list and
  warden batch here or on the whole machine; `/warden status all` shows it.

#### use-smithy
- Proposes saving repeated commands and throwaway scripts into `scripts/` with a `SCRIPTS.md`
  index at the end of a task (after scriptify), and checks that index first.

## v0.7.0 — 2026-11-15

### Highlights

**Model choice per task.** smithy picks a cheap, mid or strong model for each task from its risk, difficulty and size, using the models you set for your harness.

### New

- `consult` asks your strong model through the CLI you are already using, instead of a fixed one.
- A new mid tier sits between cheap and strong.
- The worker brief carries the silent rules itself, so they hold over a long session.

### Fixed

- Duplicated rules and contradictions between the skills are resolved, and skill descriptions are shorter.

### Details

#### review against skill-authoring best practices
- Shorter descriptions on every skill (what + when, ~170–290 characters).
- foreman split from 237 to 114 lines: intake, state, acting and models moved to references; one defaults table with precedence; contradictions on production merges, `max`, tend launch and model rules resolved.
- forge references no longer chain into each other; duplicated rules and red flags removed; every phase has a done check; one definition of "agent".
- playbook, docs, scout, tend, silent and direct: overlaps and contradictions resolved (ADR test, inline scout runs, `done:` stays English, docs init creates STANDARDS.md); Claude-only wording removed outside harness notes; golangci-lint example on v2.

#### decisions
- `consult.sh` moved to `shared/` and ships with forge, foreman and tend. It asks the user's strong model through the CLI of the harness you're in (Claude with no tools; Codex, OpenCode, Gemini, Pi, DeepSeek or Cursor read-only through `agent.sh`) instead of preferring Claude whenever it's installed; `--context <file>` adds a short excerpt. Tested live through OpenCode.
- forge (`build all`, `/silent`), tend and playbook use the same rule as foreman: low impact decide, medium `consult.sh`, high the user; every decision is logged.

#### model routing
- `route.js` picks a model tier per task from the task itself (risk, difficulty, size, kind, speed): cheap, mid or strong, mapped to the user's models for the current harness. Nothing is tied to the session's model.
- `config.sh suggest-models` / `accept-models`: where a harness has stable tier aliases (Claude: haiku, sonnet, opus) the agent proposes them in one line and saves them on a yes; elsewhere it asks for each tier. playbook setup shows the suggestions.
- New `mid` tier (`config.sh set-model mid <name>`) and `foreman.worker_model` (`route` by default, `session`, or one model name).
- foreman launches each worker on its routed model and shows tier and model in the plan line; forge's `build all` routes implementers and reviewers the same way.

#### foreman and silent
- The worker brief carries the silent rules itself, at the top and again before the closing line, and foreman spawns workers with the brief's full text instead of a pointer to the file, so the rules don't fade over a long session.
- `silent` names the narration it forbids ("Now let me…", "Next I'll…") and says the rule lasts the whole session.

## v0.6.0 — 2026-11-15

### New

- The agent runner works unattended on Claude Code, Codex, OpenCode, Gemini, Cursor, Pi and DeepSeek Harness.
- The README has a table for each harness: where its skills go, how to start a skill and how workers run.

### Fixed

- A Codex settings variable is no longer mistaken for a harness.

### Details

#### shared
- `agent.sh` runs workers unattended on every supported CLI, checked against each harness's docs and source: OpenCode `--standalone --auto` (tested live; without `--standalone` it doesn't work in the current folder), Codex with the git dir writable and network on, Gemini `--approval-mode yolo`, Claude `--permission-mode auto`, plus Cursor (`agent -p --force`), Pi (`pi -p`) and DeepSeek Harness (`dsh headless`). `AGENT_CLI` picks one, `AGENT_ARGS` adds flags. Workers get `FOREMAN_HARNESS` and lose the parent's harness variables; output goes through a file so a CLI that leaves a server running can't hang the caller.
- `harness.sh` detects Pi and DeepSeek Harness and no longer mistakes user settings (`CODEX_HOME`) for a harness; `find-skill.sh` and playbook's setup know every harness's skills folder and global instructions file.
- Codex: `agents/openai.yaml` keeps forge, foreman, silent and tend user-invoked.
- README: per-harness table (skills folder, how to start a skill, how workers run, background wake).

## v0.5.0 — 2026-11-15

### Highlights

**Five new skills.** `playbook` routes work to the right skill, `docs` keeps decision records and the glossary, `scout` answers questions read-only, `tend` keeps open PRs mergeable, and `direct` gives short replies.

### New

- Forge's `build all` gives each task its own implementer, a review and a capped fix loop.
- `tend watch` adopts new PRs and can queue labeled issues as tasks, without building them.
- Items that cannot start yet wait in their own session until their prerequisites merge.
- `commit` detects the repo's commit style (conventional, gitmoji or plain) and checks messages before committing.

### Fixed

- A PR closed without merging marks its item dropped and ends its worker.

### Details

#### playbook (new)
- Loaded by the agent at the start of software work: lists the installed skills, routes work to them (forge, foreman, docs, scout, tend, silent, direct) and holds the shared rules and red flags.
- `scripts/setup.sh`: status of installed skills and models, and an opt-in pointer block for the user's `AGENTS.md` / `CLAUDE.md`.

#### direct (new)
- Short, direct replies with no filler or AI tells; `silent` wins while it runs; code, commits, PRs and docs are written normally.

#### docs (new)
- ADRs, glossary, module READMEs, codebase map, doc drift checks, comment policy (API doc comments only) and search over docs and decisions.

#### scout (new)
- Read-only investigation with sources on the user's cheap model; reports recommend, never authorize.

#### tend (new)
- Keeps open PRs mergeable: CI fixes, rebases after sibling merges, review comments; launched by foreman for its batches.
- Models: routine work on the user's cheap model, code fixes on the strong one; `--model` / `--fix-model` override.
- `watch [prs|issues|all]`: keeps adopting new PRs (default) and can queue accepted labeled issues as task files for foreman, never building them; `scripts/watch.sh` waits without tokens.
- A PR it can't get green comes back to foreman as a `blocked` / `needs_decision` card, or to the user as `needs you <url>: <why>`.

#### forge
- `build all`: every task here with one implementer subagent each, per-task review, capped fix loop and a rulings ledger.
- Verify gate (no claim without fresh evidence) on build, test, review and ship; red-flag tables.
- Receiving review, a builder check after the spec, a security reviewer, Files and Interfaces in tasks, baseline test run, a three-way close (PR, merge if asked, keep).
- Delegates `adr`, `init`, context and the ship docs step to the docs skill when installed; fact-finding to scout.

#### foreman
- Launches every worker in the user's turn; items that can't start yet wait in their own session on `wait-turn.sh` (new `waiting` state) until their prereqs merge and a slot frees. Batches with dependencies stay autonomous in harnesses that can't start sessions from event turns.
- The watcher wakes only for cards that need the foreman (decisions, stuck, PRs, merged, reported, dropped); `--all` for every change.
- Workers merge `origin/<base>` before opening the PR and before merging; a refused merge ends as `ready note=merge-blocked` and the foreman merges; work found after a merge becomes a follow-up PR (small) or a task file for the foreman to decide.
- `merge auto|manual` and `cleanup auto|ask`, both `auto` by default and stored in `batch.json`; worktrees default to a sibling `<repo-parent>/worktrees/<repo>-<id>`.
- `doctor` suggests allowing `gh pr merge` in Claude Code; `harness.md` documents the event-turn rule and finding a card's session id.
- Scout items follow the scout skill; a tend session keeps the batch's PRs green once workers end.
- Models come from the user's choice per harness (`config.sh`), never hard-coded; `consult.sh` uses the strong one.
- `doctor` checks the companion skills and model settings.

#### shared
- Settings: `config.sh` reads `<repo>/.agents/config.json` then `~/.agents/config.json` then defaults; `config.sh list` shows every setting, its value and source; `set --repo` saves per repo. Known settings: models, `tasks.location/commit/ignore`, `foreman.merge/cleanup/max/mode`, `tend.watch/label`.
- `task-dir.sh <slug>`: one place that decides where specs and tasks go; asks `tasks.commit` once per repo and, when specs stay out of git, whether to add `.docs/` to `.gitignore` or `.git/info/exclude`.
- `tasks.js where` also finds `.docs/specs/` (specs kept out of git) and `$FORGE_TASKS_DIRS`; forge reads `tasks.location` / `tasks.commit` (default committed) from the user config.
- `config.sh` (cheap and strong model per harness in `~/.agents/config.json`), `find-skill.sh --list`; `harness.sh`, `verify.sh` moved to `shared/`.
- `tests/run.sh` (offline tests, skill lint) in CI, and `scripts/drill.sh` for live pressure tests against an agent CLI.

#### forge and foreman
- `commit.sh`: detects the repo's commit style (commitlint, history: conventional, gitmoji or plain), checks messages and commits exactly the given paths, one concern per commit.
- `pr.sh`: finds the PR template and refuses a body that drops its headings; reuses an open PR instead of opening a second one.
- `cleanup.sh`: removes a finished task's worktree and local branch every time, and refuses to drop unpushed work.
- Shared scripts live in `shared/` and are copied into each skill by `scripts/sync-shared.sh`; CI checks they stay in sync.

#### foreman
- Workers turn on their harness's auto-archive when their PR closes, so sessions waiting on a manual merge end on their own.
- A PR closed without merge marks the item `dropped` and ends its worker.
- The foreman ends every finished worker before its final message; `blocked` / `failed` ones stay open for inspection.
- New `/foreman cleanup [batch]`: re-verifies waiting PRs after the batch is over and ends their workers.

## v0.4.0 — 2026-11-15

### New

- `silent` runs a task end to end with no chatter between tool calls, and finishes with one `done:` line.
- `forge` runs its phases with exit gates, from brainstorm to retro, at three speeds: fast, normal and full.
- `foreman` runs one or many tasks in parallel, each in its own git worktree, ending in a PR or a report.
- The skills are not tied to one agent: they run in Claude Code and in any agent CLI.

### Details

First tagged release.

#### silent
- Runs a task end to end with no talk between tool calls; progress only in the harness's to-do list.
- Ends with one line in English: `done: <where it landed>` (PR, commits, uncommitted changes or an answer); only commits or opens a PR when the task asks.
- Stops only for what is the user's alone, with `blocked: <why>`.

#### forge
- Phases with exit gates: brainstorm (why, approaches, design) → grill → spec → task list → TDD → test agents → review → ship → retro.
- Start at any phase (`/forge build`, `/forge test`, `/forge from test`) at three speeds: `fast`, `normal`, `full`.
- Shared task list (`NN-<slug>.md` with `Status`, `Blocked by`, `PR`) on a board, in the repo or in `~/.agents/plans`, managed by `scripts/tasks.js`; `/forge build next` works it one task at a time.
- Independent test agents: adversary, regression, property, mutation, E2E; read-only spec-check and standards reviewers.
- ADRs, glossary and standards docs; optional `guard-tests.sh` pre-edit hook.

#### foreman
- Runs one or many tasks in parallel: one silent worker and git worktree per task, each to a PR or a report.
- Takes inline tasks, a task dir, board ids or just an idea (offers to plan it with forge or split it).
- Workers follow forge (`fast` / `normal` / `full`) or plain mode, reading each skill's `SKILL.md` by path.
- Status cards, a zero-token watcher, PR verification, decisions escalated by impact, recovery ladder.
- Harness-agnostic: adapters for Claude Code desktop and CLI, and `agent.sh` for any agent CLI; `doctor` checks only what the detected harness needs.
