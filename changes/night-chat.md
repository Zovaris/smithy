### Highlights

- A chat says what runs now, not the last thing that ended, and it keeps your place: nothing jumps while an answer grows or when it ends.

### New

- The working line names the command or file of the call that runs, in the web and in the terminal, and a step that runs or was stopped says so.
- Steps of Codex show in the chat, as those of the other agents do.
- Each chat opens where you left it. A button takes you to the newest message whenever there is something below.
- What you send while it works waits under the answer and says when it is read. If you stop, it comes back to the box.
- ↑ and ↓ in an empty box go through the messages you sent.

### Fixed

- A message sent while it works no longer takes the steps of the answer before it, and what the agent said between steps stays when the turn ends.
- Lists inside lists, numbers that go on after a break and narrow tables read as they were written.
- The composer travels from Home to a new chat without a blank page between them.
- On a phone a change shows its lines first; its files and commits open from one button. The side panel closes with Escape.
- A changed line that starts with `--` or `++` was missing from a change.
- Several questions answered at once show one per line, with your own words as you wrote them.
- A second tap on Send no longer stops the turn. A turn stopped before it answered says so.
- A picture you add shows whole. A message that is too long says what to do instead.
- A turn that fails gives its reason in plain words, once.

### Details

- A new event, `session_tool_start`, goes out when a call starts. Clients that do not know it ignore it, and a replay has only the starts without an end. OpenCode and agents over ACP report a call only when it ends.
