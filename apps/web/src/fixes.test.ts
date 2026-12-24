import { describe, expect, it } from "vitest";
const fs = "node:fs";
const { readFileSync } = (await import(fs)) as { readFileSync: (u: URL, e: "utf8") => string };

const read = (p: string) => readFileSync(new URL(p, import.meta.url), "utf8");

describe("transparency slider", () => {
  it("lights at least one dot at its 40% minimum, where Sephiro's progress is 0%", () => {
    expect(read("./screens/settings.css").replace(/\s+/g, " ")).toContain(
      "#set-tint .dotrange .sph-slider__input { --on: max(5px, round(down, var(--sph-slider-progress, 0%), 3.3334%)); }",
    );
  });
  it("says the side panel stays solid with the translucent window", () => {
    expect(read("./screens/settingsparts.tsx")).toContain(
      "The sidebar and status bar let the desktop show through. The work sheet and side panel stay solid.",
    );
  });
});
