import { describe, expect, it } from "vitest";
import { cacheRow, hit, kilo, telemetry } from "./context";
import { balance, rows } from "./ctxparts";

describe("context telemetry", () => {
  it("reads share and cache, leaving out what is unknown", () => {
    expect(
      telemetry({ used: 24000 }, 200000, { input_tokens: 15, cache_read_tokens: 85, cache_read_known: true }),
    ).toBe("12% ctx · cache 85%");
    expect(telemetry({ used: 24000, est: true }, 200000)).toBe("~12% ctx");
    expect(telemetry({ used: 2400 }, 0)).toBe("2.4k ctx");
    expect(telemetry(undefined, 200000, { input_tokens: 10 })).toBe("");
  });
  it("knows the cache hit rate only when the agent reported cache reads", () => {
    expect(hit({ input_tokens: 10, cache_read_tokens: 0 })).toBeUndefined();
    expect(hit({ input_tokens: 10, cache_read_tokens: 0, cache_read_known: true })).toBe(0);
    expect(hit({ input_tokens: 10, cache_read_tokens: 30, cache_read_incomplete: true })).toBeUndefined();
  });
  it("formats tokens", () => {
    expect([kilo(950), kilo(12400), kilo(1200000)]).toEqual(["950", "12.4k", "1.2M"]);
  });
});

describe("context categories", () => {
  it("balances estimates to the measured prompt like the daemon", () => {
    expect(balance([{ name: "System prompt", tokens: 90 }], 100)).toEqual([
      { name: "System prompt", tokens: 90 },
      { name: "Other", tokens: 10 },
    ]);
    expect(
      balance(
        [
          { name: "A", tokens: 50 },
          { name: "B", tokens: 150 },
          { name: "C", tokens: 0 },
        ],
        100,
      ),
    ).toEqual([
      { name: "A", tokens: 25 },
      { name: "B", tokens: 75 },
    ]);
  });
  it("lists categories, the buffer and free space, marking only the largest", () => {
    const r = rows(
      {
        breakdown: true,
        parts: [
          { name: "System prompt", tokens: 3000 },
          { name: "Messages", tokens: 7000 },
        ],
        reserved: 40000,
      },
      10000,
      100000,
    );
    expect(r.map((x) => [x.name, x.tokens, x.pct, !!x.big])).toEqual([
      ["System prompt", 3000, "3.0%", false],
      ["Messages", 7000, "7.0%", true],
      ["Autocompact buffer", 40000, "40.0%", false],
      ["Free space", 50000, "50.0%", false],
    ]);
    expect(rows({ breakdown: false }, 10000, 100000)).toEqual([]);
    const free = { breakdown: true, parts: [{ name: "Messages", tokens: 7000 }], reserved: 33000 };
    expect(rows(free, 7000, 0)).toEqual([{ name: "Messages", tokens: 7000, pct: "", big: true }]);
  });
});

describe("cache row", () => {
  const now = Date.parse("2026-12-09T12:00:00Z");
  const base = { input_tokens: 15, cache_read_tokens: 85, cache_read_known: true };
  it("shows the hit rate and a live warm countdown", () => {
    expect(cacheRow({ ...base, cache_expires_at: "2026-12-09T12:04:12Z" }, now)).toBe("85% · warm 4m 12s");
    expect(cacheRow({ ...base, cache_expires_at: "2026-12-09T12:00:09Z" }, now)).toBe("85% · warm 9s");
  });
  it("says expired once the cache runs out", () => {
    expect(cacheRow({ ...base, cache_expires_at: "2026-12-09T11:59:00Z" }, now)).toBe("85% · expired");
  });
  it("shows a minimum expiry as a floor in minutes", () => {
    expect(cacheRow({ ...base, cache_expires_at: "2026-12-09T12:04:40Z", cache_expiry_minimum: true }, now)).toBe(
      "85% · ≥ 4m",
    );
  });
  it("hides the countdown without an expiry and the row without a hit rate", () => {
    expect(cacheRow(base, now)).toBe("85%");
    expect(cacheRow({ input_tokens: 10 }, now)).toBeUndefined();
    expect(cacheRow(undefined, now)).toBeUndefined();
  });
});
