### Details

- The TUI splash and welcome drop the pixel anvil for a text wordmark: "smithy" in half-block
  steel with one ember spark on the i, over the drifting field on a dark terminal. Under 60
  columns it is plain bold "smithy".
- `/chill` in the TUI and the web: while a turn runs, a calm full-screen forge, dark in either
  theme: drifting embers, a big clock, the status line low left (verb, elapsed, tokens, tok/s,
  sessions running), finished sessions as toasts top right (at most three, fading), the ask panel
  low on the screen and "Esc to leave". `↑` opens the composer. The web loads it as its own chunk.
- An ask or decision shown outside its own session (Home, another session, `/chill`, the lists)
  names that session (title, project, short id) and links to it; `ctrl+g` jumps there in the TUI.
- Asks take an optional markdown `preview` per option (code, diffs and images; 8 KB each) and a
  `topic`. The web panel shows the focused option's preview in a peek beside it; the TUI marks such
  options `◇ preview` and opens the preview above the card on hover or while the cursor rests there.
- Asks take `questions`: up to four steps, each with its own options, previews and free answer.
  You step through them, `esc` skips one, and the agent gets every answer at once.
- The web shows an ask or decision as a slim panel on the composer's top edge: the question, Skip
  (Esc), 32px option rows with a number badge and the description on the right, and "Other…",
  which turns the composer into the free answer. A single choice answers at once; 1-9, ↑↓, Enter
  and Esc work. An option's preview opens as a peek beside it. Answered questions stay as one
  "✓ question · answer" line.
- The TUI chat uses the full width less one column on each side.
- Web: the working line shows the live rate ("tempering · 38 tok/s", "~" when estimated from the text), a finished turn's meta line shows "N tok/s avg", and the Session block gets a Speed row ("38 tok/s last · 35 avg").
- /chill on the web goes full screen with F or the corner button, hides the pointer after 3 seconds at rest, and lists its keys bottom right; the TUI lists "↑ reply · esc leave".
