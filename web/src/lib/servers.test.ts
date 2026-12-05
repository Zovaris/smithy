import { describe, expect, it } from "vitest";
import { lastSeen, qrPath, sortServers } from "./servers";

describe("servers", () => {
  it("draws each dark module once", () => {
    expect(qrPath(["10", "01"])).toBe("M0 0h1v1h-1zM1 1h1v1h-1z");
    expect(qrPath([])).toBe("");
  });
  it("puts the default first, then by name", () => {
    expect(sortServers([{ name: "b" }, { name: "c" }, { name: "a" }], "c").map((r) => r.name)).toEqual(["c", "a", "b"]);
  });
  it("says never for a device not seen yet", () => {
    expect(lastSeen(undefined)).toBe("never");
    expect(lastSeen(new Date(Date.now() - 120_000).toISOString())).toBe("2 min ago");
  });
});
