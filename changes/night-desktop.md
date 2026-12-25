### Fixed

- `smithy stop` ends the daemon at once, also while it waits on a slow GitHub or Linear. Before, it could take 5 seconds and end with "background loops still running".
