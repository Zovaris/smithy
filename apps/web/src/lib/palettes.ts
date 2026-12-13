import type { ThemeName } from "./theme";

export type Swatch = { bg: string; card: string; text: string; muted: string; accent: string };

// swatch reads a theme stylesheet's colors for one mode: the rule scoped to [data-mode="dark"]
// for dark, else the first rule, light. The Appearance tiles draw them as a mini preview.
export function swatch(css: string, dark: boolean): Swatch | null {
  const rules = [...css.matchAll(/([^{}]+)\{([^{}]*--t-bg[^{}]*)\}/g)];
  const r = dark ? rules.find((m) => m[1].includes('[data-mode="dark"]')) : rules[0];
  if (!r) return null;
  const v = (k: string) => r[2].match(new RegExp(`--t-${k}:\\s*([^;]+);`))?.[1].trim() ?? "";
  return { bg: v("bg"), card: v("card") || v("bg"), text: v("text"), muted: v("text-3"), accent: v("ember") };
}

const raw = import.meta.glob<string>("../theme/accents/*.css", { query: "?raw", import: "default" });

// swatches are every theme's preview colors for the mode on screen, steel from temper.css.
export async function swatches(dark: boolean): Promise<Partial<Record<ThemeName, Swatch>>> {
  const out: Partial<Record<ThemeName, Swatch>> = {};
  const steel = (await import("../theme/temper.css?raw")).default;
  out.steel = swatch(steel, dark) ?? undefined;
  for (const [p, load] of Object.entries(raw))
    out[p.replace(/^.*\/|\.css$/g, "") as ThemeName] = swatch(await load(), dark) ?? undefined;
  return out;
}
