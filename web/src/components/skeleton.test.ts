import { describe, expect, it } from "vitest";
import { SKELETON_DELAY, skeleton } from "./skeleton";

const fs = "node:fs";
const { readFileSync } = (await import(fs)) as { readFileSync: (u: URL, e: "utf8") => string };
const app = readFileSync(new URL("./skeleton.css", import.meta.url), "utf8");

describe("loading skeletons", () => {
  it("wait past the Doherty threshold so fast loads show nothing", () => {
    expect(SKELETON_DELAY).toBeGreaterThanOrEqual(150);
    expect(SKELETON_DELAY).toBeLessThan(400);
  });
  it("are shaped like each page", () => {
    expect(skeleton("board").cols).toBe(4);
    expect(skeleton("list").rows).toBeGreaterThanOrEqual(4);
    expect(skeleton("form").fields).toBeGreaterThanOrEqual(3);
  });
  it("shimmer only when motion is allowed", () => {
    const shimmer = app.indexOf("animation: skel");
    expect(shimmer).toBeGreaterThan(-1);
    expect(app.lastIndexOf("@media (prefers-reduced-motion: no-preference)", shimmer)).toBeGreaterThan(-1);
  });
});
