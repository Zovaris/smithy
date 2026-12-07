### New

- Every page that reads data shows one quiet loader (a small blinking square, after 300ms so a fast load shows nothing) instead of page skeletons.
- The sidebar keeps Decisions, Sessions, Stats and Projects as rows; Board, Plans and the other pages are under More, each with its Alt+Shift key.
- The sidebar and the side panel open and close over 180ms (instant under reduced motion), and both resize by dragging their inner edge (sidebar 200 to 360px, side panel 280 to 520px; double-click or Enter resets, the arrow keys move it, the width is kept per browser, dragging the sidebar past its minimum hides it).

### Fixed

- Plan limits always show in the status bar: the fullest 5-hour window of any agent (Claude, Codex or a usage script), whatever agent is in front; a click lists every agent's windows with their resets, or "No limit data". A daemon without the limits route still shows Claude's own session reports.
- A plan page's "Plans" in the head links back to the list, and Esc goes back.
