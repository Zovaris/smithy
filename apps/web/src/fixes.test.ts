import { describe, expect, it } from "vitest";
const fs = "node:fs";
const { readFileSync } = (await import(fs)) as { readFileSync: (u: URL, e: "utf8") => string };

const read = (p: string) => readFileSync(new URL(p, import.meta.url), "utf8");

describe("changes chip", () => {
  it("opens only the Changes in a side drawer on wider windows; the whole-panel sheet is the phone's", () => {
    const main = read("./main.tsx").replace(/\s+/g, " ");
    expect(main).toMatch(/className="delta rail-btn" onClick=\{\(\) => setSheet\("rail chg"\)\}/);
    const css = read("./components/rail.css");
    expect(css).toMatch(/@media \(min-width: 760px\) \{\s*\.rail\.sheet\.chg \{[^}]*left: auto/);
    expect(read("./components/sidetabs.css").replace(/\s+/g, " ")).toContain(
      '@media (min-width: 760px) { .rail.sheet.chg .stabs, .rail.sheet.chg .stab-body > :not([aria-label="Changes"]) { display: none; } }',
    );
  });
});

describe("plan pages", () => {
  it("have a back button and Esc to the level above", () => {
    const plans = read("./screens/plans.tsx");
    expect(plans).toContain('className="pl-back"');
    expect(plans).toContain('e.key !== "Escape"');
    expect(plans).toMatch(/function PlanBody[^]*useEscUp\(PLANS_HREF\)/);
    expect(read("./main.tsx")).toContain('<a class="h1-up" href="#/plans"');
  });
});

describe("loading state", () => {
  it("every page that reads data shows the one shared loader, no page skeletons", () => {
    for (const f of [
      "./screens/stats.tsx",
      "./screens/board.tsx",
      "./screens/plans.tsx",
      "./screens/projects.tsx",
      "./screens/agents.tsx",
      "./screens/sessions.tsx",
      "./features/chat/conversation.tsx",
    ]) {
      const src = read(f);
      expect(src).toContain("<Loading ");
      expect(src).not.toMatch(/Sk \/>|<Skeleton|<Rows/);
    }
  });
});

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
