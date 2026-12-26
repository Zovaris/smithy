### New

- A bot comes back by itself: to merge when the checks end, to answer a review, or tomorrow at nine to see whether it worked. It goes on in the same conversation and posts nothing when there is nothing to tell.
- Routines can start when something happens: a pull request is opened, its checks fail, an issue gets a label, or Dependabot reports a vulnerability.
- A bot in auto mode turns its own routines on and tells you, up to five in a channel. In manual mode you still press the button.
- Bots ask each other. The answer comes back to the bot that asked, and you can read the conversation in the web app.
- The Bots page shows when a bot comes back, and cancels it.

### Details

- MCP tool `wake` (`set`, `cancel`, `list`), action `ask` of the tool `bot`, and `event` and `label` in the tool `routine`. New schedule event `pr_opened`.
- Limits: a wake is 15 minutes to 60 days away, five at a time, and six in a row without a person; a question goes through three bots, each side writes five messages at most, and a conversation asks eight an hour.
- `DELETE /v1/sessions/{id}/wakes/{wake}` cancels one.
