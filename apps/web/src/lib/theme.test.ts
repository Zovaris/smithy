import { describe, expect, it, vi } from "vitest";
import { THEMES, accentOf, stillOf, themeOf } from "./theme";

describe("theme", () => {
  it("lists steel first, the same names as ui.theme", () => {
    expect(THEMES.map((t) => t.name)).toEqual([
      "steel",
      "frost",
      "plum",
      "moss",
      "dune",
      "dusk",
      "rose",
      "flexoki",
      "tinta",
    ]);
  });
  it("reads ui.theme from GET /v1/settings, steel when unset or unknown", () => {
    expect(themeOf({ settings: [{ key: "ui.theme", value: "plum" }] })).toBe("plum");
    expect(themeOf({ settings: [{ key: "ui.theme", value: "neon" }] })).toBe("steel");
    expect(themeOf({ settings: [] })).toBe("steel");
    expect(themeOf(null)).toBe("steel");
  });
  it("steel needs no attribute; the others set data-accent", () => {
    expect(accentOf("steel")).toBeUndefined();
    expect(accentOf("frost")).toBe("frost");
  });
  it("ui.reduce_motion true sets data-still on the root, anything else clears it", () => {
    const calls: [string, boolean | undefined][] = [];
    vi.stubGlobal("document", {
      documentElement: { toggleAttribute: (n: string, on?: boolean) => calls.push([n, on]) },
    });
    stillOf({ settings: [{ key: "ui.reduce_motion", value: "true" }] });
    stillOf({ settings: [{ key: "ui.reduce_motion", value: "false" }] });
    stillOf(null);
    vi.unstubAllGlobals();
    expect(calls).toEqual([
      ["data-still", true],
      ["data-still", false],
      ["data-still", false],
    ]);
  });
});
