### New

- A Transparency slider under Settings > Appearance > Translucent window sets how solid the sidebar's tint is (`ui.transparency_level`, 40 to 95, default 75).
- Settings opens on the last section you viewed, and its side list has an icon per section.
- Sessions under a project in the sidebar hang off a tree guide line, and folding a project animates.

### Fixed

- Switching the desktop app's translucent window no longer closes the app: the effect now turns on and off live, without a restart.
- The toast island follows the theme (no white island in dark mode), and routine settings saves no longer show a toast; only errors and actions do.
- Status bar items no longer draw a hover pill that spills over the bar; hover brightens their text and the focus ring stays inside the bar.
- Settings > Workflow, Advanced and other long pages group their rows, keep rarely changed ones behind Show advanced, and show on/off settings (No CI, the tailnet node) as switches.
- Agents, Harnesses and API keys use the same flat rows as every other settings page.
- The loading state is a thin line under the page head, or a small spinner row inside a section, instead of a blinking square.
- Home paintings are retuned so busy or dark ones no longer crowd the Home panel, and the reroll button sits before the credit so it stays still.
- The Decisions page has more room between items and slightly larger text.

### Details

- The 0.30.0-r2 "crash" left no report in DiagnosticReports: `set_glass` called `request_restart`, Tauri relaunched with `open -n -g` while the old process still held tauri-plugin-single-instance's lock, so the new instance handed over to the dying one and quit. The window is now always built transparent where the choice exists and `set_glass` applies or clears the vibrancy on the main thread (`glass::clear`).
- The default tint is 75%, not ~65%: below 75 the glass contrast test (white or black desktop behind) drops under 4.5:1; lower values stay a user choice.
- The Settings sidebar's "Agent" section reads "Sessions"; `ci.none`, `git.worktree_auto_remove` and `remote.tailnet_ephemeral` are typed booleans and `remote.tailnet` is on/off.
