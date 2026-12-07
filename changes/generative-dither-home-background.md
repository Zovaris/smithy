### Highlights

- The new-session screen is no longer an empty flat area in a browser, or in the desktop app with the Home background off: a quiet pattern of contour lines in fine dots, tinted by the theme, sits behind the panel. It is drawn on the spot (no image, nothing added to the first load) and the Home background's Visibility sets how strongly it shows.

### Details

- `web/src/features/chat/homefield.tsx`: contour bands of a three-octave value noise through the 4x4 Bayer matrix the paintings use (2.5px cell, 2px dot), ink dots with accent crests, thinning to nothing in the middle; seeded per page load, redrawn on resize and on a mode or theme change. A lazy chunk fetched on idle on Home; `homebg` calls it when `ui.home_art` is `off`. `ui.home_art_vis` scales density and alpha; the Visibility slider is no longer disabled when the background is off (a browser reads the same setting).
