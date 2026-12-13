import { describe, expect, it } from "vitest";
import {
  ART,
  ART_COUNT,
  ART_TITLES,
  artCredit,
  homeArtFrom,
  homeArtOf,
  homeArtValue,
  HOME_VIS_EVENT,
  isDesktop,
  keepVis,
  pickArt,
  VIS_DEFAULT,
  VIS_LOCAL,
} from "./homeart";

const rows = (o: Record<string, string>) => ({ settings: Object.entries(o).map(([key, value]) => ({ key, value })) });

describe("homeArtOf", () => {
  it("defaults to random at the default visibility", () => {
    expect(homeArtOf(null)).toEqual({ mode: "random", n: 0, vis: VIS_DEFAULT });
    expect(homeArtOf(rows({ "ui.home_art": "random" })).mode).toBe("random");
  });
  it("reads off, a fixed painting and the visibility", () => {
    expect(homeArtOf(rows({ "ui.home_art": "off" })).mode).toBe("off");
    expect(homeArtOf(rows({ "ui.home_art": "12", "ui.home_art_vis": "30" }))).toEqual({
      mode: "fixed",
      n: 12,
      vis: 30,
    });
    expect(homeArtOf(rows({ "ui.home_art_vis": "0" })).vis).toBe(0);
  });
  it("falls back on values out of range", () => {
    expect(homeArtOf(rows({ "ui.home_art": "20" })).mode).toBe("random");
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
  const dir = new URL("../../../desktop/src-tauri/", import.meta.url);
  it("ship one JPEG per painting in the shell's resources, each credited and small", async () => {
    const fs = "node:fs";
    const { readdirSync, readFileSync, statSync } = (await import(fs)) as {
      readdirSync: (u: URL) => string[];
      readFileSync: (u: URL, e: "utf8") => string;
      statSync: (u: URL) => { size: number };
    };
    const art = new URL("resources/art/", dir);
    const jpgs = readdirSync(art)
      .filter((f) => f.endsWith(".jpg"))
      .sort((a, b) => parseInt(a) - parseInt(b));
    expect(jpgs).toEqual(Array.from({ length: ART_COUNT }, (_, i) => `${i}.jpg`));
    for (const f of jpgs) expect(statSync(new URL(f, art)).size).toBeLessThan(64 * 1024);
    const credits = readFileSync(new URL("CREDITS", art), "utf8");
    for (let i = 0; i < ART_COUNT; i++)
      expect(credits).toMatch(new RegExp(`^${i}\\s+.+commons\\.wikimedia\\.org/wiki/File:`, "m"));
    const conf = JSON.parse(readFileSync(new URL("tauri.conf.json", dir), "utf8"));
    expect(conf.bundle.resources).toEqual({ "resources/art/": "art/" });
    expect(readFileSync(new URL("src/lib.rs", dir), "utf8")).toContain(`const ART_COUNT: u8 = ${ART_COUNT};`);
  });
});

const fs = "node:fs";
const { readFileSync } = (await import(fs)) as { readFileSync: (u: URL, e: "utf8") => string };

describe("the paintings' credits", () => {
  const lines = readFileSync(new URL("../../../desktop/src-tauri/resources/art/CREDITS", import.meta.url), "utf8")
    .split("\n")
    .filter((l) => /^\d+\s/.test(l));
  it("names every painting the shell ships, as its CREDITS file does", () => {
    expect(ART.length).toBe(ART_COUNT);
    expect(lines.length).toBe(ART_COUNT);
    ART.forEach(([artist, title, year], n) => {
      const l = lines[n];
      expect(l.startsWith(`${n} `.padEnd(3) + `${artist}, ${title}`), l).toBe(true);
      expect(l.includes(`, ${year}`), l).toBe(true);
    });
  });
  it("reads as artist, title, year", () => {
    expect(artCredit(0)).toBe("Joseph Wright of Derby, An Iron Forge, 1772");
    expect(artCredit(8)).toBe("J. M. W. Turner, Rain, Steam and Speed, 1844");
    expect(artCredit(99)).toBe("");
  });
  it("keeps the short names of the painting list", () => {
    expect(ART_TITLES[0]).toBe("Wright of Derby, An Iron Forge");
    expect(ART_TITLES[1]).toBe("Velázquez, Apollo in the Forge of Vulcan");
    expect(ART_TITLES[7]).toBe("Turner, The Burning of the Houses of Lords and Commons");
    expect(ART_TITLES[11]).toBe("John Martin, The Great Day of His Wrath");
    expect(ART_TITLES[5]).toBe("Bonhommé, Les Gueules noires");
  });
  it("turns the one list's value into ui.home_art and back", () => {
    for (const v of ["random", "off", "0", "13"]) expect(homeArtValue(homeArtFrom(v, 40))).toBe(v);
    expect(homeArtFrom("7", 40)).toEqual({ mode: "fixed", n: 7, vis: 40 });
  });
});

describe("visibility kept on this device", () => {
  const mem = (v: string | null) => ({ getItem: () => v });
  it("uses the device's copy when the daemon has no ui.home_art_vis row (an older daemon)", () => {
    expect(homeArtOf(rows({ "ui.home_art": "3" }), mem("0")).vis).toBe(0);
    expect(homeArtOf(null, mem("25")).vis).toBe(25);
  });
  it("prefers the daemon's row, and ignores a bad device copy", () => {
    expect(homeArtOf(rows({ "ui.home_art_vis": "40" }), mem("0")).vis).toBe(40);
    expect(homeArtOf(null, mem("abc")).vis).toBe(VIS_DEFAULT);
  });
  it("keepVis stores the value and tells a Home on screen", () => {
    const bus = new EventTarget();
    const g = globalThis as unknown as Record<string, unknown>;
    const kept: Record<string, string> = {};
    Object.assign(g, {
      dispatchEvent: bus.dispatchEvent.bind(bus),
      localStorage: { setItem: (k: string, v: string) => (kept[k] = v) },
    });
    const seen: number[] = [];
    bus.addEventListener(HOME_VIS_EVENT, (e) => seen.push((e as CustomEvent<number>).detail));
    keepVis(15);
    delete g.dispatchEvent;
    delete g.localStorage;
    expect(seen).toEqual([15]);
    expect(kept[VIS_LOCAL]).toBe("15");
  });
});
