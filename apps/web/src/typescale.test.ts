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

// The web's type scale: seven sizes (18px is the page title). 16px is the composer's, so iOS does not zoom it.
const SCALE = ["11px", "12px", "13px", "14px", "16px", "18px", "22px"];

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
