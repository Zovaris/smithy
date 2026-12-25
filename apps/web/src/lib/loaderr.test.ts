import { describe, expect, it } from "vitest";
import { unreachable } from "./loaderr";

describe("read errors", () => {
  it("names the address a server add could not reach, not the Go error", () => {
    const raw = "no route answers: dial tcp: lookup nope.invalid: no such host";
    expect(unreachable("https://nope.invalid/", raw)).toBe(
      "Could not reach nope.invalid. Check the address, or run smithy remote on on that machine.",
    );
    expect(unreachable("nope.invalid", raw)).toContain("nope.invalid.");
    expect(unreachable("x", "wrong pairing code")).toBe("");
    expect(unreachable("smithy://pair/abc", raw)).toBe(
      "Could not reach that server. Check the address, or run smithy remote on on that machine.",
    );
  });
});
