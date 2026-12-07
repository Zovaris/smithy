### New

- `/import [agent]` in the web and the TUI picks the session to continue: the newest ones of Claude Code, Codex and OpenCode, grouped, with title, folder and age; Tab (TUI) or the Start it on select (web) chooses the agent, and the imported session opens.

### Details

- Import picker (TK-181): the TUI's `/import` is `internal/tui/chat/importpick.go` (an overlay over `ImportableSessions` and `ImportSession`); the web's is the lazy chunk `features/import/importpick.tsx`, opened by `slash.ts` and so listed in the command palette like every command, which keeps the first load unchanged. The generated TS types gain `ImportableSession` and `ImportedSession`.
