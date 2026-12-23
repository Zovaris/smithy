### Fixed

- `smithy config set` keeps long ids exact: a Discord channel or user id no longer has its last digits changed.

### Details

- `config.set` stores a number of 2^53 or more as text, since JSON numbers are read as float64. An id saved before this must be set again.
- `docs/settings.md` gave `fix` as the default of `tend.daemon`; it is `off`.
