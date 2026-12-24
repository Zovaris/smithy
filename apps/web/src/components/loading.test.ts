import { describe, expect, it } from "vitest";
import { LOAD_DELAY } from "./loading";

describe("loading state", () => {
  it("waits past a fast load so it never flashes", () => {
    expect(LOAD_DELAY).toBeGreaterThanOrEqual(200);
    expect(LOAD_DELAY).toBeLessThan(400);
  });
});
