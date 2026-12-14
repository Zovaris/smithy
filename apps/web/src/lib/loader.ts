import { FORGE_VERBS } from "./api.gen";

// WEB_LOADERS is the web catalog: the TUI's minus Anvil Strike, which reads only as cells.
export const WEB_LOADERS = [
  "Heat Shimmer",
  "Spark Trail",
  "Cylon Forge",
  "Ember Wave",
  "Star Bloom",
  "Braille Orbit",
] as const;
export type WebLoader = (typeof WEB_LOADERS)[number];

// pickTurn is the loader and verb of one turn, from the session and the time the turn began:
// random across turns, the same on every render of one.
export function pickTurn(id: string, start: string): { loader: WebLoader; verb: string } {
  let h = 0x811c9dc5;
  for (const c of id + "|" + start) h = Math.imul(h ^ c.charCodeAt(0), 0x01000193);
  h ^= h >>> 16;
  h = Math.imul(h, 0x45d9f3b);
  h ^= h >>> 16;
  const n = h >>> 0;
  return {
    loader: WEB_LOADERS[n % WEB_LOADERS.length],
    verb: FORGE_VERBS[Math.floor(n / WEB_LOADERS.length) % FORGE_VERBS.length],
  };
}
