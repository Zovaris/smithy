### Highlights

- Smaller install: the helper that talks to model APIs takes 12 MB instead of 38 MB on disk (4 MB instead of 10 MB to download) and starts faster.

### Fixed

- API backend: a reply cut off by the provider is reported as an error instead of passing as complete.
- API backend: errors from OpenAI and compatible services show the provider's message, and a prompt that is too long is compacted there too.
- API backend: an API key is never sent along when a provider redirects to another host.

### Details

- `smithy-ai` calls OpenAI (Responses), OpenAI-compatible endpoints (Chat Completions) and Gemini with its own HTTP clients; `openai-go` and `genai` are gone, `anthropic-sdk-go` stays (ADR 0012). darwin/arm64: 38.5 → 11.8 MB, 9.6 → 4.0 MB compressed, start 7.9 → 4.7 ms.
- Requests and results are held to recordings of the SDKs (`aihost/testdata/golden`); `golden_test.go` lists every deliberate difference.
- The helper's User-Agent is `smithy-ai`, without the SDKs' telemetry headers.
- A tool whose schema is a JSON `null` no longer crashes the helper.
