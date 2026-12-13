import { describe, expect, it } from "vitest";

// The running mark is a square like every status mark, in ember, pulsing slowly like a billet
// on the anvil (opacity and scale only); it stands still (the word "working" stays) under
// prefers-reduced-motion.
const fs = "node:fs";
const { readFileSync } = (await import(fs)) as { readFileSync: (u: URL, e: "utf8") => string };
// Whitespace runs collapse, so a rule reads the same whether tidy wrote it on one line or several.
const app = readFileSync(new URL("./app.css", import.meta.url), "utf8").replace(/\s+/g, " ");

describe("running mark", () => {
  it("is the 7px square, ember, pulsing like a billet", () => {
    expect(/\.st::before \{([^}]*)\}/.exec(app)?.[1]).toMatch(/width: 7px; height: 7px/);
    const run = /\.st\.run::before \{([^}]*)\}/.exec(app)?.[1] ?? "";
    expect(run).toMatch(/background: var\(--t-ember\)/);
    expect(run).toMatch(/animation: ember-pulse 1\.6s ease-in-out infinite/);
    expect(app).toMatch(/@keyframes ember-pulse \{ 50% \{ opacity: 0?\.35; transform: scale\(0?\.72\); \} \}/);
    expect(app).not.toContain("mark-blink");
    expect(app).not.toContain("⠋");
  });
  it("stands still under reduced motion", () => {
    expect(app).toMatch(
      /@media \(prefers-reduced-motion: reduce\) \{\s*\*, \*::before, \*::after \{ animation: none !important;/,
    );
  });
});
