import { describe, expect, it } from "vitest";

// Geist and Geist Mono ship with the app (no font service) and never weigh on the first load:
// their @font-face rules are a stylesheet of their own that main.tsx asks for after the app is on
// screen, each face swaps in when it arrives, and only the faces a page's text needs are fetched.
const fs = "node:fs";
const { readFileSync } = (await import(fs)) as { readFileSync: (u: URL, e: "utf8") => string };
const read = (p: string) => readFileSync(new URL(p, import.meta.url), "utf8");
// Whitespace runs collapse, so each @font-face is one run of text whatever tidy's line breaks.
const css = read("./theme/fonts.css").replace(/\s+/g, " ");
const faces = [...css.matchAll(/@font-face \{([^}]*)\}/g)].map((m) => m[1]);

describe("fonts", () => {
  it("are the families the theme names first", () => {
    const temper = read("./theme/temper.css");
    expect(temper).toMatch(/--sph-font-sans: "Geist",/);
    expect(temper).toMatch(/--sph-font-mono: "Geist Mono",/);
    expect(new Set(faces.map((f) => /font-family: "([^"]+)"/.exec(f)![1]))).toEqual(new Set(["Geist", "Geist Mono"]));
  });
  it("are self-hosted variable files that swap in, each with the range it covers", () => {
    expect(faces.length).toBe(4);
    for (const f of faces) {
      expect(f).toContain("font-display: swap");
      expect(f).toContain("font-weight: 100 900");
      expect(f).toMatch(/src: url\("@fontsource-variable\/geist(-mono)?\/files\/[a-z-]+\.woff2"\) format\("woff2"\)/);
      expect(f).toMatch(/unicode-range: U\+/);
    }
    expect(css).not.toMatch(/https?:/);
  });
  it("load after the first paint, never from the page or the first stylesheet", () => {
    const main = read("./main.tsx");
    expect(main).toContain('void import("./theme/fonts.css")');
    expect(main).not.toMatch(/^import "\.\/theme\/fonts\.css"/m);
    for (const f of ["./kit/kit.css", "./theme/temper.css"]) expect(read(f)).not.toContain("@font-face");
    expect(read("../index.html")).not.toMatch(/woff2|fonts\./);
  });
});
