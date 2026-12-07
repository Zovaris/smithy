### Fixes

- Board: the plan picker is a compact select beside the project scope (newest plan with open work first, the last pick remembered) instead of a full-width bar of truncated names; columns are flat lanes with a hairline head, quieter cards and a one-line note when empty. Task lists report `updated` in `GET /v1/tasks`.
- Plan and plan-file pages have a back button in the head and Esc to go up a level; the breadcrumb levels read as links.
- Loading skeletons mirror each page (Stats, Usage, Sessions, Board, Plans, a plan, Projects, a session): the real head and blocks at the loaded sizes, so nothing moves when the data lands.
- The side-panel toggle in the session header matches its neighbouring icon buttons: open is a slightly stronger icon, never a raised box.
- The header's changes chip opens only the Changes in a drawer from the right on wider windows; the bottom sheet with the whole side panel is for phones.
- Projects: one aligned grid per row (name, folder, sessions, last used, kind, pinned), nested repos indented on the tree guide, row actions always visible at low emphasis.
