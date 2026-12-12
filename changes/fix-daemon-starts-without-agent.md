### Highlights

- Smithy starts on a machine with no agent CLI installed. Before, the daemon exited at once and
  bare `smithy` said only that it "exited before it listened".

### Details

- The daemon no longer needs an agent CLI to start: chat, the API and the desktop app run without
  one. The autonomous loop (`smithy auto`) waits for an agent, shows `no agent` in its state, logs
  that once, and picks up an agent installed later without a restart. `smithy auto serve --once`
  still fails without one, since it has no loop to wait in.
- When the background daemon exits before it listens, the error now carries the daemon log's last
  line, not only the log's path.
