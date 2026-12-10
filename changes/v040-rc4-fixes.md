### Fixed

- Every session model change leaves a line in the chat (`model: old → new for the next turns`), so no switch is silent, whichever client made it.
- opencode's "Model unavailable" turn error now says why (`opencode run --standalone` checks its own catalog, which can miss a model `opencode models` lists) and what to do: retry, or `/model` to pick another.
- The TUI sessions list (ctrl+n/p) sorts by last activity, most recent first; a just-created session is at the top, and a child follows its parent.
- The splash anvil follows the brand mark's outline: the horn's slope steps by quarter blocks, the billet settles in solid ember and holds for the last third of the animation, and the name is plain bold `smithy`.
- A client reports itself connected to the live channel only after the daemon confirms the subscription, so a notice published in between is no longer lost.
