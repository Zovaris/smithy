import { describe, expect, it } from "vitest";
import { SKELETON_DELAY } from "./skeleton";

describe("loading skeletons", () => {
  it("wait past the Doherty threshold so fast loads show nothing", () => {
    expect(SKELETON_DELAY).toBeGreaterThanOrEqual(150);
    expect(SKELETON_DELAY).toBeLessThan(400);
  });
});
