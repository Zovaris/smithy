import { describe, expect, it } from "vitest";
import { pref, setPref, sidebarMode } from "./prefs";

const mem = () => {
  const m = new Map<string, string>();
  return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) };
};
const broken = { getItem: () => { throw new Error("blocked"); }, setItem: () => { throw new Error("blocked"); } };

describe("prefs", () => {
  it("remembers a choice per browser", () => {
    const s = mem();
    expect(pref("rail", "open", s)).toBe("open");
    setPref("rail", "closed", s);
    expect(pref("rail", "open", s)).toBe("closed");
  });
  it("falls back when storage is blocked", () => {
    expect(pref("rail", "open", broken)).toBe("open");
    expect(() => setPref("rail", "closed", broken)).not.toThrow();
  });
});

describe("sidebarMode", () => {
  it("is compact unless full was chosen", () => {
    expect(sidebarMode(null)).toBe("compact");
    expect(sidebarMode("odd")).toBe("compact");
    expect(sidebarMode("full")).toBe("full");
  });
});
