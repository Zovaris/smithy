### Fixed

- On a phone (320 to 430px wide) the session composer's bottom row fits: the agent picker no longer
  runs off the left edge and the model label no longer overlaps the context meter.

### Details

- `features/chat/statusbar.css`: under 720px the composer row's controls keep their width except the
  agent and model chip, which shrinks; the model label truncates with an ellipsis, the context
  meter drops its "context" word (`.ctx-pill .cl`) and the commands button is the `/` key alone.
  Controls stay 32px; wider windows are unchanged.
- `scripts/sizes.mjs`: on the phone pass the session composer row is checked at 320, 390 and 430
  wide: no sideways scroll, no control outside the row, no two controls overlapping, no label past
  its control.
