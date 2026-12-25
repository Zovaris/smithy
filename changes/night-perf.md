### New

- A long history opens about three times faster, and far faster from a phone away from home: what travels is about a tenth of what it was.

### Fixed

- The app uses less battery while bots work: faces, forge and dots move together at 30 frames a second instead of at the rate of the screen, and a page you do not see stops asking for numbers.
- "Reduce motion" in Settings now stills everything, as the system's own setting does.
- On a phone the page no longer moves down when the row of bots appears.
- The Board says why a read failed.

### Details

- The web app asks the live channel for the short form of its history (`compact`): the parts of a streamed answer joined, and what a later event replaces left out. A long one no longer drops the connection.
- Answers and live messages over 1 KB are compressed for a client on another machine; on the same machine nothing changes.
- The daemon starts faster on a large store and holds about half the memory after pages load it.
- The web app's offline copy drops the files of an old version.
