### Fixed

- Settings > Appearance > Home > Visibility sticks: the value is also kept on this device, so a daemon that predates `ui.home_art_vis` (it rejected the key and listed no row, so the slider fell back to 60) no longer loses it, and a Home already on screen redraws as the slider moves. A failed save says so in a warning toast.
- Desktop app: switching Translucent window no longer closes or crashes the app. The window was destroyed from its own call and rebuilt under the same label before the old one was gone; the app now restarts to switch, so the material is set once at window creation. The window is built with macOS's private transparency API and the HUD material, so the sidebar, side panel and status bar show the desktop through while the work sheet stays solid.

### Details

- Toasts are Sephiro's island: one at a time, top-center under the title strip, morphing in place (a repeat counts, Undo rewrites it), with an icon for success, warning, error and sync. The app's own close-button size override is gone.
