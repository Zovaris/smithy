### Fixed

- Popovers, menus and the Inbox now follow the chosen theme and mode (a forced dark mode no longer shows them white, and unread rows use the theme's accent tint).
- Settings > Appearance theme cards are compact, even tiles instead of stretching to the full row height.
- The session side-panel toggle matches the other 32px header icon buttons; active is a stronger icon, not a filled box.

### Details

- Sephiro copies data-sephiro-theme onto portaled content, so the unscoped theme rules redeclared the light Temper tokens there; every theme rule is now scoped to :root and the portaled content inherits the root's palette. No Sephiro change is required (a portal that inherits instead of copying the attribute would be sturdier).
