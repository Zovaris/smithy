### Highlights

- The web and desktop app have a new shell, "Bench and Sheet": one sidebar (server, search, New
  session, the pages with their counts and keys, your sessions by project, Settings), one solid
  sheet for the work with a single 44px head, and a one-line status bar. The compact icon rail is
  gone.

### New

- Status bar: live or reconnecting, the mode (auto and tend), how many sessions work and how many
  decisions wait, the keys of the view in front, your plan's 5-hour and weekly limits as dot meters
  and today's spend. A meter shows only when an agent has reported that limit.
- A page's name shows once, in the sheet head, beside its tabs and controls (Stats and Automations
  have their tabs there).
- The sidebar lists sessions by project with square status marks; its filter opens from the
  heading.
- Geist and Geist Mono ship with smithy and load after the first paint.

### Details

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
- Status bar (`components/shellbar.tsx`, `lib/shellbar.ts`): limits come from the `session_limits`
  events already in the store (the most recently active session that reported each window; a
  window past its reset is dropped), spend from `GET /v1/usage/budget`. No number is ever a
  placeholder.
- Fonts: `theme/fonts.css` (`@fontsource-variable/geist`, `geist-mono`, OFL 1.1, Latin and Latin
  Extended, `font-display: swap`) is a lazy stylesheet asked for after the first render; the
  first-load budget is unchanged at 36 KB (35.1 KB used).
- Tests: `sidebar.test.ts` covers the new shell, `contrast.test.ts` the bench's hovered and current
  rows in all 18 themes, `fonts.test.ts` the lazy fonts; `scripts/sizes.mjs` walks one sidebar.
