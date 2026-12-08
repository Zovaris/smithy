### Fixed

- The session's side panel (Changes, Timeline, Context) sits on the sheet again, like the
  conversation, with a 1px divider between them, in light and dark and with the translucent window
  on or off. Only the sidebar and the status bar are on the bench.
- Settings > Appearance > Transparency lights one dot at its 40% minimum instead of none.

### Details

- `app.css`: an open `.rail` continues `.main` (its `--t-bg`, one `--t-line-strong` border and
  radius around both, `--t-line` between them); `sessionside.css` drops its `--t-side`, `glass.css`
  no longer lists `.rail` on the bench. `scripts/sizes.mjs` checks at 1440 that the panel's
  background equals the sheet's in both modes with `data-glass` set and unset.
- `settings.css`: `#set-tint`'s fill is at least one dot (Sephiro's progress is 0% at the minimum).
