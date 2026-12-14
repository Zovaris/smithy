### Highlights

- A conversation nobody wrote in for 30 minutes is compacted on its own, as `/compact` would;
  `session.idle_compact` sets the wait (`15m`, `40`) or turns it `off`.

### Details

- The wait restarts after every message, turn or compaction. A running turn, a question waiting on
  you, or a conversation already compacted with nothing new since is never compacted.
