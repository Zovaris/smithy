### Fixed

- `smithy stop` ends the daemon at once, also while it waits on a slow GitHub or Linear. Before, it could take 5 seconds and end with "background loops still running".
- Notifications reach Safari and iPhone. Apple refused every one, because of who smithy said it was.
- A browser notification no longer repeats what the open page just told you, and makes no second sound.
- Desktop app: links open in your browser. Before, a click on one did nothing.
- Desktop app: images can be dropped into a chat.
- Desktop app: with no smithy running on the computer, the first screen says so, looks again when you ask, and can connect to another computer. Before, it said "not a URL" and connecting never worked.
- Desktop app: choosing another server from the menu bar no longer closes the window when this computer has no daemon.
- Desktop app: cmd with +, - and 0 changes the size of the page, and the window buttons sit in line with the bar.
- Desktop app: a click on a notification opens what it was about.
- Images waiting to be sent, and in the chat, keep their own width, so several fit in a row on a phone.
- A file let go outside the message box no longer replaces the page, and a file that cannot be added says so.
