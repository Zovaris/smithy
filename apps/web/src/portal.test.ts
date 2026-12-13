import { describe, expect, it } from "vitest";

// Sephiro copies data-sephiro-theme onto the portaled content of a popover, menu, dialog or toast, which
// sits outside the root that carries data-accent and data-mode. A theme rule that matches any
// [data-sephiro-theme] would redeclare the default light tokens on that copy, so every theme rule is
// scoped to :root and the portaled content inherits the root's resolved palette. Read as text: Vitest
// blanks CSS imports.
const fs = "node:fs";
const { readFileSync, readdirSync } = (await import(fs)) as {
  readFileSync: (u: URL, e: "utf8") => string;
  readdirSync: (u: URL) => string[];
};
const sheets = [
  "./theme/temper.css",
  ...readdirSync(new URL("./theme/accents/", import.meta.url))
    .sort()
    .map((f) => "./theme/accents/" + f),
];

describe("theme rules and portaled content", () => {
  for (const f of sheets) {
    it(f + " declares its tokens on :root only", () => {
      const css = readFileSync(new URL(f, import.meta.url), "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
      const sel = [...css.matchAll(/(?:^|[{}])\s*([^{}@]*\[data-sephiro-theme[^{}]*)\{/g)].map((m) => m[1].trim());
      expect(sel.length).toBeGreaterThan(0);
      for (const s of sel) expect(s).toMatch(/^:root\[data-sephiro-theme="temper"\]/);
    });
  }
});
