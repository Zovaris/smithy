# API backend and benchmark

## API backend

`smithy agent --backend api --model <provider>/<model>` runs smithy's own agent loop on your own
API key instead of driving a CLI. For `smithy auto serve`, set `auto.agent` to
`api:<provider>/<model>`.

```
smithy auth set anthropic < keyfile
smithy agent --backend api --model anthropic/<model> prompt.md
smithy config set auto.agent api:openai/<model>
```

| Provider | Key (`smithy auth set <name>`) |
|---|---|
| `anthropic` | `anthropic` |
| `openai` | `openai` |
| `gemini` | `gemini` |
| `openrouter` | `openrouter` |
| `deepseek` | `deepseek` |
| `ollama` | none (local, `localhost:11434`) |
| any custom provider | `provider-<name>` |

These are presets: each is a base URL and a protocol (Anthropic Messages, OpenAI Responses,
Gemini, or OpenAI Chat Completions for the rest), run through Anthropic's official SDK or smithy's own HTTP clients. A
service not on the list is the same thing with your own URL and protocol: see
[custom providers](roster.md#custom-providers).

- Keys are read from `~/.smithy/auth.json`, encrypted at rest with `~/.smithy/auth.key` next to
  it. Any process running as you can read both unless the optional OS sandbox is on.
- The loop has read, write, edit, shell, glob, grep and fetch tools; every call goes through the
  `--profile auto` rules. Shell calls also go through the dangerous-command guard, and fetch
  goes through the fetch guard (open, HTTPS only, except `guard.fetch_block` domains; see
  [Security](autonomous.md#security)). `--readonly` runs cannot change files.
- Long runs stay inside the context window. The loop has a `forget_results` tool that drops old tool
  results by range (they are restored if the provider rejects the shorter history), compacts the
  history into a summary near the context window and when the provider reports an overflow, and has a
  wall-clock cap beside the turn cap (a run that hits it stops with "time limit reached").
- Costs come from OpenRouter's public price list, cached at `~/.smithy/cache/model-prices.json`
  and refreshed daily (the last good copy is kept when offline). A model not on the list has no
  cost, never a guess.
- `auto.sandbox` is off by default; with `native`, the loop's shell runs inside the OS sandbox.
- Code mode (`agent.code_mode`, off by default) adds `run_code`: one JavaScript program that
  calls the loop's tools, each still permission-checked (QuickJS in WebAssembly, 64 MB, 30 s, no
  files or network). A program that stops says in which line, what already ran and how the failed call goes. Turn it
  on only if `smithy bench` shows it helps.

## Benchmark

`smithy bench` runs smithy's own task set: small Go repos whose tests decide pass or fail. Each
task runs in a fresh git repo in a temp dir, through `smithy agent --profile auto`.

```
smithy bench run --agent claude          # or api:<provider>/<model>
smithy bench list                        # the tasks
smithy bench runs                        # saved runs
smithy bench compare latest~1 latest     # pass rate, time, tokens, cost, regressions
```

Runs are saved in `~/.smithy/bench/`; the web UI's Bench screen shows the same comparison. Every
flag: `smithy help bench`.
