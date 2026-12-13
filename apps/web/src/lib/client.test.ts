import { describe, expect, it } from "vitest";

const src = import.meta.glob<string>(["../**/*.{ts,tsx}", "!../lib/**", "!../**/*.test.*", "!../sw.ts"], {
  query: "?raw",
  import: "default",
  eager: true,
});

describe("api client", () => {
  it("is the only way outside lib to reach the daemon", () => {
    const bad = Object.keys(src).filter((p) => /\bapi\(|\bfetch\(\s*["'`/]|new (EventSource|WebSocket)\(/.test(src[p]));
    expect(Object.keys(src).length).toBeGreaterThan(20);
    expect(bad).toEqual([]);
  });
});
