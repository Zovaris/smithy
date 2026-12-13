// A session view can hold two sessions side by side: the route's id is "<a>+<b>" (#/s/a%2Bb).
// These helpers are loaded only by lazy chunks (the panes, the palette).
import { go, route } from "./router";

// focus is the focused pane's index, kept by the panes for the palette.
export const focus = { i: 0 };

export const WIDE = "(min-width: 1100px)";

export const pair = (id: string): string[] => id.split("+").filter(Boolean).slice(0, 2);
export const join = (ids: string[]) => ids.join("+");

// other puts id in the pane that is not focused, or opens the second pane.
export function other(ids: string[], focus: number, id: string): string[] {
  if (!ids.length) return [id];
  if (ids.length < 2) return ids[0] === id ? ids : [ids[0], id];
  const n = [...ids];
  n[focus ? 0 : 1] = id;
  return n[0] === n[1] ? [id] : n;
}

// without closes pane i.
export const without = (ids: string[], i: number) => ids.filter((_, j) => j !== i);

export const show = (ids: string[]) => go({ name: "session", id: join(ids) });

// current is the pair on screen now.
export function current(hash = location.hash): string[] {
  const v = route(hash);
  return v.name === "session" ? pair(v.id) : [];
}

// dropped reads a session id from a sidebar link dragged in (its href ends in #/s/<id>).
export function dropped(uri: string): string {
  const v = route(uri.slice(uri.indexOf("#")));
  return uri.includes("#") && v.name === "session" ? (pair(v.id)[0] ?? "") : "";
}

// clampSize keeps a remembered divider position sane.
export function clampSize(v: string): number {
  const n = Number(v);
  return Number.isFinite(n) && n >= 20 && n <= 80 ? n : 50;
}
