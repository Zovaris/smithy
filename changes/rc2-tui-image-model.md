### Fixed

- Images pasted in the TUI are saved by the daemon (the same store the web uses), so the web and a remote server show them instead of "image not available".
- The TUI image preview fits the whole picture inside its popover, and kitty-protocol pictures are deleted when the popover closes, moves, or the terminal resizes; WezTerm now uses the kitty protocol (`SMITHY_IMAGES=iterm` or `kitty` forces one), and iTerm2 pictures clear the screen before the next draw so no fragments stay.
- Switching the default agent or model now applies to the next new session when `roles.main` is set: the pick becomes its primary (fallbacks kept), and the welcome panel, footer and composer chips show the same model.
