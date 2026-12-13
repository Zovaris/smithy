import { describe, expect, it } from "vitest";
import { LOAD_DELAY } from "./loading";

describe("loading state", () => {
  it("waits past a fast load so it never flashes", () => {
    expect(LOAD_DELAY).toBeGreaterThanOrEqual(200);
    expect(LOAD_DELAY).toBeLessThan(400);
  });
});

describe("loader look", () => {
  it("draws a line for a page and a spinner row for a section, no blinking square", async () => {
    const fs = "node:fs";
    const { readFileSync } = (await import(fs)) as { readFileSync: (u: URL, e: "utf8") => string };
    const css = readFileSync(new URL("./loading.css", import.meta.url), "utf8").replace(/\s+/g, " ");
    expect(css).toMatch(/\.ld-line::before[^}]*opacity: 0?\.35/);
    expect(css).toMatch(/prefers-reduced-motion: reduce\) \{ \.ld-line, \.ld-row \.ld-spin \{ display: none/);
    expect(css).not.toContain("ld-mark");
  });
});
