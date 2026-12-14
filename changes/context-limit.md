### Highlights

- Context limit: cap the context window for all models (`context.limit`), per provider
  (`context.limit_providers`) or per model (`context.limit_models`); the narrowest one set wins.
  The web settings pick it from steps of 100k, the model default or a custom value.

### Details

- The cap sets the window shown as context usage (`/context` names the level that set it), the
  auto-compaction threshold (a cap compacts even with `session.auto_compact` off), the earlier
  conversation a CLI turn carries, and when API sessions compact their own messages. A cap above a
  model's window changes nothing.
- codex receives it as `-c model_context_window=<n>`; claude has no documented option, so the cap
  applies to Smithy's own display and compaction there.
