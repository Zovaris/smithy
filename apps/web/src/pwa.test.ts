import { describe, expect, it } from "vitest";
import html from "../index.html?raw";
import manifest from "../public/manifest.webmanifest?raw";
import sw from "../public/sw.js?raw";

const PUBLIC = Object.keys(import.meta.glob("../public/*"));

type Listener = (e: any) => void;
function loadSW(at = "https://h/sw.js") {
  const on: Record<string, Listener> = {};
  const self = { addEventListener: (t: string, f: Listener) => (on[t] = f), location: { origin: new URL(at).origin, href: at }, skipWaiting: () => {}, clients: { claim: () => {} } };
  const pending = () => new Promise(() => {});
  const caches = { match: pending, open: pending, keys: pending };
  new Function("self", "caches", "fetch", sw)(self, caches, pending);
  const handles = (url: string, method = "GET", mode = "cors") => {
    let hit = false;
    on.fetch({ request: { url, method, mode }, respondWith: () => (hit = true) });
    return hit;
  };
  return { on, handles };
}

describe("service worker", () => {
  it("serves the shell offline but never touches API calls, tokens or other origins", () => {
    const { handles } = loadSW();
    expect(handles("https://h/", "GET", "navigate")).toBe(true);
    expect(handles("https://h/board", "GET", "navigate")).toBe(true);
    expect(handles("https://h/assets/index-abc.js")).toBe(true);
    expect(handles("https://h/v1/state")).toBe(false);
    expect(handles("https://h/v1/sessions?token=x")).toBe(false);
    expect(handles("https://h/assets/x.js?token=x")).toBe(false);
    expect(handles("https://h/assets/x.js", "POST")).toBe(false);
    expect(handles("https://other/assets/x.js")).toBe(false);
  });
  it("works from any folder the detached PWA is hosted in, and only there", () => {
    const { handles } = loadSW("https://pages.example/smithy/sw.js");
    expect(handles("https://pages.example/smithy/", "GET", "navigate")).toBe(true);
    expect(handles("https://pages.example/smithy/assets/index-abc.js")).toBe(true);
    expect(handles("https://pages.example/smithy/icon-192.png")).toBe(true);
    expect(handles("https://pages.example/other/assets/x.js")).toBe(false);
    expect(handles("https://box.ts.net/v1/state")).toBe(false);
  });
});

describe("manifest and metadata", () => {
  it("makes the web installable", () => {
    const m = JSON.parse(manifest);
    expect(m.name).toBe("smithy");
    expect(m.start_url).toBe("./");
    expect(m.scope).toBe("./");
    expect(m.display).toBe("standalone");
    const sizes = m.icons.filter((i: any) => i.type === "image/png").map((i: any) => i.sizes);
    expect(sizes).toEqual(expect.arrayContaining(["192x192", "512x512"]));
    for (const i of m.icons) expect(PUBLIC).toContain("../public/" + i.src.replace(/^\.\//, ""));
  });
  it("index.html links icon, manifest and iOS tags", () => {
    const h = html;
    for (const s of ['rel="icon"', 'rel="manifest"', 'rel="apple-touch-icon"', 'name="description"', 'property="og:title"', 'name="apple-mobile-web-app-capable"', 'name="theme-color"'])
      expect(h).toContain(s);
  });
});

import favicon from "../public/favicon.svg?raw";
import icons from "./components/icons.tsx?raw";

describe("anvil mark", () => {
  it("is the horned anvil with an ember billet, in the app and the favicon", () => {
    expect(icons).toMatch(/the anvil/);
    expect(icons).not.toMatch(/Array\(25\)|Flame/);
    expect(icons).toMatch(/<rect class="h"/);
    expect(favicon).not.toContain("<circle");
    const billet = favicon.match(/class="e"/g) ?? [];
    expect(billet.length).toBeGreaterThan(0);
  });
  it("draws the favicon on the crisp 16 grid, horn to base, light and dark", () => {
    expect(favicon).toContain('viewBox="0 0 16 16"');
    expect(favicon).toContain('shape-rendering="crispEdges"');
    expect(favicon).toMatch(/prefers-color-scheme: ?dark/);
    const r = [...favicon.matchAll(/x="(\d+)" y="(\d+)" width="(\d+)" height="(\d+)"/g)].map((m) => m.slice(1).map(Number));
    expect(Math.min(...r.map(([x]) => x))).toBe(0);
    expect(Math.max(...r.map(([x, , w]) => x + w))).toBe(16);
    expect(Math.max(...r.map(([, y, , h]) => y + h))).toBeGreaterThan(14);
  });
  it("makes returning browsers fetch the new icons", () => {
    expect(sw).toMatch(/const CACHE = "smithy-shell-v(7|\d\d)/);
  });
});

describe("service worker push", () => {
  type Win = { url: string; navigate: (u: string) => Promise<unknown>; focus: () => Promise<unknown> };
  function pushSW(windows: Win[] = []) {
    const on: Record<string, Listener> = {};
    const shown: { title: string; opts: any }[] = [];
    const opened: string[] = [];
    const self = {
      addEventListener: (t: string, f: Listener) => (on[t] = f),
      location: { origin: "https://h", href: "https://h/sw.js" },
      skipWaiting: () => {},
      registration: { showNotification: (title: string, opts: any) => (shown.push({ title, opts }), Promise.resolve()) },
      clients: { claim: () => {}, matchAll: () => Promise.resolve(windows), openWindow: (u: string) => (opened.push(u), Promise.resolve()) },
    };
    const pending = () => new Promise(() => {});
    new Function("self", "caches", "fetch", sw)(self, { match: pending, open: pending, keys: pending }, pending);
    const run = async (t: string, e: any) => {
      let p: Promise<unknown> = Promise.resolve();
      on[t]({ ...e, waitUntil: (x: Promise<unknown>) => (p = x) });
      await p;
    };
    return { run, shown, opened };
  }
  const data = (d: object) => ({ data: { json: () => d } });

  it("shows the title with the server name and opens the decisions on click", async () => {
    const { run, shown, opened } = pushSW();
    await run("push", data({ server: "box", kind: "decision", title: "Decision needed", session: "b/i", decision: "decide:b/i/1", tag: "t1" }));
    expect(shown[0].title).toBe("Decision needed · box");
    expect(shown[0].opts.tag).toBe("t1");
    await run("notificationclick", { notification: { close: () => {}, data: shown[0].opts.data } });
    expect(opened).toEqual(["https://h/#/decisions"]);
  });

  it("opens a session's note on its session, in a window already open", async () => {
    const went: string[] = [];
    const w: Win = { url: "https://h/#/stats", focus: () => Promise.resolve(w), navigate: (u) => (went.push(u), Promise.resolve(w)) };
    const { run, shown, opened } = pushSW([w]);
    await run("push", data({ kind: "ci_red", title: "CI red · x", session: "b/i" }));
    await run("notificationclick", { notification: { close: () => {}, data: shown[0].opts.data } });
    expect(went).toEqual(["https://h/#/s/b%2Fi"]);
    expect(opened).toEqual([]);
  });

  it("still shows something for a push it cannot read", async () => {
    const { run, shown } = pushSW();
    await run("push", { data: { json: () => { throw new Error("x"); } } });
    expect(shown[0].title).toBe("smithy");
  });
});
