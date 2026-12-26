import { FORGE_VERBS } from "./api.gen";

/** verbOf is what a turn is said to be doing, from the session and when it began: another each turn,
 * the same one while it lasts. */
export function verbOf(id: string, start: string): string {
  let h = 0x811c9dc5;
  for (const c of id + "|" + start) h = Math.imul(h ^ c.charCodeAt(0), 0x01000193);
  h ^= h >>> 16;
  h = Math.imul(h, 0x45d9f3b);
  h ^= h >>> 16;
  return FORGE_VERBS[(h >>> 0) % FORGE_VERBS.length];
}
