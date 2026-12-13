import { describe, expect, it } from "vitest";
import { isMac, keys } from "./keys";

describe("keys", () => {
  it("draws the modifier glyphs on macOS, with nothing between them", () => {
    expect(keys("mod+K", true)).toBe("⌘K");
    expect(keys("alt+N", true)).toBe("⌥N");
    expect(keys("alt+shift+1", true)).toBe("⌥⇧1");
    expect(keys("ctrl+shift+F", true)).toBe("⌃⇧F");
    expect(keys("alt+[", true)).toBe("⌥[");
  });

  it("writes the modifier names elsewhere, joined by a plus", () => {
    expect(keys("mod+K", false)).toBe("Ctrl+K");
    expect(keys("alt+N", false)).toBe("Alt+N");
    expect(keys("alt+shift+1", false)).toBe("Alt+Shift+1");
    expect(keys("ctrl+shift+F", false)).toBe("Ctrl+Shift+F");
    expect(keys("alt+[", false)).toBe("Alt+[");
  });

  it("leaves a key with no modifier as it is", () => {
    expect(keys("/", true)).toBe("/");
    expect(keys("↵", false)).toBe("↵");
    expect(keys("alt+shift+1–0", false)).toBe("Alt+Shift+1–0");
  });

  it("knows a Mac, an iPhone and an iPad from Windows and Linux", () => {
    expect(isMac("MacIntel")).toBe(true);
    expect(isMac("macOS")).toBe(true);
    expect(isMac("iPhone")).toBe(true);
    expect(isMac("iPad")).toBe(true);
    expect(isMac("Win32")).toBe(false);
    expect(isMac("Windows")).toBe(false);
    expect(isMac("Linux x86_64")).toBe(false);
    expect(isMac("")).toBe(false);
  });
});

// No screen writes a Mac glyph of its own: every shortcut label goes through keys().
describe("shortcut labels in the source", () => {
  it("has no hard-coded modifier glyph outside lib/keys.ts", async () => {
    const fs = "node:fs";
    const { readFileSync, readdirSync } = (await import(fs)) as {
      readFileSync: (u: URL, e: "utf8") => string;
      readdirSync: (u: URL, o: { recursive: true }) => string[];
    };
    const src = new URL("../", import.meta.url);
    const bad = readdirSync(src, { recursive: true })
      .filter((f) => /\.tsx?$/.test(f) && !f.endsWith(".test.ts") && !f.endsWith("keys.ts"))
      .flatMap((f) =>
        readFileSync(new URL(f, src), "utf8")
          .split("\n")
          .filter((l) => /[⌘⌥⌃]/.test(l.replace(/\/\/.*$/, "")))
          .map((l) => f + ": " + l.trim()),
      );
    expect(bad).toEqual([]);
  });
});
