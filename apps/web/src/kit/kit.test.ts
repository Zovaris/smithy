import { describe, expect, it } from "vitest";
import type { Toast } from "./notices";
import { said } from "./toasts";
import { fit } from "./ui";

const fs = "node:fs";
const { readFileSync, readdirSync } = (await import(fs)) as {
  readFileSync: (u: URL, e: "utf8") => string;
  readdirSync: (u: URL) => string[];
};

describe("where a menu opens", () => {
  it("opens under its button when it fits", () => {
    expect(fit(200, 100, 134, 0, 900)).toEqual({ up: false });
  });
  it("opens over it near the bottom of the window", () => {
    expect(fit(200, 800, 834, 0, 900)).toEqual({ up: true });
  });
  it("takes the side with more room, and scrolls, when it fits on neither", () => {
    expect(fit(640, 300, 334, 100, 900)).toEqual({ up: false, max: 546 });
    expect(fit(640, 600, 634, 100, 900)).toEqual({ up: true, max: 480 });
  });
});

describe("what a screen reader hears of the notices", () => {
  const n = (id: number, k: Toast["k"], t: string, d?: string): Toast => ({ id, k, t, d });
  it("says each one once, whatever leaves after", () => {
    const seen = new Map<number, string>();
    expect(said(seen, [n(1, "ok", "Merged", "Pull request 7")]).say).toBe("Merged. Pull request 7");
    expect(said(seen, [n(2, "ok", "Archived"), n(1, "ok", "Merged", "Pull request 7")]).say).toBe("Archived");
    expect(said(seen, [n(1, "ok", "Merged", "Pull request 7")])).toEqual({ say: "", now: "" });
  });
  it("says what was in progress again when it ends, and a failure at once", () => {
    const seen = new Map<number, string>();
    expect(said(seen, [n(1, "load", "Installing")]).say).toBe("Installing");
    expect(said(seen, [n(1, "fail", "Could not install")])).toEqual({ say: "", now: "Could not install" });
  });
});

describe("touch", () => {
  // A phone keeps :hover on what it touched last, so a fill for the pointer would stay lit there.
  it("fills under a pointer only where there is one", () => {
    const bad: string[] = [];
    for (const dir of ["./", "../components/", "../shell/"])
      for (const f of readdirSync(new URL(dir, import.meta.url)).filter((f) => f.endsWith(".css"))) {
        let css = readFileSync(new URL(dir + f, import.meta.url), "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
        css = css.replace(/@media \(hover: hover\) \{[\s\S]*?\n\}/g, "");
        // What opens or shows something, not a fill, stays: a tap is how a phone asks for it.
        for (const m of css.matchAll(/^[^{}@]*:hover[^{}]*\{/gm))
          if (!/:focus|\.plot:hover/.test(m[0])) bad.push(f + ": " + m[0].trim());
      }
    expect(bad).toEqual([]);
  });
});
