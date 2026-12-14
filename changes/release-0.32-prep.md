### Fixed

- `smithy uninstall` stops the daemon only when the recorded pid is still the smithy daemon; a pid reused by another program is left alone and the output says so.

### Details

- `uninstall` checks daemon identity with `daemon.IdentifiedAsSmithy` (the rule `smithy stop` uses), again at the signal; tests cover an unrelated live process and a smithy-named one. Container listener comment corrected (`daemon/server.go`).
