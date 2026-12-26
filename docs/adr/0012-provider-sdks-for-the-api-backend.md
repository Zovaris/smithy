# 0012 · Official provider SDKs for the API-key backend

- Status: accepted; amended 2026-12-11 (the SDKs run in the smithy-ai helper) and 2026-12-23 (our own clients for OpenAI and Gemini); superseded in part by [0020](0020-one-build.md) (one build): there is no `-tags harness` build any more
- Date: 2026-11-25

## Context and Problem Statement

v0.22 adds `smithy agent --backend api`: smithy's own agent loop on the user's API keys, behind
the same events as the agent CLIs. It must talk to Anthropic, OpenAI, Google Gemini and
OpenAI-compatible endpoints (OpenRouter, DeepSeek, Ollama, local servers) with streaming, prompt
caching and accurate usage. Hand-written HTTP clients for four wire formats would drift from the
APIs; the binary behind the skills must stay standard library only (ADR 0009).

## Decision Outcome

The harness build (`-tags harness`) may also depend on the official Go SDKs, latest release:
- `github.com/anthropics/anthropic-sdk-go` (Messages API, prompt caching via `cache_control`);
- `github.com/openai/openai-go/v3`: the Responses API for OpenAI, Chat Completions on a base URL
  for OpenAI-compatible endpoints (most of them, DeepSeek included, have no Responses API);
- `google.golang.org/genai` (Gemini API).

Only `apps/cli/internal/agent/apiloop/provider` imports them, and every file there carries `//go:build harness`.
The loop itself (`apps/cli/internal/agent/apiloop`: messages, tool calls, permissions, retries on 429/5xx with
backoff, pricing) is standard library and untagged, so it is tested in both builds; the skills
build's `smithy agent --backend api` says it needs the harness build (exit 2). SDK retries are
off so one retry policy applies to every provider. Keys come from `smithy auth` (the auth file
only), are handed to the SDK client in process and never go on argv, in env vars or in logs.

## Consequences

- Good: four providers and every OpenAI-compatible endpoint with little code; wire-format changes
  arrive as SDK updates.
- Bad: the harness build grows by the SDKs and their modules (genai brings gRPC protobuf types);
  `go.mod` lists them for both builds, so a test fails if the skills build links any of them.

## Amendment (2026-12-11): the SDKs run in the smithy-ai helper

The SDKs stay, but they no longer link into the smithy binary. `apps/cli/internal/agent/aihost` holds
the provider clients and only `apps/cli/cmd/smithy-ai` links it. smithy starts `smithy-ai` once per model call,
sends the call as JSON on stdin (the key too, never argv) and reads the reply as events (`aiwire`).
Measured on darwin/arm64: smithy goes from 69.1 MB to 40.2 MB and `--version` from 8.3 to 6.1 ms;
smithy-ai is 36.7 MB and ships beside it. Like smithy-md, it is found next to smithy (or `SMITHY_AI`)
and `smithy` refuses an API call when it is missing. Rejected: a Smithy-owned AI client, because
it would only re-implement what the SDKs already do.

## Amendment (2026-12-23): our own clients for OpenAI and Gemini

The maintainer reversed the rejection above for two of the three SDKs. smithy uses one streaming call
of each API, but `openai-go` and `genai` linked their whole surface, most of the helper's size.
`aihost` now calls the OpenAI Responses API, Chat Completions and Gemini's `streamGenerateContent`
with `net/http`, `encoding/json` and one reader for server-sent events (`client.go`, `sse.go`,
`openai.go`, `gemini.go`). `anthropic-sdk-go` stays.

Measured with the flags of `tools/scripts/release-build.sh` (Go 1.27.5), smithy-ai before and after:

| | raw | gzip |
|---|---|---|
| darwin/arm64 | 38.5 MB → 11.8 MB | 9.6 MB → 4.0 MB |
| linux/amd64 | 39.8 MB → 12.3 MB | 9.8 MB → 4.2 MB |

The helper starts in 4.7 ms instead of 7.9 ms (median, darwin/arm64). Of what is left, the Anthropic
SDK is 5.1 MB, the largest part.

- What the SDKs sent and reported for 440 calls is recorded in `aihost/testdata/golden`; our
  clients must match it. `golden_test.go` lists each deliberate difference with its reason. The main
  ones: a stream that ends early is an error, OpenAI error texts keep the provider's message (the loop
  needs it to compact a prompt that is too long), and a redirect to another host is refused, for
  Anthropic too.
- Cost: we maintain two providers' wire formats (three endpoints). A change to one of them no longer
  arrives as a dependency update: watch the providers' changelogs, and check a real call per provider
  before a release that touches `aihost`. A new input kind or option is ours to write.
