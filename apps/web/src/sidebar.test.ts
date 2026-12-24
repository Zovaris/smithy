import { describe, expect, it } from "vitest";

const fs = "node:fs";
const { readFileSync } = (await import(fs)) as { readFileSync: (u: URL, e: "utf8") => string };
// Whitespace runs collapse, so a check reads the same whether tidy wrapped the line or not.
const flat = (u: URL) => readFileSync(u, "utf8").replace(/\s+/g, " ");
const main = flat(new URL("./main.tsx", import.meta.url));
const list = flat(new URL("./components/sidesessions.tsx", import.meta.url));
const app =
  flat(new URL("./app.css", import.meta.url)) + flat(new URL("./components/sidesessions.css", import.meta.url));
const settings = flat(new URL("./screens/settings.css", import.meta.url));
const bar = flat(new URL("./components/shellbar.tsx", import.meta.url));
const rule = (sel: string) =>
  app.match(new RegExp(`(?:^|[}\\s])${sel.replace(/[.]/g, "\\.")}\\s*\\{([^}]*)\\}`, "m"))?.[1] ?? "";

describe("sidebar layout", () => {
  const side = main.slice(main.indexOf("function Sidebar("), main.indexOf("function App()"));
  it("is one 248px column: the strip with Search and the toggle, the server, New session, the pages, the sessions, Settings", () => {
    expect(rule(":root")).toContain("--side-w: 248px");
    const order = [
      'class="side-top"',
      'aria-keyshortcuts={MAC ? "Meta+K" : "Control+K"}',
      'aria-keyshortcuts="Alt+["',
      'class="srv-sw"',
      'class="newbtn"',
      '<nav class="nav" aria-label="Pages">',
      '<div class="side-list">',
      '<nav class="nav side-foot" aria-label="Settings">',
    ];
    const at = order.map((x) => side.indexOf(x));
    expect(at).not.toContain(-1);
    expect(at).toEqual([...at].sort((a, b) => a - b));
  });
  it("lists the pages as rows with their counts and keys: Decisions, Sessions, Stats, Projects, then More", () => {
    expect(side).toMatch(
      /\{row\("decisions"\)\} \{row\("sessions"\)\} \{row\("stats"\)\} <a href="#\/projects"[\s\S]*?<Suspense fallback=\{<span class="more-btn" \/>\}> <MoreMenu v=\{v\} onPalette=\{onPalette\} \/>/,
    );
    const link = flat(new URL("./components/navlink.tsx", import.meta.url));
    expect(link).toContain('<span class="nl">{i.label}</span>');
    expect(link).toContain('<span class={"n" + (wait ? " wait" : "")}>');
    expect(link).toContain('aria-keyshortcuts={"Alt+Shift+" + i.key}');
    expect(link).toMatch(/<span class="k" aria-hidden="true">\s*\{keys\("alt\+shift\+" \+ i\.key\)\}\s*<\/span>/);
    expect(app).toContain(".nav a:is(:hover, :focus-visible) .k { opacity: 1; }");
  });
  it("lists the bots over the sessions, a few of them, and leaves their conversations out of the sessions", () => {
    const at = side.indexOf("<SideBots");
    expect(at).toBeGreaterThan(side.indexOf('<div class="side-list">'));
    expect(at).toBeLessThan(side.indexOf("<SideSessions"));
    expect(main).toContain('lazy(() => import("./components/sidebots"))');
    const bots = flat(new URL("./components/sidebots.tsx", import.meta.url));
    expect(bots).toContain("bots.slice(0, SIDE_BOTS)");
    expect(bots).toContain("All {bots.length} bots");
    expect(list).toContain("!s.bot ||");
  });
  it("has no compact icon rail and no layout choice", () => {
    for (const gone of ["compact", "sidebarMode", "mark-top", "side-main", "SlideNav"])
      expect(main).not.toContain(gone);
    expect(app).not.toContain(".compact");
    expect(flat(new URL("./screens/settingsparts.tsx", import.meta.url))).not.toContain("set-sidebar");
    expect(flat(new URL("./components/palette.tsx", import.meta.url))).not.toContain("Sidebar: ");
  });
  it("phone: a bottom tab bar with labels, hidden from 760px, where the sidebar stays", () => {
    expect(flat(new URL("./components/tabbar.tsx", import.meta.url))).toContain(
      '<nav class="tabbar" aria-label="Pages">',
    );
    const css = flat(new URL("./components/tabbar.css", import.meta.url));
    expect(css).toMatch(/\.tabbar \{ display: grid;/);
    expect(css).toContain("@media (min-width: 760px) { .tabbar { display: none; } }");
  });
});

describe("header", () => {
  it("is one 44px sheet head: the view's name once, a slot for the page's tabs and controls, then the actions", () => {
    expect(rule(":root")).toContain("--head-h: 44px");
    expect(main.match(/<h1 /g)?.length).toBe(1);
    const head = main.slice(main.indexOf('<header class="head" data-tauri-drag-region>'), main.indexOf("</header>"));
    expect(head.indexOf("<h1 data-tauri-drag-region>{title}</h1>")).toBeLessThan(
      head.indexOf('<div class="head-slot" id="head-slot"'),
    );
    expect(head.indexOf('id="head-slot"')).toBeLessThan(head.indexOf("<Inbox />"));
    expect(main).not.toContain("meta-bar");
    expect(main).not.toContain('class="top"');
    const ph = flat(new URL("./components/pagehead.tsx", import.meta.url));
    expect(ph).toContain('document.getElementById("head-slot")');
    expect(ph).not.toContain("<h2>{title}</h2>");
    expect(ph).toContain('role="tablist"');
  });
  it("leaves the build out of the page header: it lives in Settings", () => {
    expect(main).not.toContain("brandline");
    expect(main).not.toContain("headerLine");
  });
  it("labels the diff chip and the Skills button on a phone", () => {
    expect(main).toContain('<span class="t3">changes</span>');
    expect(app).toContain('.pill[aria-haspopup="listbox"] .hide-s { display: inline; }');
  });
  it("Usage shows only usage (the sessions list is its own page); Tend says what its mode does", () => {
    const usage = flat(new URL("./screens/agents.tsx", import.meta.url));
    expect(usage).toContain('title="Stats"');
    expect(usage).toContain("<Spend />");
    for (const gone of ['title="Sessions"', "<Work />", 'title="Not set up"', "CLIs set up"])
      expect(usage).not.toContain(gone);
    const panel = flat(new URL("./components/panel.tsx", import.meta.url));
    expect(panel).toContain('class="hint tend-mode">{MODES.find((m) => m.id === l.mode)?.title}');
  });
  it("jumps with Alt+Shift+digit, leaving Alt+1 and Alt+2 to the split panes", () => {
    expect(main).toContain(
      'const p = e.shiftKey && NAV.find((x) => (x.key === "-" ? "Minus" : "Digit" + x.key) === e.code);',
    );
    const panes = flat(new URL("./features/split/panes.tsx", import.meta.url));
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
  it("leave the sidebar out; a page switch moves nothing in it, and the settings pill never slides under reduced motion", () => {
    expect(app).not.toContain("side-active");
    expect(rule(".side")).toContain("view-transition-name: none");
    expect(rule(".nav a")).not.toContain("transition");
    expect(app).not.toMatch(/\.nav a\[aria-current="page"\] \{[^}]*(box-shadow|ember)/);
    expect(app).not.toContain(".glide");
    expect(settings).toMatch(/\.slide\[data-moved\] > \.glide \{ transition: transform 0?\.2s/);
    expect(settings).toMatch(
      /prefers-reduced-motion: reduce\) \{ \.slide\[data-moved\] > \.glide \{ transition: none; \} \}/,
    );
    expect(app).toMatch(/::view-transition-old\(root\), ::view-transition-new\(root\)[^{]*\{ animation: none; \}/);
  });
  it("move only the main column: the old page goes at once, the new one fades in fast, no travel", () => {
    expect(app).toContain(".main { view-transition-name: main; }");
    expect(app).toContain("::view-transition-old(main) { display: none; }");
    expect(app).toMatch(
      /::view-transition-new\(main\) \{ animation: var\(--sph-motion-fast\) var\(--sph-ease-emphasis\) both fade; \}/,
    );
    expect(app).not.toMatch(/@keyframes vt-/);
  });
  it("panels open and close by their track over 180ms ease-out, contents fading in 120ms; still under reduced motion", () => {
    expect(app).toContain(
      "background: var(--t-bench, var(--t-side)); overflow: clip; transition: grid-template-columns var(--sph-motion-normal) var(--sph-ease-emphasis)",
    );
    expect(rule(".app > .side")).toContain("transition: opacity var(--sph-motion-fast) ease-out");
    expect(rule(".app.collapsed > .side")).toContain("visibility 0s var(--sph-motion-normal)");
    expect(app).toMatch(
      /prefers-reduced-motion: reduce\) \{\s*\*, \*::before, \*::after \{ animation: none !important; transition: none !important; \}/,
    );
  });
});

describe("session switch", () => {
  it("fades only the message list, briefly", () => {
    expect(app).toMatch(/\.conv \{ animation: fade 0?\.1s ease-out; \}/);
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
    expect(list).toMatch(/notifyUndo\(\s*"Archived"/);
  });
});

describe("session list", () => {
  it("loads after the first paint; its heading holds the count and a filter that opens on demand", () => {
    expect(main).toContain('lazy(() => import("./components/sidesessions"))');
    expect(list).toMatch(/\{arch \? "Archived" : "Sessions"\}\s*<span class="mono">\{shown\.length\}<\/span>/);
    expect(list).toContain('label="Filter sessions" aria-pressed={find || !!q}');
    expect(list).toMatch(/\(find \|\| q\) && \(\s*<input class="sfind" type="search" aria-label="Filter sessions"/);
  });
  it("groups by project, running ones first, one line each with a square mark and the age, and names the mark", () => {
    expect(list).toContain("projectGroups(shown)");
    expect(list).not.toContain("@Working");
    expect(list).toContain("aria-expanded={open}");
    expect(list).toContain('<span class="age"');
    expect(flat(new URL("./components/ui.tsx", import.meta.url))).toContain("title={w}");
    expect(rule(".st::before")).toMatch(/width: 7px; height: 7px;[^}]*border-radius: 1px/);
    expect(app).toMatch(/\.side \.st\.run::before \{[^}]*animation: ember-pulse 1\.6s ease-in-out infinite/);
  });
});

describe("panel toggles", () => {
  it("the sidebar's sits in the sidebar while it is open and leads the sheet head while hidden; the side panel's ends the head", () => {
    const side = main.slice(main.indexOf("function Sidebar("), main.indexOf("function App()"));
    expect(side).toContain('className="side-toggle" label="Hide sidebar"');
    const head = main.slice(main.indexOf('<header class="head" data-tauri-drag-region>'), main.indexOf("</header>"));
    expect(head).toMatch(/\{collapsed && \(\s*<IconButton size="sm" className="side-toggle" label="Show sidebar"/);
    expect(head.indexOf("side-toggle")).toBeLessThan(head.indexOf("<h1 data-tauri-drag-region>"));
    expect(head.lastIndexOf("rail-toggle")).toBeGreaterThan(head.indexOf("<Inbox"));
    expect(head).not.toContain("clock");
    expect(main).toContain('aria-keyshortcuts="Alt+["');
    expect(main).toContain('aria-keyshortcuts="Alt+]"');
    expect(rule(".head .rail-toggle svg")).toContain("scaleX(-1)");
    expect(rule(".head .rail-toggle")).not.toContain("transform");
  });
  it("are plain icon buttons like their neighbours: never a fill", () => {
    expect(app).toContain(":is(.head, .side) :is(.side-toggle, .rail-toggle) { color: var(--t-text-2); }");
  });
});

describe("the sheet", () => {
  it("is the one solid surface, 6px from the window edge, its corner concentric with the window's", () => {
    expect(rule(":root")).toContain("--sheet-gap: 6px");
    expect(rule(":root")).toContain("--sheet-r: var(--radius-lg)");
    expect(app).toMatch(
      /\.main \{ grid-area: 1 \/ 2; margin: var\(--sheet-gap\) var\(--sheet-gap\) 0 0; border: 1px solid var\(--t-line-strong\); border-radius: var\(--sheet-r\);/,
    );
    const tb = flat(new URL("./lib/titlebar.css", import.meta.url));
    expect(tb).toContain("--sheet-r: max(var(--radius-sm), calc(var(--win-r, 16px) - var(--sheet-gap)))");
    expect(flat(new URL("./lib/target.ts", import.meta.url))).toContain('style.setProperty("--win-r", r + "px")');
  });
  it("sits on the bench: the app's own background, the glass tint when the shell has one", () => {
    expect(app).toMatch(
      /\.app \{ grid-template-columns: var\(--side-w\) minmax\(0, 1fr\); grid-template-rows: minmax\(0, 1fr\) var\(--bar-h\); background: var\(--t-bench, var\(--t-side\)\);/,
    );
  });
});

describe("status bar", () => {
  it("is one 26px line under the window: state, the view's keys, limits and spend", () => {
    expect(rule(":root")).toContain("--bar-h: 26px");
    expect(main).toContain('lazy(() => import("./components/shellbar"))');
    const order = [
      'role="status"',
      "<ServiceSwitches />",
      "{working} working",
      "{waiting} need you",
      "barKeys(view)",
      "limited until",
      'className="use-pop"',
      "<UsageMenu agents={as} old={old} />",
      "today </span>",
    ];
    const at = order.map((x) => bar.indexOf(x));
    expect(at).not.toContain(-1);
    expect(at).toEqual([...at].sort((a, b) => a - b));
  });
  it("shows a limit only from a report and the spend only from the daemon's budget", () => {
    expect(flat(new URL("./components/limits.tsx", import.meta.url))).toContain(
      'getJSON<{ agents: AgentLimits[] }>("/v1/usage/limits")',
    );
    expect(bar).toContain("usageAgents(old ? undefined : lim, store.limits, now)");
    expect(flat(new URL("./components/limits.tsx", import.meta.url))).toContain(
      "No limit data: ${agentName(a.agent)} has not reported a plan limit to smithy.",
    );
    expect(bar).toContain("loadBudget()");
    expect(bar).toMatch(/\{b && \(?\s*<span/);
  });
});

describe("Appearance theme chips", () => {
  const set = flat(new URL("./screens/settings.css", import.meta.url));
  it("are 32px controls, five to a row, never stretched with the row", () => {
    const grid = /(?:^|\s)\.themes \{([^}]*)\}/.exec(set)?.[1] ?? "";
    for (const d of [
      "grid-template-columns: repeat(5, minmax(0, 1fr))",
      "grid-auto-rows: max-content",
      "align-content: start",
      "align-self: stretch",
      "width: 100%",
    ])
      expect(grid).toContain(d);
    expect(/(?:^|\s)\.theme \{([^}]*)\}/.exec(set)?.[1] ?? "").toContain("height: var(--control-h)");
    expect(set).not.toContain(".tile");
  });
});
