### Highlights

- The desktop app's Home background now has 20 paintings (six new: three Wright of Derby, Caravaggio and two Rembrandt), and light mode draws them as ink on paper instead of a grey wall: each painting is tone-mapped on its own, so busy and night scenes cover about as much of the view as calm ones, and the dots thin out behind the panel.

### Details

- `web/src/features/chat/homepaint.ts` (new, out of `homebg.tsx`): a base/detail local tone map, then a per-painting curve fitted to a cover target (a power curve on dark, a knee on light so flat midtones stay bare paper); light dots are the painting's hue at one mid-dark ink value; a calm zone under the panel. Replaces the hand-set per-painting gammas and the coverage attenuation.
- The painting reroll crossfades by stepping opacity per frame (450ms, 120ms under reduced motion); a new click takes over the running fade. The Web Animations crossfade did not show in the app's WebView.
- `ui.home_art` accepts `0` to `19`; sources and licences of the new paintings in `apps/shell/src-tauri/resources/art/CREDITS` (Wikimedia Commons, PD-Art).
