### New

- The web app's Automations, Memory, Bench, Stats, Usage and Agents pages are rebuilt in the new look. A forgotten or rejected memory can be restored.

### Details

- `POST /v1/memory/{id}/restore` and `/unreject` undo a forget and a reject.
- `GET /v1/agents/{id}/version` is what an agent CLI answers to `--version`; the Agents page shows it.
