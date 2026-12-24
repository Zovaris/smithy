---
version: alpha
name: smithy-web
description: Slab on the web. Browser view of the same workspace as the TUI, on Sephiro's Temper theme.
# Token names match docs/design/tui.md. Values: steel, from apps/web/src/theme/temper.css (--t-* layer).
colors:
  light:
    surface: "#f7f7f6"   # --t-bg
    raised:  "#efefee"   # --t-side, --t-card #ffffff
    focus:   "#f0f0ef"   # --t-raised
    border:  "rgb(23 23 23 / 0.09)"
    strong:  "#18181a"
    text:    "#52525a"
    muted:   "#66666e"
    accent:  "#c2410c"
    ok:      "#15803d"
    warn:    "#a16207"
    err:     "#dc2626"
  dark:
    surface: "#141415"
    raised:  "#0f0f10"   # card #19191b
    focus:   "#232325"
    border:  "rgb(237 237 237 / 0.08)"
    strong:  "#ededed"
    text:    "#a1a1a6"
    muted:   "#8e8e94"
    accent:  "#f2762e"
    ok:      "#4cc38a"
    warn:    "#e3b341"
    err:     "#e5484d"
typography:
  sans: {fontFamily: "Geist, ui-sans-serif, -apple-system, system-ui", fontSize: 14px, lineHeight: 1.5}
  mono: {fontFamily: "Geist Mono, ui-monospace, SF Mono, Menlo", fontSize: 13px, lineHeight: 1.5}
rounded: {xs: 0, sm: 0, md: 0, lg: 0, full: 0}
spacing: {gutter: 16px, indent: 24px, block-gap: 16px, chip-gap: 8px, sidebar: 320px}
motion: {spring: "bounce 0, ~180ms", reduced: "prefers-reduced-motion or ui.reduce_motion: none"}
components:
  tab:            {bg: "{colors.raised}", fg: "{colors.muted}"}
  tab-hover:      {fg: "{colors.strong}"}
  tab-active:     {bg: "{colors.accent}", fg: "{colors.surface}", weight: 600}
  tab-focus:      {outline: "2px {colors.accent}"}
  tab-disabled:   {fg: "{colors.muted}", opacity: 0.5}
  input:          {bg: "{colors.focus}", rail: "3px {colors.accent}"}
  input-disabled: {rail: "{colors.border}"}
  row-focus:      {bg: "{colors.focus}", rail: "3px {colors.accent}"}
---

# smithy web design: Slab

## Overview

The web app (`apps/web/`, Preact; built into `apps/cli/internal/surface/web/dist/app`) shows the same sessions, asks, links
and settings as the TUI and follows the same rules as [tui.md](tui.md): flat, square, hierarchy from
tiers, the theme accent for focus/you/active, signals only for state, one status vocabulary.
Components come from Sephiro (`@zovaris/sephiro`); fixes go to Sephiro by PR, not into `apps/web/`.

## Colors

Root attributes, one switch each:
- `data-sephiro-theme="temper"`.
- `data-accent="<theme>"` = `ui.theme` (frost, plum, moss, dune, dusk, rose, flexoki, tinta; steel sets none), read and
  saved through the daemon (`/v1/settings/ui.theme`, `apps/web/src/lib/theme.ts`), so web and TUI match.
- `data-mode="light|dark"`, else `prefers-color-scheme`.

`temper.css` maps `--t-*` (smithy roles) onto `--sph-*` (Sephiro tokens). Components read only
`--sph-*`. Each non-steel palette is its own `theme/accents/<name>.css`, loaded when picked. Theme blocks copy hex from `apps/cli/internal/surface/tui/kit/theme.go`; change both in one PR.

| tui.md token | `--t-*` | `--sph-*` |
|---|---|---|
| surface | `--t-bg` | `--sph-bg` |
| raised | `--t-side`, `--t-card` | `--sph-surface` |
| focus | `--t-raised` | `--sph-raised` |
| overlay | (raised + mix) | `--sph-surface-elevated` |
| border | `--t-line` | `--sph-border` |
| strong / text / muted | `--t-text` / `--t-text-2` / `--t-text-3` | `--sph-text` / `--sph-text-muted` |
| accent | `--t-ember` | `--sph-accent`, `--sph-focus` |
| ok / warn / err | `--t-ok` / `--t-wait` / `--t-fail` | `--sph-success` / `--sph-warning` / `--sph-danger` |
| info | missing: add `--t-info` | missing |

Known gaps: steel's web base is a graphite neutral, not TUI steel; no info token yet. Text on an
accent fill uses `--sph-on-accent`. Text tiers clear 4.5:1 and the accent and signals 3:1 on every surface tier, in every theme and mode; `apps/web/src/contrast.test.ts` holds them there.

## Typography

Geist and Geist Mono. Transcript, tool rows, shell and chips in mono; settings and dialogs in sans.
Weight 600 for titles, user text and the active tab. Sentence case, no uppercase or tracking.

## Layout

Same structure as the TUI. Sidebar (320px) from 1024px wide; below it the sidebar moves behind a
header button. 16px gutter on phones, no horizontal scroll, `100dvh` for full height.

Desktop:
```
+------------------------------------------------------------------+------------------+
| [◆ smithy] v0.26 · skills                    tend ▪  ⠹ working   | fix the flaky    |
| [main] [⠹ fix-ci] [? review] [+]                                 |                  |
|                                                                  | Context          |
| ▌ fix the flaky test in tests/run.sh                      14:01  | ██████▒▒▒▒  46%  |
|   builder  sonnet · high                                         | Spend            |
|    ▪ Read  tests/run.sh                              ✓ 53 lines  | today     $0.84  |
|   [$] bash tests/run.sh                          exit 0 · 1.8s   | Links            |
|                                                                  | ▪ #276 fix ...   |
| ▌ Questions: Keep the retry or remove it?  (1 / 2 / your own)    |   ci ⠹ 4/6       |
| ▌ ›                                                              | Queue 1 rerun    |
|   [builder] [sonnet] [effort high] [2 queued]          12.4k tok |                  |
+------------------------------------------------------------------+------------------+
```
Phone: header, tab chips scroll sideways, transcript, ask panel and input docked to the bottom.

Panel toggles are a mirrored pair at the outer ends of the header: the left one (far left, `⌥[`)
shows or hides the sidebar from 1024px, the right one (far right, the same icon flipped, `⌥]`)
docks or folds the side panel from 1280px; both are in the ⌘K palette under Layout and kept per
browser (`smithy.side`, `smithy.rail`). Under 1280px the side panel opens as a sheet from the header.

Side panel in a session, top down: `Sessions` (the parent `↑`, this session on a rail, each
sub-session `└`; hidden without family), `Context` (one accent bar of the window, `used of window`
with the share, cache, spent; `details` opens `/context`), `Branch` (uncommitted `+a −r · N files`,
the branch's PR with its check mark, `your open PRs` up to three then `+N more`; only failing checks
take colour; a PR row opens the PR), then the diff, decisions, links (minus the branch PR), agents,
tend and cost. Composer, panel and `/context` read one context source: the last measured turn (or a
later estimate after a compaction) from the stream, the window from `GET /v1/sessions/{id}/context`.
The composer shows `12% ctx · cache 85%` right of the chips in muted mono; unknown parts are left
out. `/context` is a dialog: `used of window` and the share, a one-hue bar of the window where only
the largest category is accent (the others two muted shades, free space the focus tier), then
Model, Cache hit and one row per category with tokens and % of the window; empty rows hide.
Left sidebar, compact (the default): a 48px icon rail with the brand mark and the pages (Decisions …
Schedules; each a 36px icon with a tooltip `Board (⌥4)`, an aria-label and the Decisions count as a
corner badge), beside a panel with New session and the sessions, one line each (title, status mark,
age), grouped Running then Recent when something runs; only the list scrolls, the footer (live,
sidebar mode, `⌘K`, theme) stays pinned. Full: brand, New session, the pages with labels, then the
same list with two-line rows. The mode is in Settings → Appearance and the ⌘K palette (Layout), kept per browser
(`smithy.sidebar`).
The left list hides archived sessions; `Archived N` switches to them; each row's archive icon
button (22px, tooltip `Archive`, aria-label `Archive <title>`, raised background on hover) shows on
hover or keyboard focus, in compact rows in place of the age, always on touch; archiving shows an
`Archived` toast with Undo for 5s. Toasts are Sephiro's ToastViewport, bottom-right, stacked (three
visible), 112px up so they never cover the composer or its send button. The new-session page lists five recent sessions by
last activity, this project's first, others with their project name.

Pages that are a list (Bots, Decisions, Sessions, Projects, Plans, Automations, Memory) are `.page.narrow`: one 820px
column in the middle, and the page head lines up with it, so a row's name and its value stay close. Stats, Usage and
the Board use the full width.

Content width: one token, `--w-content` (1280px), for the conversation, composer, new session and
every page (Decisions, Agents, Board, Bench, Settings, Workflows, Schedules), centred with 16px
gutters. In the chat, prose and your own messages stop at 76ch so lines stay readable; code blocks,
tool rows and diffs use the full width. The Board's columns (Sephiro TaskBoard, at least 240px
each) scroll sideways when they do not fit.

## Elevation & Depth

Tiers, not shadows. Dialogs: raised body, full-width accent title bar, a 4px offset shade in the
darkest ramp step right and below, and a dimmed backdrop. `--sph-shadow-popover` stays for popovers
only. No `backdrop-filter`.

## Shapes

All radii 0. The rail is a 3px accent inline-start bar on the user message, the input and the focused
row; it marks a state (you, focus), so it is not decoration.

## Motion

Dialog open/close and value changes use a spring with no bounce, ~180ms, opacity and transform only;
never `transition: all`. Spinner is the braille set at 80ms (CSS `content` frames, 1em, line-height 1). `prefers-reduced-motion` or
`ui.reduce_motion`: no motion, a still spinner frame plus the word "working". Motion never delays input.

Loading: every view that is still reading shows one loader: a 16px square in the working colour,
centered, blinking like a working mark, only after 300ms so a fast load shows nothing (under reduced
motion it stays still). It sits in the main column, so it arrives with the view transition. An error replaces it with text.

Navigation reads wouter's hash location (`useHashLocation`; routes `#/new`, `#/s/<id>`, `#/<page>`).
Only page-to-page navigation (Board → Bench, New session → Settings) runs inside
`document.startViewTransition`, and only the main column (`view-transition-name: main`) takes part:
it fades out in 90ms and in over 140ms after a 60ms delay, ease-out, no movement. Opening or
switching a session never uses a view transition: it is instant, and only the message list fades in
over 100ms. The root (sidebar, rail, header) does not animate and the sidebar is
`view-transition-name: none`, so its highlight switches at once. No support or reduced motion: the
view swaps at once. Back/forward too.

## Voice & Content

English, terse, same strings as the TUI: `done:`, `exit 0 · 1.8s`, `ci ✓ · 1 review`,
`→ Asked 1 question`, "earlier runs, agent not recorded". No em dashes in UI copy.

## Components

Status vocabulary as in tui.md: square mark, `ci ✓` / `ci ✗` / `ci ⠹ 4/6`, warn `?` chip, spinner. No
circles. Every mark has text or an `aria-label`; live updates use a polite live region.

| Surface | Sephiro | States |
|---|---|---|
| Settings (`/config`) | `SettingsList`, `Select`, `Toggle`, `SegmentedControl`, `Slider` | one 720px column in the middle of the sheet; the head reads `Settings / <section>`; a group opens with a 12px label and a hairline; a row is its name over one line of help on the left and its control on the right edge (56px at least); edited `•` accent with Reset in a fixed slot left of the control; themes are 32px chips (page, text, accent swatch); the switch is square; Visibility is a row of dots |
| Home (new session) | `Menu`, `Popover`, `IconButton` | one 820px column in the middle of the view: a card with "To" (a coding session, the last three bots used, the others in a menu) over the composer and its quiet pickers; under it Waiting on you (three rows, answered there when the choice is between two short options) and Recent (five rows, with the face or mark of who works); Start from a skill only before the first session. A browser has no background; in the desktop app a painting is named in the bottom-left corner (artist, title, year) beside a button that shows another, and the lists get a ground of their own |
| Bots | `Drawer`, `Input` | the sidebar lists five, over the sessions: the ones that need you, then the ones that work, then the last used; the rest are on `#/bots`, with a search from nine on. A bot opens in your conversation with it; the side panel starts with a tab of its name (routines, other conversations, where it answers, how it works). With no conversation yet, or for a new topic, the page is its face, the composer and those same sections |
| Palette | `CommandPalette` | open, item focus = focus bg + rail |
| Usage, doctor, ask | `Dialog` | open, closing; check rows ok / warn / failed |
| Batch, queue | `TaskBoard` | running spinner, waiting `?`, done, failed |
| Period and view switch | `SegmentedControl` | active = accent fill, on-accent text |
| Lifetime usage (Usage page) | `Stat`, `MetricTable`; the heatmap is local (`features/lifetime`), a chunk loaded when the page opens | tiles 6/3/2 to a row by container width; heatmap one tab stop, arrows move day (up/down) and week (left/right), hover or focus selects, the day line under the grid is a polite live region and each cell's `title`/`aria-label`; levels are quarters of active days in `--t-ember` mixed into `--t-card` at 32/55/78/100 %, empty 9 % text; weeks shown = what fits (8-53); the 7-day table drops Input and Cache read under 30 weeks of width |
| Tabs, chips, rail, panels, charts | local `apps/web/src/components` (`rail`, `panel`, `decision`, `charts`, `links`) | default, hover, focus-visible (2px accent ring), active, disabled, running, failed |

Every interactive element is a `<button>` or `<a>`, with hover, focus-visible, active and disabled.
Data views have loading, empty and error states.

## Do's and Don'ts

| Do | Don't |
|---|---|
| Colours only from `--sph-*`; add a token first | Hex literals in components |
| Keep `temper.css` equal to `theme.go` | Drift a palette on one surface |
| Depth from tiers, focus from accent | Radius, decorative shadows, gradients |
| Square marks and text badges | Circle status dots |
| Fix Sephiro upstream | Fork a Sephiro component in `apps/web/` |
| Motion behind the reduced-motion check | Motion that blocks input |

## Verification

`bun` checks in `apps/web/`, then Playwright screenshots at 390px and 1280px, in steel and one other theme,
light and dark. If this doc and the screenshots disagree, update the doc.

## Logo

The smithy mark is smithy-web's mark: an anvil with a diamond on top, one solid shape in one colour
(`#ff7b40`), on a 36 grid, with no gradients. The app draws it as `Mark` in `components/icons.tsx`,
and the favicon is the same SVG. The PNG and ICO app icons are the mark at half the width of a dark
tile, made by `apps/web/scripts/icons.mjs`: the desktop badge is `#1d1d20` on the 824px macOS grid
with transparent corners, the web icons are full-bleed `#141415`. The TUI's wordmark is text pixels
and does not draw the mark.

## Agent marks

A chat avatar shows the harness's mark: one monochrome path in `currentColor` (no brand colours),
from `apps/web/src/components/marks.tsx`, a lazy chunk; until it loads, and for a harness without a mark
(pi, dsh, anything new), the two-letter badge stays. The TUI keeps the agent's name: it has no text
equivalent.

| Harness | Mark | Source | License |
|---|---|---|---|
| claude | Claude | Simple Icons 16.39.0 `claude` | CC0-1.0 |
| codex | Codex | LobeHub icons-static-svg 1.107.0 `codex` | MIT |
| opencode | opencode | Simple Icons 16.39.0 `opencode` | CC0-1.0 |
| agy | Antigravity | LobeHub icons-static-svg 1.107.0 `antigravity` | MIT |
| copilot | GitHub Copilot | Simple Icons 16.39.0 `githubcopilot` | CC0-1.0 |
| grok | Grok | LobeHub icons-static-svg 1.107.0 `grok` | MIT |
| cursor | Cursor | Simple Icons 16.39.0 `cursor` | CC0-1.0 |

LobeHub icons are MIT (github.com/lobehub/lobe-icons). The marks are trademarks of their owners and
only name the harness a session runs on.

