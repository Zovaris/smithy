// The Home background: ui.home_art (desktop app) is random, off or a painting 0..13;
// ui.home_art_vis is 0..100, for the painting and for the generated field shown where there is
// none. The paintings ship in the shell's bundle resources, never the web build.
export const ART_COUNT = 14;
export const VIS_DEFAULT = 60;

export type HomeArt = { mode: "random" | "fixed" | "off"; n: number; vis: number };
type Rows = { settings?: { key: string; value: string }[] } | null;

export function homeArtOf(s: Rows): HomeArt {
  const get = (k: string) => s?.settings?.find((r) => r.key === k)?.value ?? "";
  const a = get("ui.home_art").trim().toLowerCase();
  const v = Number(get("ui.home_art_vis"));
  const vis = get("ui.home_art_vis") !== "" && Number.isInteger(v) && v >= 0 && v <= 100 ? v : VIS_DEFAULT;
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

// The painting each painting number is, for the Fixed choice.
export const ART_TITLES = [
  "Wright of Derby, An Iron Forge",
  "Velázquez, Apollo in the Forge of Vulcan",
  "Menzel, The Iron Rolling Mill",
  "Wright of Derby, The Blacksmith's Shop",
  "Wright of Derby, An Iron Forge Viewed from Without",
  "Bonhommé, Les Gueules noires",
  "Rubens, Vulcan Forging Jupiter's Thunderbolts",
  "Turner, The Burning of the Houses of Lords and Commons",
  "Turner, Rain, Steam and Speed",
  "Géricault, The Raft of the Medusa",
  "Géricault, An Officer of the Chasseurs Commanding a Charge",
  "John Martin, The Great Day of His Wrath",
  "Delacroix, Liberty Leading the People",
  "Wright of Derby, Vesuvius in Eruption",
];
