### Highlights

- Faster to open long chats, a smaller binary and a quicker `smithy doctor`.

### Details

- Release builds add `ts_omit_*` tags for tailscale features the tailnet node does not use; the tags
  now live in `tools/scripts/release-tags.txt`, read by the release script and CI (ADR 0020
  amended). With the change below, the darwin/arm64 binary goes from 73.8 MB to 70.4 MB.
- The OpenAI and OpenRouter providers build only the Chat Completions or Responses service, not
  the full `openai.NewClient`, which linked every OpenAI service.
- `smithy-md --batch` renders across the CPUs, one glamour renderer per worker: opening a
  500-reply chat takes 47 ms instead of 120 ms (`BenchmarkChatMarkdown/open500`).
- `smithy doctor` starts `gh auth status` (a GitHub round trip) in the background while the
  local checks run.
- Tests: the chat tasks and stats panels and markdown settle use the `tick` hook, so no 2 s
  command wait (chat package 16 s to 6 s); `wait` shortens its first-poll retry delay; the new
  `testkit.Exe` writes each fake gh/git/agent script once, content-addressed, and hard-links it,
  since macOS scans every new executable on its first run (warden package 20 s to 5 s). The
  `/chill` status test no longer fails when the random verb is "stoking".
