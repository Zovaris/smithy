### New

- Settings has a Safety page: what agents may do, which commands and sites need your answer, and the sandbox for unattended work, before spread over three pages.

### Fixed

- Settings are easier to find your way in: what most people change comes first, titles and help say what a choice does, and parts you do not use (Linear, the decision model, webhooks, remote access) wait as one line with Set up.
- Numbers show their unit and stay inside their limits, so + and - no longer end in an error.
- "Notify about" lists merged pull requests and failed checks. They were always sent, could not be turned off, and went silent when you removed any other alert.
- Test command is gone from the settings screens: it was saved where nothing reads it. Set it per repo with `smithy config set --repo stack.test`.
- In a narrow terminal, `/config` always shows the tab you are on.

### Details

- `smithy config set stack.*` without `--repo` is refused and says why. The default of `notify.kinds` now also names `pr_merged` and `ci_red`, which the daemon already sent. `usage.interval` and `usage.timeout` are checked as numbers.
- `GET /v1/settings` rows carry `min`, `max` and `zero`. The `Servers` group is gone: `kit.mcp` is under Agent, and there are two new groups, Safety and Access. Old links to Settings pages still work.
- The three "alerts" boxes for Telegram, Slack and Discord show only to who has something set in them; Channels does the same and more.
