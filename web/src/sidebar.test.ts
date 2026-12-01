import { describe, expect, it } from "vitest";

const fs = "node:fs";
const { readFileSync } = (await import(fs)) as { readFileSync: (u: URL, e: "utf8") => string };
const main = readFileSync(new URL("./main.tsx", import.meta.url), "utf8");
const app = readFileSync(new URL("./app.css", import.meta.url), "utf8");
const rule = (sel: string) => app.match(new RegExp(`(?:^|[}\\s])${sel.replace(/[.]/g, "\\.")}\\s*\\{([^}]*)\\}`, "m"))?.[1] ?? "";

describe("sidebar layout", () => {
  it("full: pages right under New session, above the session list", () => {
    const full = main.slice(main.indexOf("const full ="));
    const at = (x: string) => full.indexOf(x);
    expect(at("{newBtn}")).toBeGreaterThan(-1);
    expect(at("{newBtn}")).toBeLessThan(at("{pages}"));
    expect(at("{pages}")).toBeLessThan(at("{list}"));
  });
  it("compact: a 48px icon rail with labelled links beside the session list", () => {
    expect(app).toMatch(/\.side\.compact \{[^}]*grid-template-columns: 48px/);
    expect(main).toContain('aria-label={p.label}');
    expect(main).toContain('title={p.label');
  });
  it("scrolls only the session list", () => {
    expect(rule(".side")).toContain("overflow: hidden");
    expect(rule(".side-list")).toContain("overflow: auto");
  });
});

describe("view transitions", () => {
  it("leave the sidebar out and switch its highlight at once", () => {
    expect(app).not.toContain("side-active");
    expect(rule(".side")).toContain("view-transition-name: none");
    expect(rule(".nav a")).not.toContain("transition");
    expect(app).toMatch(/::view-transition-old\(root\), ::view-transition-new\(root\) \{ animation: none; \}/);
  });
  it("only crossfade the main column, without movement", () => {
    expect(app).toContain(".main { view-transition-name: main; }");
    expect(app).not.toMatch(/@keyframes vt-[a-z]+ \{[^}]*transform/);
  });
});

describe("session switch", () => {
  it("fades only the message list, briefly", () => {
    expect(app).toMatch(/\.conv \{ animation: fade \.1s ease-out; \}/);
  });
});
