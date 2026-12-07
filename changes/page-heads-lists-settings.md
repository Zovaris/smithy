### New

- Every page has one head: an 18px title with no hairline under it, one quiet line, and at most one
  primary action, always last and the same 32px size (New session, New automation, Add folder).
  Stats views, Automations tabs and Board task lists sit on a 32px tab row right under the title
  instead of in the top strip.
- Sessions lists each session as a 52px two-line row: a status square, the title, then its status
  word, project and agent, with its age on the right. Failed sessions carry a faint red tint.
- Tables share one dense style: flat, 32px rows, a 12px header over a hairline, hairlines between
  rows only, numbers in tabular mono, a hover tint.

### Details

- Every page, Settings included, is one centred column of `--page-max` (1200px) and the head lines up with it; only the conversation keeps its own reading width. A live check at 1920px fails if any page's column or title edge differs.
- Settings: the stray section button above a section is gone, every section (Servers too) spans the page column with help text capped at 70ch, and in the side list the group labels are small muted 28px labels
  that no longer read as options.
- Settings > Harnesses shows each harness's state as a status square and word instead of pills;
  the Plans list uses the Sessions list's 52px rows, a header hairline and plain ages.
