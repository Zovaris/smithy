### New

- The models and services have their own marks: Pi, Qwen, DeepSeek, Anthropic, OpenAI, Gemini, Ollama and OpenRouter, on the Agents and Keys pages and wherever a session shows its agent.
- Appearance has a switch for faces that move, kept on each device.
- When nothing is wrong, Tools says how many calls failed and how many tools nobody used.

### Fixed

- Doctor showed a failed check as plain information and could say that everything was in place. Failures come first again.
- Doctor says the state of smithy in words, offers to copy only real commands, and waits when another window already runs the checks.
- An agent's page shows the right share of its limit and names the limit. It showed 0% or 1%.
- Settings names every value in words instead of its internal name, and sounds are only in Notifications.
- Skills says what each of smithy's skills does in one plain line; opening it shows the text agents read.
- Apps says that a key does not work and where to get one.
- On a phone, bots keep two equal columns, a bot's page keeps its buttons by the title, and settings keep small controls on their line.
- The form of a bot shows the whole of what it does, and names the model it runs on.

### Details

- Settings > Session kit chooses the skills smithy hands to every agent (`kit.skills`); the Skills page turns a skill off (`kit.skills_off`). Each setting has one switch.
- `tend.offered` is no longer shown in the web settings.
- In Channels, the alerts of Telegram, Slack and Discord stay folded until one is set.
