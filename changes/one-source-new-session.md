### Fixed

- New sessions have one default: `roles.main`'s primary. Picking an agent or model (ctrl+l, the
  model chip, `/agent`, `/model`, the settings) moves it and `session.agent`/`session.model` together,
  so the welcome note, the composer chip, `/v1/setup`, the web and the session that starts agree.
  A config where the two disagree (set before v0.31) is repaired once when the daemon starts, with
  the later pick winning, and the move is logged.
- Each agent remembers its last model (`session.models.<agent>`): switching back to an agent brings
  its model back, an agent never picked starts on its own default, and no model from one provider
  shows next to another agent. A session that names its own agent no longer changes the default;
  resumed sessions keep their own model.
