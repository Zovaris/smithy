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

describe("flame mark", () => {
  it("is one flame shape with one tongue cut out, in the app and the favicon", () => {
    const d24 = icons.match(/Flame = [\s\S]*?d="([^"]+)"/)?.[1] ?? "";
    const d16 = favicon.match(/<path d="([^"]+)"/)?.[1] ?? "";
    for (const d of [d24, d16]) {
      expect(d.match(/M/g)?.length).toBe(2);
      expect(d).not.toMatch(/[Aa]/);
    }
    expect(icons).toContain('fill-rule="evenodd"');
  });
  it("fills the favicon box edge to edge with no tile behind it", () => {
    expect(favicon).toContain('viewBox="0 0 16 16"');
    expect(favicon).not.toContain("<rect");
    expect(favicon).toMatch(/prefers-color-scheme: ?dark/);
    const nums = (favicon.match(/<path d="([^"]+)"/)?.[1] ?? "").match(/-?\d+(\.\d+)?/g)!.map(Number);
    const ys = nums.filter((_, i) => i % 2 === 1);
    expect(Math.min(...ys)).toBe(0);
    expect(Math.max(...ys)).toBe(16);
  });
  it("makes returning browsers fetch the new icons", () => {
    expect(sw).toMatch(/const CACHE = "smithy-shell-v[3-9]/);
  });
});
