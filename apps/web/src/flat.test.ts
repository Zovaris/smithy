import { describe, expect, it } from "vitest";

// Read as text: Vitest blanks CSS imports, and the web has no Node types. Whitespace runs are
// collapsed, so a rule matches the same whether tidy wrote it on one line or several.
const fs = "node:fs";
const { readFileSync: readRaw } = (await import(fs)) as { readFileSync: (u: URL, e: "utf8") => string };
const readFileSync = (u: URL, e: "utf8") => readRaw(u, e).replace(/\s+/g, " ");
const app = readFileSync(new URL("./app.css", import.meta.url), "utf8");
const temper = readFileSync(new URL("./theme/temper.css", import.meta.url), "utf8");
const rule = (sel: string) =>
  app.match(new RegExp(`(?:^|[}\\s])${sel.replace(/[.]/g, "\\.")}\\s*\\{([^}]*)\\}`, "m"))?.[1] ?? "";
const px = (block: string, prop: string) => Number(block.match(new RegExp(`(?:^|[;\\s])${prop}:\\s*(\\d+)px`))?.[1]);

describe("flat design", () => {
  it("points every Sephiro radius token at the app's three radius tokens", () => {
    const tokens = [...temper.matchAll(/--sph-radius-[a-z]+:\s*([^;]+);/g)].map((m) => m[1].trim());
    expect(tokens.length).toBeGreaterThanOrEqual(3);
    expect(tokens.every((v) => /^var\(--radius(-sm|-lg)?\)$/.test(v))).toBe(true);
  });
  it("keeps hairline rows square, so a divider never curves at its ends", () => {
    const css = ["./screens/projects.css", "./components/sessionside.css", "./app.css"]
      .map((f) => readFileSync(new URL(f, import.meta.url), "utf8"))
      .join("\n");
    const bad = [...css.matchAll(/([^{}]+)\{([^}]*)\}/g)]
      .filter((m) => /border-(top|bottom):\s*1px/.test(m[2]) && /border-radius:\s*var/.test(m[2]))
      .map((m) => m[1].trim());
    expect(bad).toEqual([]);
    expect(css).not.toMatch(/\.row2[^{]*\{[^}]*border-radius:\s*var/);
    expect(css).toMatch(/\.pj-row \+ \.pj-row::before \{[^}]*left: 8px; right: 8px;[^}]*border-top: 1px solid/);
  });
  it("never lets a header or toolbar label be selected", () => {
    const r = /:is\(([^)]*)\)[^{]*\{ -webkit-user-select: none; user-select: none; \}/.exec(app)?.[1] ?? "";
    for (const c of [".head", ".statusbar", ".svc-btn", ".pill", '[role="toolbar"]']) expect(r).toContain(c);
  });
  it("rounds the app's own corners only through the radius tokens (the sheet's is its own: concentric with the window; a status mark is a 7px square eased by 1px)", () => {
    const radii = [...app.matchAll(/border-radius:\s*([^;}]+)/g)].map((m) => m[1].trim());
    expect(radii.filter((v) => !/^var\(--(radius(-sm|-lg)?|sheet-r)\)$/.test(v))).toEqual(["1px"]);
  });
  it("defines one control height through Sephiro's tokens and pins only the controls that ignore them", () => {
    expect(px(rule(":root"), "--control-h")).toBe(32);
    for (const v of ["sm", "md", "lg"]) expect(rule(":root")).toContain(`--sph-control-height-${v}: var(--control-h)`);
    const pinned =
      /:root:root :is\(([^)]*)\) \{\s*--sph-control-density: 1; height: var\(--control-h\)/.exec(app)?.[1] ?? "";
    for (const c of [".sph-palette__input", "button.sph-kbd", ".sph-drawer__close", ".sph-password-field__toggle"])
      expect(pinned).toContain(c);
    expect(pinned).not.toContain(".sph-button,");
    expect(app).toMatch(/:root:root :is\(\.sph-icon-button[^)]*\) \{ width: var\(--control-h\)/);
  });
  it("sizes the shell's own controls with the token, never a second height", () => {
    for (const sel of [".pill", ".newbtn"])
      expect([sel, rule(sel)]).toEqual([sel, expect.stringContaining("height: var(--control-h)")]);
    expect(app).not.toMatch(/--sph-control-density: \.[0-9]/);
    expect(px(rule(".msel input"), "height")).toBe(32);
  });
  it("insets the composer's text and its footer controls by the same padding on every side", () => {
    expect(rule(".composer")).toContain("padding: 8px;");
    expect(rule(".composer textarea")).toContain("padding: 8px;");
    expect(readFileSync(new URL("./lib/args.css", import.meta.url), "utf8")).toContain("padding: 8px;");
  });
  it("gives the chat one content width and the pages a wider one past 720px", () => {
    expect(px(rule(":root"), "--w-content")).toBe(1280);
    expect(px(rule(":root"), "--page-max")).toBe(1200);
    for (const sel of [".conv", ".composer", ".hello", ".empty"])
      expect([sel, rule(sel)]).toEqual([sel, expect.stringContaining("max-width: var(--w-content)")]);
    expect(rule(".page")).toContain("max-width: calc(var(--page-max) + 48px)");
  });
  it("gives every page one head: an 18px title, no hairline, its tabs in the page under it", () => {
    expect(rule(".head h1")).toContain("font: 600 18px/24px");
    expect(rule(".head")).not.toContain("border-bottom");
    const ph = readFileSync(new URL("./components/pagehead.css", import.meta.url), "utf8");
    expect(ph).toMatch(/\.page > \.ph-tabs \{[^}]*height: var\(--control-h\)/);
    const ses = readFileSync(new URL("./screens/sessions.css", import.meta.url), "utf8");
    expect(ses).toMatch(/\.sess-row \{[^}]*height: 52px/);
    const set = readFileSync(new URL("./screens/settings.css", import.meta.url), "utf8");
    expect(set).not.toMatch(/\.set-page \{[^}]*max-width/);
    expect(set).not.toContain('data-sec="servers"] { max-width');
    expect(set).toMatch(/\.set-nav h5 \{[^}]*height: 28px;[^}]*font-weight: 500/);
  });
  it("keeps chat text at a readable line length inside the wide column", () => {
    expect(app).toMatch(/\.md > :not\(pre\) \{ max-width: 7\dch; \}/);
    expect(rule(".you")).toMatch(/max-width: min\(88%, 7\dch\)/);
  });
  it("gives the Board the same width, its columns scrolling sideways inside it", () => {
    expect(app).not.toMatch(/--w-wide|\.page\.wide/);
    const board = readFileSync(new URL("./screens/board.tsx", import.meta.url), "utf8");
    expect(board).toContain('<section class="page bd" aria-label="Board">');
    const css = readFileSync(new URL("./screens/board.css", import.meta.url), "utf8");
    expect(css).toMatch(/\.bd-lanes \{[^}]*overflow-x: auto/);
  });
  it("leaves the empty palette's highlight to Sephiro (Zovaris/Sephiro#37)", () => {
    const pal = readFileSync(
      new URL("../node_modules/@zovaris/sephiro/dist/css/command-palette.css", import.meta.url),
      "utf8",
    );
    expect(pal).toMatch(/\.sph-palette__indicator\{[^}]*opacity:0/);
    expect(app).not.toMatch(/sph-palette__indicator/);
  });
});
