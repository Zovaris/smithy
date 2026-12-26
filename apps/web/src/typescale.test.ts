import { describe, expect, it } from "vitest";

const fs = "node:fs";
const { readFileSync, readdirSync } = (await import(fs)) as {
  readFileSync: (p: string, e: "utf8") => string;
  readdirSync: (p: string, o: { recursive: true }) => string[];
};
const root = new URL(".", import.meta.url).pathname;
const files = readdirSync(root, { recursive: true }).filter(
  (f) => /\.(css|tsx)$/.test(f) && !f.includes("node_modules"),
);

// The kit's type scale (docs/design/web.md). 16px is every field's on a phone, so iOS does not zoom it.
const SCALE = [12, 13, 14, 15, 16, 17, 22, 24, 28, 44, 92].map((n) => n + "px");

describe("type scale", () => {
  it("every font size in the app's CSS and inline styles is on the scale", () => {
    const off: string[] = [];
    for (const f of files) {
      const src = readFileSync(root + f, "utf8");
      for (const m of src.matchAll(/font-size:\s*([0-9.]+px)|font:\s*\d+\s+([0-9.]+px)/g)) {
        const px = m[1] ?? m[2];
        if (!SCALE.includes(px)) off.push(`${f}: ${px}`);
      }
    }
    expect(off).toEqual([]);
  });
});
