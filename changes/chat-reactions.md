### Highlights

- smithy marks each chat message with a reaction, so you know which one it is answering: ⏳ waiting, 🔨 being worked on, ✅ answered, ❌ failed. Telegram only lets bots use some emoji, so there they are 👀, ✍, 👍 and 👎. No model is involved.
- Ask for something in a chat and smithy builds it there, on a branch with a pull request, instead of telling you to write `#smithy`.

### Fixed

- Two messages in a row got their answers glued into one. Each message now gets its own.
- Answers keep their Markdown (bold, headings, code) in Discord, Slack and Telegram; the marks were shown as plain characters. A link shows its address.

### Details

- Reactions need the permission Add Reactions in Discord (new in the invite link) and the scope `reactions:write` in Slack. Without them everything else works, and the daemon log says so once.
