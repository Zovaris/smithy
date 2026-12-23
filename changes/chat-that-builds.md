### Highlights

- **Talk with smithy in chat, and build with #smithy.** In a chat channel any message opens a thread and gets an answer. Write `#smithy` in the channel or in that thread and the conversation becomes a plan with its buttons.

### New

- The thread of an idea stays open: after the plan is approved, stopped or built, smithy answers there knowing the plan, the issues, the pull requests and what blocked a task. `#smithy` there plans a follow-up.
- A reply to a plan can be a question. It is answered in the thread, and the plan and its buttons stay.
- A blocked task has buttons in the thread: `Try again` and `Stop`, and `Allow and try again` when it needs packages the plan did not list.
- A chat session tells when its context passes 50% and 80%, when it was compacted, when a usage limit stops it and why a turn failed. Discord and Telegram show that smithy is writing.
- A message smithy leaves alone in a chat or ideas channel gets a hint, once a day.

### Details

- In a chat channel `#smithy` now always plans an idea; with `trigger: tag`, a mention or `smithy:` starts a conversation.
- A change that fails no longer counts toward the five changes of a plan.
- What a chat session is told is one file, `apps/cli/internal/surface/daemon/chat.md`; the channel's `prompt` adds to it.
