### Highlights

- Auto-compaction threshold is now a choice of 50, 60, 70, 80 or 90% of the context window
  (`session.auto_compact_percent`, a selector in the TUI and web settings; default 90%). Other
  values are refused with an error.
- With auto-compaction off, a fixed safety net still compacts at 95% of the window, so a turn never
  runs into the model's hard limit.

### Details

- The window is the model's, or the context limit (`context.limit`) when one caps it. A context
  limit no longer turns auto-compaction on by itself; the 95% safety net covers it.
- CLI sessions, API sessions and the `smithy agent` API helper all follow the same rule (the
  percent when auto-compaction is on, 95% when off); API runs used a fixed 80% of the cap before.
