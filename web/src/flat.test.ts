import { describe, expect, it } from "vitest";

// Read as text: Vitest blanks CSS imports, and the web has no Node types.
const fs = "node:fs";
const { readFileSync } = (await import(fs)) as { readFileSync: (u: URL, e: "utf8") => string };
const app = readFileSync(new URL("./app.css", import.meta.url), "utf8");
const temper = readFileSync(new URL("./theme/temper.css", import.meta.url), "utf8");
const rule = (sel: string) => app.match(new RegExp(`(?:^|[}\\s])${sel.replace(/[.]/g, "\\.")}\\s*\\{([^}]*)\\}`, "m"))?.[1] ?? "";
const px = (block: string, prop: string) => Number(block.match(new RegExp(`(?:^|[;\\s])${prop}:\\s*(\\d+)px`))?.[1]);

describe("flat design", () => {
  it("sets every Sephiro radius token to 0", () => {
    const tokens = [...temper.matchAll(/--sph-radius-[a-z]+:\s*([^;]+);/g)].map((m) => m[1].trim());
    expect(tokens.length).toBeGreaterThanOrEqual(3);
    expect(tokens.every((v) => v === "0")).toBe(true);
  });
  it("has no rounded corner in the app's own CSS", () => {
    const radii = [...app.matchAll(/border-radius:\s*([^;}]+)/g)].map((m) => m[1].trim());
    expect(radii.filter((v) => v !== "0")).toEqual([]);
  });
  it("gives the stop/send button, chips and small buttons one control height", () => {
    const h = px(rule(".tag"), "height");
    expect(h).toBeGreaterThan(0);
    for (const sel of [".pill"]) {
      const b = rule(sel);
      expect([sel, px(b, "height")]).toEqual([sel, h]);
    }
    // Sephiro's sm controls are 32px; the shell scales them by its density to the same height.
    const density = Number(/\.sph-button\[data-size="sm"\], \.sph-icon-button\[data-size="sm"\] \{ --sph-control-density: ([\d.]+); \}/.exec(app)?.[1]);
    expect(32 * density).toBe(h);
  });
  it("keeps text fields at Sephiro's 32px sm height", () => {
    expect(app).not.toMatch(/\.sph-(input|select)\[data-size="sm"\]/);
    expect(px(rule(".opts input#model, .msel input"), "height")).toBe(32);
    expect(px(rule(".msel .sph-icon-button.refresh"), "height")).toBe(32);
  });
  it("insets the composer's text and its footer controls by the same padding on every side", () => {
    expect(rule(".composer")).toContain("padding: 8px;");
    expect(rule(".composer textarea")).toContain("padding: 4px 8px;");
    expect(readFileSync(new URL("./lib/args.css", import.meta.url), "utf8")).toContain("padding: 4px 8px;");
  });
  it("gives the chat and every page one content width past 720px", () => {
    expect(px(rule(":root"), "--w-content")).toBe(1280);
    for (const sel of [".conv", ".composer", ".hello", ".page", ".empty"]) expect([sel, rule(sel)]).toEqual([sel, expect.stringContaining("max-width: var(--w-content)")]);
  });
  it("keeps chat text at a readable line length inside the wide column", () => {
    expect(app).toMatch(/\.md > :not\(pre\) \{ max-width: 7\dch; \}/);
    expect(rule(".you")).toMatch(/max-width: min\(88%, 7\dch\)/);
  });
  it("gives the Board the same width, its columns scrolling sideways inside it", () => {
    expect(app).not.toMatch(/--w-wide|\.page\.wide/);
    const board = readFileSync(new URL("./screens/board.tsx", import.meta.url), "utf8");
    expect(board).toContain('<section class="page" aria-label="Board">');
    const tb = readFileSync(new URL("../node_modules/@zovaris/sephiro/dist/css/task-board.css", import.meta.url), "utf8");
    expect(tb).toMatch(/\.sph-task-board\{[^}]*overflow-x:auto/);
  });
  it("leaves the empty palette's highlight to Sephiro (Zovaris/Sephiro#37)", () => {
    const pal = readFileSync(new URL("../node_modules/@zovaris/sephiro/dist/css/command-palette.css", import.meta.url), "utf8");
    expect(pal).toMatch(/\.sph-palette__indicator\{[^}]*opacity:0/);
    expect(app).not.toMatch(/sph-palette__/);
  });
});
