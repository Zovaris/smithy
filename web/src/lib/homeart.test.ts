import { describe, expect, it } from "vitest";
import { ART_COUNT, ART_TITLES, homeArtOf, homeArtValue, isDesktop, pickArt, VIS_DEFAULT } from "./homeart";

const rows = (o: Record<string, string>) => ({ settings: Object.entries(o).map(([key, value]) => ({ key, value })) });

describe("homeArtOf", () => {
  it("defaults to random at the default visibility", () => {
    expect(homeArtOf(null)).toEqual({ mode: "random", n: 0, vis: VIS_DEFAULT });
    expect(homeArtOf(rows({ "ui.home_art": "random" })).mode).toBe("random");
  });
  it("reads off, a fixed painting and the visibility", () => {
    expect(homeArtOf(rows({ "ui.home_art": "off" })).mode).toBe("off");
    expect(homeArtOf(rows({ "ui.home_art": "12", "ui.home_art_vis": "30" }))).toEqual({ mode: "fixed", n: 12, vis: 30 });
    expect(homeArtOf(rows({ "ui.home_art_vis": "0" })).vis).toBe(0);
  });
  it("falls back on values out of range", () => {
    expect(homeArtOf(rows({ "ui.home_art": "14" })).mode).toBe("random");
    expect(homeArtOf(rows({ "ui.home_art_vis": "101" })).vis).toBe(VIS_DEFAULT);
    expect(homeArtOf(rows({ "ui.home_art_vis": "abc" })).vis).toBe(VIS_DEFAULT);
  });
  it("round-trips the stored value", () => {
    expect(homeArtValue({ mode: "fixed", n: 3 })).toBe("3");
    expect(homeArtValue({ mode: "off", n: 3 })).toBe("off");
  });
});

describe("pickArt", () => {
  it("never repeats the last painting and reaches every other one", () => {
    for (let last = 0; last < ART_COUNT; last++) {
      const seen = new Set<number>();
      for (let i = 0; i < 200; i++) seen.add(pickArt(last, i / 200));
      expect(seen.has(last)).toBe(false);
      expect(seen.size).toBe(ART_COUNT - 1);
      expect(Math.max(...seen)).toBeLessThan(ART_COUNT);
    }
  });
  it("draws from all paintings when there is no last one", () => {
    const seen = new Set<number>();
    for (let i = 0; i < 200; i++) seen.add(pickArt(-1, i / 200));
    expect(seen.size).toBe(ART_COUNT);
    expect(pickArt(-1, 0.99999)).toBe(ART_COUNT - 1);
  });
});

describe("isDesktop", () => {
  it("is only true inside the desktop shell", () => {
    expect(isDesktop({})).toBe(false);
    expect(isDesktop({ __TAURI__: {} })).toBe(false);
    expect(isDesktop({ __SMITHY_SHELL__: { titlebar: "overlay" } })).toBe(true);
  });
  it("names every painting", () => expect(ART_TITLES).toHaveLength(ART_COUNT));
});

describe("bundled paintings", () => {
  const dir = new URL("../../../apps/shell/src-tauri/", import.meta.url);
  it("ship one JPEG per painting in the shell's resources, each credited and small", async () => {
    const fs = "node:fs";
    const { readdirSync, readFileSync, statSync } = (await import(fs)) as { readdirSync: (u: URL) => string[]; readFileSync: (u: URL, e: "utf8") => string; statSync: (u: URL) => { size: number } };
    const art = new URL("resources/art/", dir);
    const jpgs = readdirSync(art).filter((f) => f.endsWith(".jpg")).sort((a, b) => parseInt(a) - parseInt(b));
    expect(jpgs).toEqual(Array.from({ length: ART_COUNT }, (_, i) => `${i}.jpg`));
    for (const f of jpgs) expect(statSync(new URL(f, art)).size).toBeLessThan(64 * 1024);
    const credits = readFileSync(new URL("CREDITS", art), "utf8");
    for (let i = 0; i < ART_COUNT; i++) expect(credits).toMatch(new RegExp(`^${i}\\s+.+commons\\.wikimedia\\.org/wiki/File:`, "m"));
    const conf = JSON.parse(readFileSync(new URL("tauri.conf.json", dir), "utf8"));
    expect(conf.bundle.resources).toEqual({ "resources/art/": "art/" });
    expect(readFileSync(new URL("src/lib.rs", dir), "utf8")).toContain(`const ART_COUNT: u8 = ${ART_COUNT};`);
  });
});
