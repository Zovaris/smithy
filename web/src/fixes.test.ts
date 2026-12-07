import { describe, expect, it } from "vitest";
const fs = "node:fs";
const { readFileSync } = (await import(fs)) as { readFileSync: (u: URL, e: "utf8") => string };

const read = (p: string) => readFileSync(new URL(p, import.meta.url), "utf8");

describe("changes chip", () => {
  it("opens only the Changes in a side drawer on wider windows; the whole-panel sheet is the phone's", () => {
    const main = read("./main.tsx");
    expect(main).toMatch(/className=\{"delta " \+ cls\} onClick=\{\(\) => setSheet\("rail chg"\)\}/);
    const css = read("./components/rail.css");
    expect(css).toMatch(/@media \(min-width: 760px\) \{\s*\.rail\.sheet\.chg \{[^}]*left: auto/);
    expect(css).toContain('.rail.sheet.chg > :not([aria-label="Changes"]) { display: none; }');
  });
});

describe("plan pages", () => {
  it("have a back button and Esc to the level above", () => {
    const plans = read("./screens/plans.tsx");
    expect(plans).toContain('className="pl-back"');
    expect(plans).toContain('e.key !== "Escape"');
  });
});

describe("page skeletons", () => {
  it("each page loads in its own shape, not a generic list", () => {
    for (const [f, sk] of [["./screens/stats.tsx", "<StatsSk />"], ["./screens/board.tsx", "<BoardSk />"], ["./screens/plans.tsx", "<PlansSk />"], ["./screens/projects.tsx", "<ProjectsRowsSk />"], ["./screens/agents.tsx", "<ChartsSk />"], ["./features/chat/conversation.tsx", "<ConvSk />"]]) {
      const src = read(f);
      expect(src).toContain(sk);
      expect(src).not.toContain("<Skeleton shape=");
    }
  });
});
