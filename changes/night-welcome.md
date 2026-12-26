### Highlights

- smithy asks what to call you, how to talk to you and what you work on, once and each one optional, and every agent and bot follows it.

### New

- Four ways of being talked to, each with a sample: short and direct, warm, explains the why, challenges me. Or say it in your own words.
- Say "call me Sam" or "be shorter" in any conversation, here or in Discord, Slack or Telegram, and it is saved for all of them.
- In a channel of several people each one has their own name and way of being talked to.
- Settings has a section You, to change it, to see what smithy knows of the people in your channels, and to delete it. A change applies from your next message.

### Fixed

- A long folder path no longer makes the Storage page scroll sideways on a phone.

### Details

- Settings `you.*` and `people`, in your own settings file only: a repo cannot set them, and `config_get`, read-only devices and the logs do not show them. `smithy config unset you` deletes yours.
- It goes in front of a message, not in the system prompt, and only when it is new, changed or 40 messages old, so prompt caching keeps working. Code sessions get it; children, workers and workflows do not.
- The new tool `person` saves only what the person wrote in that same message. A bot asks for a name one time at most.
