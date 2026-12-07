### Fixed

- Web: page switches fade the new page in over 120ms with no travel and no gap (was a 240ms fade-out, pause and rise); showing the sidebar or side panel slides it 12px and fades it (transform and opacity only) instead of animating the grid track, which re-laid out the whole column every frame, and hiding is instant; sending from Home docks the composer on the drawer curve while the painting only fades; the in-app reduce motion setting now also skips the view transition's frozen frame.
