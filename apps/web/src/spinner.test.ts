import { describe, expect, it } from "vitest";

// The running mark is a square like every status mark, in ember, blinking in two steps like a
// dither frame; it stands still (the word "working" stays) under prefers-reduced-motion.
const fs = "node:fs";
const { readFileSync } = (await import(fs)) as { readFileSync: (u: URL, e: "utf8") => string };
const app = readFileSync(new URL("./app.css", import.meta.url), "utf8");

describe("running mark", () => {
  it("is the 7px square, ember, blinking in two steps", () => {
    expect(/\.st::before \{([^}]*)\}/.exec(app)?.[1]).toMatch(/width: 7px; height: 7px/);
    const run = /\.st\.run::before \{([^}]*)\}/.exec(app)?.[1] ?? "";
    expect(run).toMatch(/background: var\(--t-ember\)/);
    expect(run).toMatch(/animation: mark-blink 1\.2s steps\(2\) infinite/);
    expect(app).toMatch(/@keyframes mark-blink \{ 50% \{ opacity: \.45; \} \}/);
    expect(app).not.toContain("⠋");
  });
  it("stands still under reduced motion", () => {
    expect(app).toMatch(/@media \(prefers-reduced-motion: reduce\) \{\s*\*, \*::before, \*::after \{ animation: none !important;/);
  });
});
