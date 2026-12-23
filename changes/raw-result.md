### Fixed

- A chat no longer posts Claude's internal result (JSON with tokens, costs and times) in place of its answer: recent Claude Code versions print its fields in another order, and smithy only knew the old one.
