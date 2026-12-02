import { describe, expect, it } from "vitest";

// The running mark is the TUI's braille spinner at text height: ten frames, 80 ms each, and a
// still frame (the word "working" stays) under prefers-reduced-motion.
const fs = "node:fs";
const { readFileSync } = (await import(fs)) as { readFileSync: (u: URL, e: "utf8") => string };
const app = readFileSync(new URL("./app.css", import.meta.url), "utf8");

describe("spinner", () => {
  it("turns through the braille frames at 80 ms each", () => {
    const run = /\.st\.run::before \{([^}]*)\}/.exec(app)?.[1] ?? "";
    expect(run).toMatch(/animation: spin 800ms steps\(1\) infinite/);
    const frames = [...(/@keyframes spin \{([\s\S]*?)\n\}/.exec(app)?.[1] ?? "").matchAll(/content: "(.)"/g)].map((m) => m[1]);
    expect(frames.join("")).toBe("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏");
  });
  it("is as tall as the text beside it, not a box", () => {
    const run = /\.st\.run::before \{([^}]*)\}/.exec(app)?.[1] ?? "";
    expect(run).toMatch(/width: auto/);
    expect(run).toMatch(/height: auto/);
    expect(run).toMatch(/background: none/);
    expect(run).toMatch(/line-height: 1/);
  });
  it("stands still under reduced motion", () => {
    expect(app).toMatch(/@media \(prefers-reduced-motion: reduce\) \{\s*\*, \*::before, \*::after \{ animation: none !important;/);
  });
});
