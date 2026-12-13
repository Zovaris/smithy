import { describe, expect, it } from "vitest";
import { bare } from "./lib/memory";
import { decisionHint } from "./components/palette";
import type { Dec, Sess } from "./lib/store";

const fs = "node:fs";
const { readFileSync } = (await import(fs)) as { readFileSync: (u: URL, e: "utf8") => string };
// Whitespace runs collapse, so a check reads the same whether tidy wrapped the line or not.
const src = (p: string) => readFileSync(new URL(p, import.meta.url), "utf8").replace(/\s+/g, " ");

describe("memory toolbar", () => {
  const none = { project: "", scope: "" as const, q: "" };
  it("is bare with nothing kept, nothing proposed and no filter", () => {
    expect(bare(0, 0, none)).toBe(true);
  });
  it("keeps the filters once there is something to filter or a filter is set", () => {
    expect(bare(1, 0, none)).toBe(false);
    expect(bare(0, 2, none)).toBe(false);
    expect(bare(0, 0, { ...none, q: "pnpm" })).toBe(false);
    expect(bare(0, 0, { ...none, scope: "user" })).toBe(false);
  });
});

describe("palette decisions", () => {
  const s = { id: "s1", title: "refactor the router" } as Sess;
  const d = (session: string): Dec => ({
    id: "d",
    session,
    question: "Commit?",
    options: ["commit", "not yet"],
    asked: "",
  });
  it("names the session so equal questions can be told apart", () => {
    expect(decisionHint(d("s1"), [s])).toBe("refactor the router · commit · not yet");
  });
  it("falls back to the options alone", () => {
    expect(decisionHint(d("gone"), [s])).toBe("commit · not yet");
  });
});

describe("Fitts targets", () => {
  it("the composer's send and stop are at least 32px", () => {
    expect(src("./app.css")).toMatch(/:root:root :is\(\.sph-icon-button[^)]*\) \{ width: var\(--control-h\)/);
  });
  it("one Stop per session view: the composer's, not a second one in the header", () => {
    expect(src("./main.tsx")).not.toContain(">Stop<Kbd");
  });
});

describe("feedback after an action is a toast, never content pushed above the page", () => {
  it("settings saves toast and insert nothing above the rows", () => {
    const t = src("./screens/setup.tsx");
    expect(t).toContain("notify(m)");
    expect(t).not.toMatch(/\{msg && <Notice/);
    expect(t).not.toContain('variant="success"');
  });
  it("memory and slash-command notes toast too", () => {
    expect(src("./screens/memory.tsx")).not.toContain('variant="success"');
    expect(src("./main.tsx")).not.toContain('class="t3 note"');
  });
  it("settings rows are titled by label, with the key beside on a search only", () => {
    const t = src("./screens/settingsparts.tsx");
    expect(t).toContain("{titleOf(r)}");
    expect(t).toContain('configKey: id === "filter" ? r.key : undefined');
  });
});

describe("usage page", () => {
  it("is usage only: spend and cap, stats, lifetime; no session or agent lists", () => {
    const t = src("./screens/agents.tsx");
    expect(t.indexOf("<Spend />")).toBeLessThan(t.indexOf('title="Stats"'));
    expect(t).not.toContain("groupAgents");
  });
});

describe("/btw pane", () => {
  it("takes the side panel's column instead of adding a third one", () => {
    expect(src("./features/chat/btw.css")).toMatch(
      /min-width: 1280px[^}]*html\.btw-on \.app\.with-rail \{ margin-right: 0; \}[^}]*html\.btw-on \.app\.with-rail > \.rail:not\(\.sheet\) \{ visibility: hidden/s,
    );
  });
  it("offers no Add to session for a failed answer", () => {
    expect(src("./features/chat/btw.tsx")).toMatch(/\{!it\.err && \(?\s*<Button/);
  });
});
