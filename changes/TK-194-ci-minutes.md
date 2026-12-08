### Details

- CI (TK-194): `check` is three jobs (`go`, `web`, and `windows-launcher` into main) instead of twelve; a push to main runs nothing and a push to release/* only refreshes the Go cache; the release job checks that its commit passed `check` instead of testing again; the demo runs by hand.
