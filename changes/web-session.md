### New

- The browser stays signed in: close the tab or the browser and smithy opens again without a new link. Settings > Devices has Sign out, which works in every tab and stops that browser's notifications.

### Fixed

- A session that ended while the page was open now shows "Not signed in" and what to do, instead of a page that never connects.

### Details

- The token moves from `sessionStorage` to `localStorage` once the daemon has taken it; a refused one is forgotten. A link with a bad token no longer costs the browser its good one. Not a cookie: cookies ignore ports, so every program on 127.0.0.1 would get it (ADR 0022, amended). The daemon did not change.
