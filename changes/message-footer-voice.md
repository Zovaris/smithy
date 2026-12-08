### New

- Settings > Appearance > Read aloud: choose the voice an answer is read aloud in, from the voices
  this browser or the desktop app has (`ui.voice`); empty keeps the system default.

### Fixed

- Every harness's answer shows its output rate (tok/s) when it can be worked out. Claude Code,
  codex and OpenCode report output tokens and are timed by the model's own time (Claude's API
  time, codex's turn start to finish, OpenCode's steps), since their text often arrives whole.
  Harnesses that report no tokens (Antigravity, Cursor, pi, dsh, grok, ACP agents) show an
  estimate marked `~`: about four characters a token, timed from the prompt when the text came
  whole. A failed turn (its text is an error) shows no rate.
- The icons under an answer sit closer together, the first one in line with the answer's text.
