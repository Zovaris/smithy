### Details

- CI (TK-194): a push to main compiles everything once (tests and race included, no runs), `go vet` is left to golangci-lint (it runs govet), and saves the Go cache pull requests restore; the platform build in `go` covers only Windows and macOS.
