### Fixed

- After a restart, a question nobody waits for any more is closed and says why, so Decisions and Sessions agree on what needs you.
- A question that still works after a restart (merge this, use this model, turn on this routine, create this bot) leaves its session under **Needs you** until you answer.
- Storage, Channels, Devices, Servers and Doctor say what could not be read, why, and let you try again.
- On a phone: settings fields no longer zoom the page, small links are easier to tap, and a row does not stay lit after a tap.
- The tables of Usage and Stats scroll with the keyboard, and a screen reader hears which agent and model a new bot has.

### Details

- As the daemon starts it answers open `perm:` and `workflow:` questions, and the `ask:` and `guard:` ones of a session whose turn was cut, with "closed: smithy restarted, so nobody waits for this answer", by `smithy`. Before, a `perm:` question without a "deny" option stayed open, also when its wait ran out.
