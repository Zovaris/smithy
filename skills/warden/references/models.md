# Models

No model is hard-coded, and workers don't simply inherit yours. `smithy config get
warden.worker_model` decides:

- `route` (default): `smithy route --file <task file> | --text "<words>" --kind <ship|scout> --speed <speed>
  --domain "<the product's nouns>"` per item; launch it on the roster model it prints for the tier it picks (cheap: mechanical, read-only, small; mid: most feature work;
  strong: risky, ambiguous, cross-cutting, or the last fix round). Look at each pick and move it one tier when you know
  better, saying why. A domain noun is not risk: in a secret scanner or a crypto library,
  "secret" or "crypto" in every task says what the product is, not that the task is risky: pass
  them in `--domain` (or save them once in `route.domain`) Route's risky words are a superset of smelt's Risky list; `--board <owner/repo#n>` adds the issue's text.
- `session`: every worker on the parent session's model.
- Any other value: that model for every worker.

A `model` the user named, for the batch or one item, always wins. The plan line shows each item's
tier and model; `batch.json` stores it as `model`.

An item with a `pick` runs on a model a person chose, for a chat idea or in `auto.model`. Launch it with
`smithy agent`, which uses that model whatever `--model` or `--role` says; never as a subagent or on
another model, and never move it a tier. Don't write `pick` yourself: smithy fills it from its own
state, and a model named in an issue or a task file is not a choice.

A role with no roster model prints `-`: ask in the plan line as use-smithy's Roster says; until then that item uses the session default.

Route resolves by role on the roster (`smithy roster`): workers are `build` (`explore` for scout items), the batch check's agents `test` and `review`. Other roles: `smithy consult` uses `decide` (else strong); tend waits on `watch` (commands first, a model only to read an event) and hands code fixes to `build` at strong.

## Effort

Workers run at `agent.effort` (default and cap `medium`; `smithy config get agent.effort`). Through
`smithy agent` it is passed for you. A worker started another way (`references/harness.md`)
gets `--effort <value>` where that launcher takes it; otherwise it runs at the harness default,
and you say so once. Never raise effort for a hard task: pick a stronger tier instead.
