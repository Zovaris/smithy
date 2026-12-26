import { describe, expect, it } from "vitest";
import html from "../index.html?raw";
import manifest from "../public/manifest.webmanifest?raw";
import sw from "../public/sw.js?raw";

const PUBLIC = Object.keys(import.meta.glob("../public/*"));

type Listener = (e: any) => void;
function loadSW(at = "https://h/sw.js") {
  const on: Record<string, Listener> = {};
  const self = {
    addEventListener: (t: string, f: Listener) => (on[t] = f),
    location: { origin: new URL(at).origin, href: at },
    skipWaiting: () => {},
    clients: { claim: () => {} },
  };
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

describe("service worker cache", () => {
  it("drops an old build's files when the page is another build's", async () => {
    const at = (p: string) => "https://h/" + p;
    const kept = new Map<string, Response>([
      [at("assets/old.js"), new Response("")],
      [at("assets/both.js"), new Response("")],
    ]);
    const key = (r: any) => new URL(r.url ?? r, "https://h/").href;
    const cache = {
      match: async (r: any) => kept.get(key(r))?.clone(),
      keys: async () => [...kept.keys()].map((url) => ({ url })),
      delete: async (r: any) => kept.delete(key(r)),
      put: async (r: any, x: Response) => void kept.set(key(r), x),
    };
    const on: Record<string, Listener> = {};
    const self = {
      addEventListener: (t: string, f: Listener) => (on[t] = f),
      location: { origin: "https://h", href: at("sw.js") },
    };
    let page = "assets/old.js assets/both.js";
    new Function("self", "caches", "fetch", sw)(self, { open: async () => cache }, async () => new Response(page));
    const visit = async () => {
      let saved: Promise<unknown> = Promise.resolve(),
        shown: Promise<unknown> = saved;
      on.fetch({
        request: { url: at(""), method: "GET", mode: "navigate" },
        respondWith: (p: Promise<unknown>) => (shown = p),
        waitUntil: (p: Promise<unknown>) => (saved = p),
      });
      await shown;
      await saved;
    };
    await visit();
    await visit();
    expect([...kept.keys()].sort()).toEqual([at(""), at("assets/both.js"), at("assets/old.js")]);
    page = "assets/new.js assets/both.js";
    await visit();
    expect([...kept.keys()].sort()).toEqual([at(""), at("assets/both.js")]);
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
    for (const s of [
      'rel="icon"',
      'rel="manifest"',
      'rel="apple-touch-icon"',
      'name="description"',
      'property="og:title"',
      'name="apple-mobile-web-app-capable"',
      'name="theme-color"',
    ])
      expect(h).toContain(s);
  });
});

import favicon from "../public/favicon.svg?raw";
import icons from "./components/mark.tsx?raw";

describe("mark", () => {
  const paths = [
    '<path d="M1 4h6l12 12L31 4h4v6L23 22l4 4h7v6H2v-6h8l4-4L1 10z" />',
    '<path d="m18 0 5 5-5 5-5-5z" />',
  ];
  it("is the smithy-web mark, one colour, in the app", () => {
    for (const p of paths) expect(icons).toContain(p);
    expect(icons).toContain('viewBox="0 0 36 36" fill="#ff7b40"');
    expect(icons).not.toMatch(/Array\(25\)|Flame/);
  });
  it("is the same mark as the favicon", () => {
    expect(favicon).toContain('viewBox="0 0 36 36"');
    expect(favicon).toContain('fill="#ff7b40"');
    for (const p of paths) expect(favicon).toContain(p.replace(" />", "/>"));
  });
  it("makes returning browsers fetch the new icons", () => {
    expect(Number(sw.match(/const CACHE = "smithy-shell-v(\d+)"/)?.[1])).toBeGreaterThanOrEqual(8);
  });
});

describe("service worker push", () => {
  type Win = {
    url: string;
    focused?: boolean;
    navigate: (u: string) => Promise<unknown>;
    focus: () => Promise<unknown>;
  };
  function pushSW(windows: Win[] = [], userAgent = "Chrome/143 AppleWebKit/537.36") {
    const on: Record<string, Listener> = {};
    const shown: { title: string; opts: any }[] = [];
    const opened: string[] = [];
    const closed: string[] = [];
    const self = {
      navigator: { userAgent },
      addEventListener: (t: string, f: Listener) => (on[t] = f),
      location: { origin: "https://h", href: "https://h/sw.js" },
      skipWaiting: () => {},
      registration: {
        showNotification: (title: string, opts: any) => (shown.push({ title, opts }), Promise.resolve()),
        getNotifications: ({ tag }: any) =>
          Promise.resolve(shown.filter((n) => n.opts.tag === tag).map((n) => ({ close: () => closed.push(n.title) }))),
      },
      clients: {
        claim: () => {},
        matchAll: () => Promise.resolve(windows),
        openWindow: (u: string) => (opened.push(u), Promise.resolve()),
      },
    };
    const pending = () => new Promise(() => {});
    new Function("self", "caches", "fetch", sw)(self, { match: pending, open: pending, keys: pending }, pending);
    const run = async (t: string, e: any) => {
      let p: Promise<unknown> = Promise.resolve();
      on[t]({ ...e, waitUntil: (x: Promise<unknown>) => (p = x) });
      await p;
    };
    return { run, shown, opened, closed };
  }
  const data = (d: object) => ({ data: { json: () => d } });

  it("shows the title with the server name and opens the decisions on click", async () => {
    const { run, shown, opened } = pushSW();
    await run(
      "push",
      data({
        server: "box",
        kind: "decision",
        title: "Decision needed",
        session: "b/i",
        decision: "decide:b/i/1",
        tag: "t1",
      }),
    );
    expect(shown[0].title).toBe("Decision needed · box");
    expect(shown[0].opts.tag).toBe("t1");
    await run("notificationclick", { notification: { close: () => {}, data: shown[0].opts.data } });
    expect(opened).toEqual(["https://h/#/decisions"]);
  });

  it("opens a session's note on its session, in a window already open", async () => {
    const went: string[] = [];
    const w: Win = {
      url: "https://h/#/stats",
      focus: () => Promise.resolve(w),
      navigate: (u) => (went.push(u), Promise.resolve(w)),
    };
    const { run, shown, opened } = pushSW([w]);
    await run("push", data({ kind: "ci_red", title: "CI red · x", session: "b/i" }));
    await run("notificationclick", { notification: { close: () => {}, data: shown[0].opts.data } });
    expect(went).toEqual(["https://h/#/s/b%2Fi"]);
    expect(opened).toEqual([]);
  });

  it("leaves it to the page you are looking at, and the sound to one that is open", async () => {
    const win = (focused: boolean) => ({ url: "https://h/", focused }) as Win;
    const d = data({ kind: "decision", title: "Decision needed", tag: "t1" });
    const front = pushSW([win(false), win(true)]);
    await front.run("push", d);
    expect(front.shown).toEqual([]);
    const behind = pushSW([win(false)]);
    await behind.run("push", d);
    expect(behind.shown[0].opts.silent).toBe(true);
    const none = pushSW();
    await none.run("push", d);
    expect(none.shown[0].opts.silent).toBe(false);
    // Safari ends a subscription whose push shows nothing.
    const safari = pushSW([win(true)], "AppleWebKit/605.1.15 Version/26.0 Safari/605.1.15");
    await safari.run("push", d);
    expect([safari.shown.length, safari.closed.length]).toEqual([1, 1]);
  });

  it("still shows something for a push it cannot read", async () => {
    const { run, shown } = pushSW();
    await run("push", {
      data: {
        json: () => {
          throw new Error("x");
        },
      },
    });
    expect(shown[0].title).toBe("smithy");
  });
});
