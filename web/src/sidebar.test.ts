import { describe, expect, it } from "vitest";

const fs = "node:fs";
const { readFileSync } = (await import(fs)) as { readFileSync: (u: URL, e: "utf8") => string };
const main = readFileSync(new URL("./main.tsx", import.meta.url), "utf8");
const list = readFileSync(new URL("./components/sidesessions.tsx", import.meta.url), "utf8");
const app = readFileSync(new URL("./app.css", import.meta.url), "utf8") + readFileSync(new URL("./components/sidesessions.css", import.meta.url), "utf8");
const rule = (sel: string) => app.match(new RegExp(`(?:^|[}\\s])${sel.replace(/[.]/g, "\\.")}\\s*\\{([^}]*)\\}`, "m"))?.[1] ?? "";

describe("sidebar layout", () => {
  it("full: few rows, the server with Search and a floating Pages menu, New session, waiting decisions, then the list", () => {
    const full = main.slice(main.indexOf("const full ="));
    expect(full).toMatch(/^const full = <>\{top\}\{newBtn\}\{waiting\}\{list\}\{foot\}<\/>;/);
    const top = main.slice(main.indexOf('<div class="side-top">'), main.indexOf("const waiting"));
    expect(top).toContain('aria-keyshortcuts="Meta+K"');
    expect(top).toContain('items={NAV.filter((i) => i.id !== "settings")} pending={pending} icon');
    expect(main).toContain("const waiting = pending > 0 &&");
    expect(main.slice(main.indexOf("const foot ="))).toMatch(/^const foot = \(\s*<div class="foot">\s*\{!compact && proj\}/);
  });
  it("compact: a 72px rail whose links show their labels, Work then More, beside the session list", () => {
    expect(app).toMatch(/\.side\.compact \{[^}]*grid-template-columns: 72px/);
    expect(app).not.toMatch(/\.compact \.nav \.nl \{[^}]*clip-path/);
    expect(readFileSync(new URL("./components/navlink.tsx", import.meta.url), "utf8")).toContain('<span class="nl">{i.label}</span>');
    expect(main).toContain('{GROUPS[0].items.map((i) => <NavLink i={i} v={v} pending={pending} />)}');
    expect(main).toContain('<MoreMenu v={v} onPalette={onPalette} />');
  });
  it("phone: a bottom tab bar with labels, hidden from 760px, where the sidebar stays", () => {
    expect(readFileSync(new URL("./components/tabbar.tsx", import.meta.url), "utf8")).toContain('<nav class="tabbar" aria-label="Pages">');
    const css = readFileSync(new URL("./components/tabbar.css", import.meta.url), "utf8");
    expect(css).toMatch(/\.tabbar \{ display: grid;/);
    expect(css).toContain("@media (min-width: 760px) { .tabbar { display: none; } }");
  });
});

describe("header", () => {
  it("leaves the build out of the page header: it lives in Settings", () => {
    expect(main).not.toContain("brandline");
    expect(main).not.toContain("headerLine");
  });
  it("labels the diff chip and the Skills button on a phone", () => {
    expect(main).toContain('<span class="t3">changes</span>');
    expect(app).toContain('.pill[aria-haspopup="listbox"] .hide-s { display: inline; }');
  });
  it("Usage shows only usage (the sessions list is its own page); Tend says what its mode does", () => {
    const usage = readFileSync(new URL("./screens/agents.tsx", import.meta.url), "utf8");
    expect(usage).toContain('title="Stats"');
    expect(usage).toContain("<Spend />");
    for (const gone of ['title="Sessions"', "<Work />", 'title="Not set up"', "CLIs set up"]) expect(usage).not.toContain(gone);
    const panel = readFileSync(new URL("./components/panel.tsx", import.meta.url), "utf8");
    expect(panel).toContain('class="hint tend-mode">{MODES.find((m) => m.id === l.mode)?.title}');
  });
  it("jumps with Alt+Shift+digit, leaving Alt+1 and Alt+2 to the split panes", () => {
    expect(main).toContain('const p = e.shiftKey && NAV.find((x) => "Digit" + x.key === e.code);');
    const panes = readFileSync(new URL("./features/split/panes.tsx", import.meta.url), "utf8");
    expect(panes).toContain("e.shiftKey ||");
  });
  it("shows the side panel only in a session", () => {
    expect(main).toContain("const rail = !!s;");
  });
  it("scrolls only the session list", () => {
    expect(rule(".side")).toContain("overflow: hidden");
    expect(rule(".side-list")).toContain("overflow: auto");
  });
});

describe("view transitions", () => {
  it("leave the sidebar out; its one pill slides, never under reduced motion", () => {
    expect(app).not.toContain("side-active");
    expect(rule(".side")).toContain("view-transition-name: none");
    expect(rule(".nav a")).not.toContain("transition");
    expect(app).not.toMatch(/\.nav a\[aria-current="page"\] \{[^}]*(box-shadow|ember)/);
    expect(app).toMatch(/\.slide\[data-moved\] > \.glide \{ transition: transform \.2s/);
    expect(app).toMatch(/prefers-reduced-motion: reduce\) \{ \.slide\[data-moved\] > \.glide \{ transition: none; \} \}/);
    expect(app).toMatch(/::view-transition-old\(root\), ::view-transition-new\(root\)[^{]*\{ animation: none; \}/);
  });
  it("move only the main column: the old page goes at once, the new one fades in fast, no travel", () => {
    expect(app).toContain(".main { view-transition-name: main; }");
    expect(app).toContain("::view-transition-old(main) { display: none; }");
    expect(app).toMatch(/::view-transition-new\(main\) \{ animation: var\(--sph-motion-fast\) var\(--sph-ease-emphasis\) both fade; \}/);
    expect(app).not.toMatch(/@keyframes vt-/);
  });
  it("panels open with transform and opacity only, the grid track never animates", () => {
    expect(app).not.toMatch(/transition:[^;]*grid-template-columns/);
    expect(rule(".app.collapsed > .side")).toContain("transition: none");
  });
});

describe("session switch", () => {
  it("fades only the message list, briefly", () => {
    expect(app).toMatch(/\.conv \{ animation: fade \.1s ease-out; \}/);
  });
});

describe("archive button", () => {
  it("is an icon button with a tooltip and the session's name", () => {
    expect(list).toContain('<I n="archive"');
    expect(list).toContain('title={s.archived ? "Unarchive" : "Archive"}');
    expect(list).toContain('label={(s.archived ? "Unarchive " : "Archive ") + s.title}');
  });
  it("shows on hover or focus beside the text, never over it, always on touch", () => {
    expect(app).toMatch(/\.sessrow:hover \.arch, \.sessrow:focus-within \.arch \{[^}]*opacity: 1/);
    expect(app).not.toMatch(/\.sessrow:hover \.age[^{]*\{[^}]*(visibility: hidden|display: none)/);
    expect(app).toMatch(/\.sessrow:hover \.sess, \.sessrow:focus-within \.sess \{ padding-right: 40px; \}/);
    expect(app).toMatch(/@media \(hover: none\) \{[^}]*\.sessrow \.arch \{[^}]*opacity: 1/);
    expect(rule(".sessrow .arch:hover")).toContain("var(--t-raised)");
  });
  it("offers Undo in a toast after archiving", () => {
    expect(list).toContain('notifyUndo("Archived"');
  });
});

describe("session list", () => {
  it("loads after the first paint, with a filter once there are a few sessions", () => {
    expect(main).toContain('lazy(() => import("./components/sidesessions"))');
    expect(list).toMatch(/all\.length > 5 \|\| q\) && \(\s*<input class="sfind" type="search" aria-label="Filter sessions"/);
  });
  it("folds Working above Idle, the idle ones under their project, one line each with the age, and names the status mark", () => {
    expect(list).toContain("projectGroups(idle)");
    expect(list.indexOf("WORKING, n: busy.length")).toBeLessThan(list.indexOf("IDLE, n: idle.length"));
    expect(list).toContain('aria-expanded={open}');
    expect(list).toContain('<span class="age"');
    expect(readFileSync(new URL("./components/ui.tsx", import.meta.url), "utf8")).toContain('title={w}');
  });
});

describe("panel toggles", () => {
  it("sit as a mirrored pair at the outer ends of the header", () => {
    const bar = main.slice(main.indexOf('<div class="meta-bar" data-tauri-drag-region>'), main.indexOf("{center}"));
    expect(bar.indexOf("side-toggle")).toBeGreaterThan(-1);
    expect(bar.indexOf("side-toggle")).toBeLessThan(bar.indexOf("<h1 data-tauri-drag-region>"));
    expect(bar.lastIndexOf("rail-toggle")).toBeGreaterThan(bar.indexOf("<Inbox"));
    expect(bar).not.toContain("clock");
    expect(main).toContain('aria-keyshortcuts="Alt+["');
    expect(main).toContain('aria-keyshortcuts="Alt+]"');
    expect(rule(".meta-bar .rail-toggle svg")).toContain("scaleX(-1)");
    expect(rule(".meta-bar .rail-toggle")).not.toContain("transform");
  });
  it("are 32px icon buttons like their neighbours: open is a slightly stronger icon, never a fill", () => {
    const esc = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    const at = (sel: string) => new RegExp(`(?:^|\\n)${esc(sel)} \\{([^}]*)\\}`).exec(app)?.[1] ?? "";
    const both = at(".meta-bar :is(.side-toggle, .rail-toggle)");
    expect(both).toContain("width: var(--control-h)");
    expect(both).toContain("height: var(--control-h)");
    expect(both).toContain("color: var(--t-text-3)");
    expect(both).not.toContain("background");
    const on = at('.meta-bar [aria-pressed="true"]:is(.side-toggle, .rail-toggle)');
    expect(on).toContain("color: var(--t-text-2)");
    expect(on).not.toContain("background");
  });
  it("keep the layout choice out of the sidebar footer", () => {
    const foot = main.slice(main.indexOf("const foot ="), main.indexOf("const head ="));
    expect(foot).not.toContain("sidebar");
    expect(main).not.toContain("Collapse sidebar");
  });
});

describe("Appearance theme cards", () => {
  const set = readFileSync(new URL("./screens/settings.css", import.meta.url), "utf8");
  it("size to their content in an even grid instead of stretching with the row", () => {
    const grid = /\n\.tiles \{([^}]*)\}/.exec(set)?.[1] ?? "";
    expect(grid).toContain("grid-auto-rows: max-content");
    expect(grid).toContain("align-content: start");
    expect(grid).toContain("align-self: stretch");
    expect(grid).toContain("width: 100%");
  });
});
