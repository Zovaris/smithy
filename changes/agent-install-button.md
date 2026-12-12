### Highlights

- A missing agent CLI gets an Install button in the web and the TUI: it runs that CLI's install
  command after you confirm it, instead of only copying the command.

### Details

- The daemon runs only the catalog's install command for a named agent, never text from the
  request. Entries that only name a page (dsh) have no Install button; Copy stays.
- `POST /v1/setup/agents/install` runs the command with a 10-minute limit, one install at a time,
  and reports whether the daemon's PATH now finds the CLI.
- In the TUI, picking a missing agent shows its command; picking it again installs it.
