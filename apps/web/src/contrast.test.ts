import { describe, expect, it } from "vitest";

// Every web theme, light and dark: text tiers and the text-grade signals (--t-ok-text, --t-wait-text,
// --t-fail-text: a status word, a count, a diff number) clear 4.5:1, the accent and the signal marks
// 3:1 (WCAG 1.4.3 and 1.4.11) on each surface tier. Read as text: Vitest blanks CSS imports.
const fs = "node:fs";
const { readFileSync, readdirSync } = (await import(fs)) as {
  readFileSync: (u: URL, e: "utf8") => string;
  readdirSync: (u: URL, o?: { recursive: true }) => string[];
};
const css = readFileSync(new URL("./theme/temper.css", import.meta.url), "utf8");
const accents = readdirSync(new URL("./theme/accents/", import.meta.url))
  .sort()
  .map((f) => readFileSync(new URL("./theme/accents/" + f, import.meta.url), "utf8"))
  .join("\n");

type RGB = [number, number, number];
const hex = (h: string): RGB => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16)) as RGB;
const lum = (c: RGB) => {
  const [r, g, b] = c.map((v) => ((v /= 255) <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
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
// color resolves a hex, a var(--t-x) of the same theme or a color-mix(in srgb, A N%, B) of two of those.
function color(v: string, all: Record<string, string> = {}): RGB {
  const ref = /^var\((--t-[a-z0-9-]+)\)$/.exec(v);
  if (ref) return color(all[ref[1]], all);
  const m = /^color-mix\(in srgb, (.+?) (\d+)%, (#[0-9a-f]{6}|var\(--t-[a-z0-9-]+\))\)$/.exec(v);
  if (!m) return hex(v);
  const a = color(m[1], all),
    b = color(m[3], all),
    p = Number(m[2]) / 100;
  return a.map((x, i) => x * p + b[i] * (1 - p)) as RGB;
}

const light = vars(css.slice(0, css.indexOf("@media")));
const dark = vars(/\[data-mode="dark"\] \{([^}]*)\}/.exec(css)![1], light);
const themes: [string, Record<string, string>][] = [
  ["steel light", light],
  ["steel dark", dark],
];
for (const m of accents.matchAll(/\[data-accent="(\w+)"\](\[data-mode="dark"\])? \{([^}]*)\}/g))
  themes.push([`${m[1]} ${m[2] ? "dark" : "light"}`, vars(m[3], m[2] ? dark : light)]);

const SURFACES = ["--t-bg", "--t-side", "--t-card", "--t-raised"];
const TEXT = ["--t-text", "--t-text-2", "--t-text-3", "--t-ok-text", "--t-wait-text", "--t-fail-text"];
const UI = ["--t-ember", "--t-ok", "--t-wait", "--t-fail"];

describe("theme contrast", () => {
  it("reads every theme in light and dark", () => {
    expect(themes.length).toBe(18);
  });
  it.each(themes)("%s clears 4.5:1 for text and 3:1 for the accent and signals", (_, v) => {
    const low: string[] = [];
    for (const s of SURFACES)
      for (const [fg, min] of [...TEXT.map((t) => [t, 4.5] as const), ...UI.map((t) => [t, 3] as const)]) {
        const r = ratio(color(v[fg], v), color(v[s], v));
        if (r < min) low.push(`${fg} on ${s} ${r.toFixed(2)}`);
      }
    expect(low).toEqual([]);
  });
  // The bench (sidebar, status bar): a hovered row is the ink at 6% over --t-side, the current
  // one at 10% (app.css --t-hover, --t-sel); New session is --t-card at 70% over it. The words
  // drawn on those (a label, its count or key, the waiting count) keep 4.5:1; a status there is a
  // mark, never a coloured word.
  it.each(themes)("%s keeps 4.5:1 on the bench's hovered and current rows", (_, v) => {
    const app = readFileSync(new URL("./app.css", import.meta.url), "utf8");
    const pct = (name: string) =>
      Number(new RegExp(`${name}: color-mix\\(in srgb, var\\(--t-text\\) (\\d+)%, transparent\\)`).exec(app)![1]) / 100;
    const over = (top: RGB, p: number, under: RGB) => top.map((x, i) => x * p + under[i] * (1 - p)) as RGB;
    const side = color(v["--t-side"], v),
      text = color(v["--t-text"], v);
    const rows: [string, RGB][] = [
      ["hover", over(text, pct("--t-hover"), side)],
      ["current", over(text, pct("--t-sel"), side)],
      ["new session", over(color(v["--t-card"], v), 0.7, side)],
    ];
    const low: string[] = [];
    for (const [name, bg] of rows)
      for (const fg of ["--t-text", "--t-text-2", "--t-wait-text"]) {
        const r = ratio(color(v[fg], v), bg);
        if (r < 4.5) low.push(`${fg} on ${name} ${r.toFixed(2)}`);
      }
    expect(low).toEqual([]);
  });
  // A filled primary button's label reads at 4.5:1 on it.
  it.each(themes)("%s primary button label clears 4.5:1", (_, v) => {
    expect(ratio(color(v["--t-on-primary"]), color(v["--t-primary"]))).toBeGreaterThanOrEqual(4.5);
  });
  // A disabled primary button is the raised fill with --t-text-3 on it (app.css), never a dimmed accent.
  it("draws a disabled primary button from the raised fill and the third text tier", () => {
    const app = readFileSync(new URL("./app.css", import.meta.url), "utf8").replace(/\s+/g, " ");
    expect(app).toMatch(
      /\[data-variant="primary"\]:disabled \{ opacity: 1; background: var\(--t-raised\); color: var\(--t-text-3\);/,
    );
    expect(app).not.toMatch(/sph-kbd \{[^}]*opacity/);
  });
  // A signal that colours a word or a number uses its text-grade token.
  it("colours status words, counts and diff numbers with the text-grade signals", () => {
    const dir = new URL("./", import.meta.url);
    const bad: string[] = [];
    for (const f of (readdirSync(dir, { recursive: true }) as string[]).filter(
      (x) => x.endsWith(".css") && !x.startsWith("theme"),
    ))
      for (const m of readFileSync(new URL(f, dir), "utf8").matchAll(
        /([^{}]+)\{[^}]*[^-]color:\s*var\(--(?:t-(?:ok|wait|fail)|sph-(?:danger|success|warning))\)/g,
      ))
        bad.push(f + ": " + m[1].trim());
    expect(bad).toEqual([]);
  });
  // Glass (glass.css): the bench is --t-side at the tint over the OS material; over a pure white
  // or black desktop every word on it, in its on-glass colour, still clears 4.5:1.
  const glass = readFileSync(new URL("./glass.css", import.meta.url), "utf8");
  const tint = Number(/--t-bench-a: (\d+)%/.exec(glass)![1]) / 100;
  const onGlass = (name: string, v: Record<string, string>): RGB => {
    const m = new RegExp(`\\s${name}: color-mix\\(in srgb, var\\(--g-[a-z0-9]+\\) (\\d+)%, var\\(--t-text\\)\\)`).exec(
      glass,
    );
    if (!m) return color(v[name], v);
    const p = Number(m[1]) / 100,
      a = color(v[name], v),
      b = color(v["--t-text"], v);
    return a.map((x, i) => x * p + b[i] * (1 - p)) as RGB;
  };
  it.each(themes)("%s on glass clears 4.5:1 over white and black", (_, v) => {
    const low: string[] = [];
    for (const [desk, bg] of [
      ["white", [255, 255, 255]],
      ["black", [0, 0, 0]],
    ] as const) {
      const bench = color(v["--t-side"], v).map((x, i) => x * tint + bg[i] * (1 - tint)) as RGB;
      for (const fg of ["--t-text", "--t-text-2", "--t-ok-text", "--t-wait-text", "--t-fail-text", "--t-ember-ink"]) {
        const r = ratio(onGlass(fg, v), bench);
        if (r < 4.5) low.push(`${fg} over ${desk} ${r.toFixed(2)}`);
      }
      // The current row on glass (the ink at glass.css's own, thinner --t-sel over the tinted bench): its label, count and key.
      const sel = Number(/--t-sel: color-mix\(in srgb, var\(--t-text\) (\d+)%/.exec(glass)![1]) / 100;
      const row = color(v["--t-text"], v).map((x, i) => x * sel + bench[i] * (1 - sel)) as RGB;
      for (const fg of ["--t-text", "--t-text-2", "--t-wait-text"]) {
        const r = ratio(onGlass(fg, v), row);
        if (r < 4.5) low.push(`${fg} on the current row over ${desk} ${r.toFixed(2)}`);
      }
    }
    expect(low).toEqual([]);
  });
});
