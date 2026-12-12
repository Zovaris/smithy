### Highlights

- Smaller and faster start: `smithy` no longer carries the model SDKs; they run in a helper, `smithy-ai`, that starts only for a model call (the binary goes from 69 MB to 40 MB, `--version` from 8.3 to 6.1 ms).

### Details

- `aiwire` is the protocol (one JSON call on stdin, events on stdout); `aihost` holds the SDK clients and is linked only by `cmd/smithy-ai`; `apiloop/provider.New` runs the helper (found beside smithy, `SMITHY_AI`, or PATH). ADR 0012 amended.
- Releases, `install.sh` and the checkout launcher build and install `smithy-ai` beside `smithy`.
