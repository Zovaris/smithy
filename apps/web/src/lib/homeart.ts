// The Home background: ui.home_art (desktop app) is random, off or a painting 0..19;
// ui.home_art_vis is 0..100, for the painting and for the generated field shown where there is
// none. The paintings ship in the shell's bundle resources, never the web build.
export const ART_COUNT = 20;
export const VIS_DEFAULT = 60;

export type HomeArt = { mode: "random" | "fixed" | "off"; n: number; vis: number };
type Rows = { settings?: { key: string; value: string }[] } | null;

// The visibility is also kept on this device, so a daemon that predates ui.home_art_vis (it
// rejects the key and lists no row) still gets the user's choice; the daemon's row wins.
export const VIS_LOCAL = "smithy.home_art_vis";
export const HOME_VIS_EVENT = "smithy:home-vis";
type Store = Pick<Storage, "getItem">;
const visOk = (x: string) => x.trim() !== "" && Number.isInteger(Number(x)) && Number(x) >= 0 && Number(x) <= 100;
const store = (): Store | null => {
  try {
    return globalThis.localStorage ?? null;
  } catch {
    return null;
  }
};

export function homeArtOf(s: Rows, local: Store | null = store()): HomeArt {
  const get = (k: string) => s?.settings?.find((r) => r.key === k)?.value ?? "";
  const a = get("ui.home_art").trim().toLowerCase();
  const row = s?.settings?.find((r) => r.key === "ui.home_art_vis")?.value;
  const kept = local?.getItem(VIS_LOCAL) ?? "";
  const vis = row !== undefined && visOk(row) ? Number(row) : visOk(kept) ? Number(kept) : VIS_DEFAULT;
  const n = Number(a);
  if (a === "off") return { mode: "off", n: 0, vis };
  if (a !== "" && Number.isInteger(n) && n >= 0 && n < ART_COUNT) return { mode: "fixed", n, vis };
  return { mode: "random", n: 0, vis };
}

// The value ui.home_art stores for a mode (fixed keeps its painting number).
export const homeArtValue = (a: Pick<HomeArt, "mode" | "n">): string => (a.mode === "fixed" ? String(a.n) : a.mode);

// pickArt draws a painting uniformly from the others than last (r in [0,1)), so a launch never
// shows the previous launch's painting again.
export function pickArt(last: number, r: number): number {
  const valid = Number.isInteger(last) && last >= 0 && last < ART_COUNT;
  const n = Math.min(Math.floor(r * (valid ? ART_COUNT - 1 : ART_COUNT)), (valid ? ART_COUNT - 1 : ART_COUNT) - 1);
  return valid && n >= last ? n + 1 : n;
}

// artBytes is the home_art reply as bytes, whichever shape the shell's channel gave it.
export const artBytes = (v: unknown): Uint8Array<ArrayBuffer> => new Uint8Array(v as ArrayBuffer | number[]);

// The desktop shell sets __SMITHY_SHELL__ before the page runs; a browser never has it.
export const isDesktop = (w: object): boolean => !!(w as { __SMITHY_SHELL__?: unknown }).__SMITHY_SHELL__;

// The paintings by number, as the shell's resources/art/CREDITS lists them (homeart.test.ts keeps
// the two in step): who painted it, its title and its year.
export const ART: readonly (readonly [artist: string, title: string, year: string])[] = [
  ["Joseph Wright of Derby", "An Iron Forge", "1772"],
  ["Diego Velázquez", "Apollo in the Forge of Vulcan", "1630"],
  ["Adolph Menzel", "The Iron Rolling Mill", "1872-1875"],
  ["Joseph Wright of Derby", "The Blacksmith's Shop", "1771"],
  ["Joseph Wright of Derby", "An Iron Forge Viewed from Without", "1773"],
  ["Ignace-François Bonhommé", "Les Gueules noires", "1862"],
  ["Peter Paul Rubens", "Vulcan Forging Jupiter's Thunderbolts", "c. 1636-1638"],
  ["J. M. W. Turner", "The Burning of the Houses of Lords and Commons", "1834"],
  ["J. M. W. Turner", "Rain, Steam and Speed", "1844"],
  ["Théodore Géricault", "The Raft of the Medusa", "1818-1819"],
  ["Théodore Géricault", "An Officer of the Chasseurs Commanding a Charge", "1812"],
  ["John Martin", "The Great Day of His Wrath", "1851-1853"],
  ["Eugène Delacroix", "Liberty Leading the People", "1830"],
  ["Joseph Wright of Derby", "Vesuvius in Eruption", "c. 1776-1780"],
  ["Joseph Wright of Derby", "A Philosopher Lecturing on the Orrery", "c. 1766"],
  ["Joseph Wright of Derby", "An Experiment on a Bird in the Air Pump", "1768"],
  ["Joseph Wright of Derby", "The Alchemist Discovering Phosphorus", "1771"],
  ["Caravaggio", "The Calling of Saint Matthew", "1599-1600"],
  ["Rembrandt van Rijn", "The Night Watch", "1642"],
  ["Rembrandt van Rijn", "The Anatomy Lesson of Dr Nicolaes Tulp", "1632"],
];

// artCredit is a painting's line on Home: artist, title and year ("" for no such painting).
export const artCredit = (n: number): string => ART[n]?.filter(Boolean).join(", ") ?? "";

// The painting each painting number is in a list of them: the painter's short name, then the title.
const SHORT: Record<string, string> = {
  "Joseph Wright of Derby": "Wright of Derby",
  "Rembrandt van Rijn": "Rembrandt",
};
export const ART_TITLES = ART.map(
  ([artist, title]) => (SHORT[artist] ?? (artist === "John Martin" ? artist : artist.split(" ").pop())) + ", " + title,
);

// homeArtFrom reads one list's value ("random", "off" or a painting's number) as ui.home_art.
export const homeArtFrom = (v: string, vis: number): HomeArt =>
  v === "off" || v === "random" ? { mode: v, n: 0, vis } : { mode: "fixed", n: Number(v), vis };

// keepVis remembers v on this device and tells a Home already on screen to redraw.
export function keepVis(v: number) {
  try {
    localStorage.setItem(VIS_LOCAL, String(v));
  } catch {
    /* the daemon's copy still holds */
  }
  globalThis.dispatchEvent?.(new CustomEvent(HOME_VIS_EVENT, { detail: v }));
}
