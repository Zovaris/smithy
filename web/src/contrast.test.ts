import { describe, expect, it } from "vitest";

// Every web theme, light and dark: text tiers clear 4.5:1 and the accent and signals 3:1 (WCAG
// 1.4.3 and 1.4.11) on each surface tier. Read as text: Vitest blanks CSS imports.
const fs = "node:fs";
const { readFileSync, readdirSync } = (await import(fs)) as { readFileSync: (u: URL, e: "utf8") => string; readdirSync: (u: URL) => string[] };
const css = readFileSync(new URL("./theme/temper.css", import.meta.url), "utf8");
const accents = readdirSync(new URL("./theme/accents/", import.meta.url)).sort().map((f) => readFileSync(new URL("./theme/accents/" + f, import.meta.url), "utf8")).join("\n");

type RGB = [number, number, number];
const hex = (h: string): RGB => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16)) as RGB;
const lum = (c: RGB) => {
  const [r, g, b] = c.map((v) => (v /= 255) <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
const ratio = (a: RGB, b: RGB) => {
  const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p);
  return (x + 0.05) / (y + 0.05);
};

function vars(block: string, base: Record<string, string> = {}): Record<string, string> {
  const v = { ...base };
  for (const m of block.matchAll(/(--t-[a-z0-9-]+):\s*([^;]+);/g)) v[m[1]] = m[2].trim();
  return v;
}
// color resolves a hex or a color-mix(in srgb, #a N%, #b) of two hexes.
function color(v: string): RGB {
  const m = /color-mix\(in srgb, (#[0-9a-f]{6}) (\d+)%, (#[0-9a-f]{6})\)/.exec(v);
  if (!m) return hex(v);
  const a = hex(m[1]), b = hex(m[3]), p = Number(m[2]) / 100;
  return a.map((x, i) => Math.round(x * p + b[i] * (1 - p))) as RGB;
}

const light = vars(css.slice(0, css.indexOf("@media")));
const dark = vars(/\[data-mode="dark"\] \{([^}]*)\}/.exec(css)![1], light);
const themes: [string, Record<string, string>][] = [["steel light", light], ["steel dark", dark]];
for (const m of accents.matchAll(/\[data-accent="(\w+)"\](\[data-mode="dark"\])? \{([^}]*)\}/g))
  themes.push([`${m[1]} ${m[2] ? "dark" : "light"}`, vars(m[3], m[2] ? dark : light)]);

const SURFACES = ["--t-bg", "--t-side", "--t-card", "--t-raised"];
const TEXT = ["--t-text", "--t-text-2", "--t-text-3"];
const UI = ["--t-ember", "--t-ok", "--t-wait", "--t-fail"];

describe("theme contrast", () => {
  it("reads every theme in light and dark", () => {
    expect(themes.length).toBe(14);
  });
  it.each(themes)("%s clears 4.5:1 for text and 3:1 for the accent and signals", (_, v) => {
    const low: string[] = [];
    for (const s of SURFACES)
      for (const [fg, min] of [...TEXT.map((t) => [t, 4.5] as const), ...UI.map((t) => [t, 3] as const)]) {
        const r = ratio(color(v[fg]), color(v[s]));
        if (r < min) low.push(`${fg} on ${s} ${r.toFixed(2)}`);
      }
    expect(low).toEqual([]);
  });
  // A filled primary button's label reads at 4.5:1 on it.
  it.each(themes)("%s primary button label clears 4.5:1", (_, v) => {
    expect(ratio(color(v["--t-on-primary"]), color(v["--t-primary"]))).toBeGreaterThanOrEqual(4.5);
  });
  // Steel's status words (needs you, done, failed) are 12px text, so its signals clear 4.5:1 too.
  it.each(themes.slice(0, 2))("%s signals read as text at 4.5:1", (_, v) => {
    const low: string[] = [];
    for (const s of SURFACES)
      for (const fg of ["--t-ok", "--t-wait", "--t-fail"]) {
        const r = ratio(color(v[fg]), color(v[s]));
        if (r < 4.5) low.push(`${fg} on ${s} ${r.toFixed(2)}`);
      }
    expect(low).toEqual([]);
  });
});
