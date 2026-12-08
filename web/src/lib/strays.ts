import type { Dec } from "./store";

// strays are the open decisions no session asked (the command guard asks through the daemon with no session id): they belong to the Decisions page, never to a session's transcript.
export const strays = (l: Dec[]) => l.filter((d) => !d.session && d.answer == null);
