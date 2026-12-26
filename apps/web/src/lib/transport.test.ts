import { afterEach, describe, expect, it, vi } from "vitest";
import { API_VERSION, compatible, setTransport, transport } from "./transport";
import { ticketURL } from "./socket";
import {
  appAuth,
  checkBase,
  daemonUI,
  buttons,
  readTarget,
  saveTarget,
  shellTitlebar,
  shellTransport,
  winRadius,
} from "./target";
import { api, liveURL, setTarget, UNREACHABLE } from "./auth";

function mem() {
  const m = new Map<string, string>();
  return {
    getItem: (k: string) => m.get(k) ?? null,
    setItem: (k: string, v: string) => void m.set(k, v),
    removeItem: (k: string) => void m.delete(k),
  };
}

describe("transport seam", () => {
  afterEach(() => (setTransport(null), setTarget({ base: "", token: "" }), vi.unstubAllGlobals()));

  it("defaults to the page's own fetch and WebSocket, looked up at call time", async () => {
    const f = vi.fn(async () => new Response("{}"));
    vi.stubGlobal("fetch", f);
    await transport().fetch("/v1/state");
    expect(f).toHaveBeenCalledWith("/v1/state", undefined);
  });

  it("api sends same-origin relative paths with no target base (embedded, as before)", async () => {
    const f = vi.fn(async (_u: string, _i?: RequestInit) => new Response("{}"));
    setTransport({ fetch: f as unknown as typeof fetch });
    setTarget({ base: "", token: "tok" });
    await api("/v1/state");
    expect(f.mock.calls[0][0]).toBe("/v1/state");
    expect((f.mock.calls[0][1]!.headers as Record<string, string>).Authorization).toBe("Bearer tok");
  });

  it("api calls the target daemon through the injected fetch", async () => {
    const f = vi.fn(async (_u: string, _i?: RequestInit) => new Response("{}"));
    setTransport({ fetch: f as unknown as typeof fetch });
    setTarget({ base: "https://box.example.ts.net", token: "dev" });
    await api("/v1/sessions", { method: "POST", headers: { "Content-Type": "application/json" } });
    expect(f.mock.calls[0][0]).toBe("https://box.example.ts.net/v1/sessions");
    expect(f.mock.calls[0][1]!.headers).toEqual({
      Authorization: "Bearer dev",
      "X-Smithy-Version": "dev",
      "Content-Type": "application/json",
    });
  });

  it("api keeps the unreachable wording through an injected fetch", async () => {
    setTransport({ fetch: (() => Promise.reject(new TypeError("Failed to fetch"))) as typeof fetch });
    setTarget({ base: "https://box.example", token: "" });
    await expect(api("/v1/state")).rejects.toThrow(UNREACHABLE);
  });

  it("liveURL opens the socket on the target with a one-use ticket, never the token", async () => {
    vi.stubGlobal("location", { href: "https://pwa.example/" });
    const calls: [string, RequestInit][] = [];
    setTransport({
      fetch: ((u: string, init: RequestInit) => {
        calls.push([u, init]);
        return Promise.resolve(new Response(JSON.stringify({ ticket: "abc", expires_in: 30 }), { status: 200 }));
      }) as typeof fetch,
    });
    setTarget({ base: "https://box.example:8443", token: "t k" });
    expect(await liveURL()).toBe("wss://box.example:8443/v1/live?ticket=abc");
    expect(calls[0][0]).toBe("https://box.example:8443/v1/live/ticket");
    expect(calls[0][1].method).toBe("POST");
    expect((calls[0][1].headers as Record<string, string>).Authorization).toBe("Bearer t k");
  });

  it("liveURL fails on a daemon without tickets, never sends the token in the URL", async () => {
    vi.stubGlobal("location", { href: "https://pwa.example/" });
    setTransport({
      fetch: (() => Promise.resolve(new Response("404 page not found", { status: 404 }))) as typeof fetch,
    });
    setTarget({ base: "https://box.example:8443", token: "t k" });
    await expect(liveURL()).rejects.toThrow("live ticket: 404");
  });

  it("liveURL needs no ticket without a token (tailscale serve's login)", async () => {
    vi.stubGlobal("location", { href: "https://m.ts.net/" });
    setTransport({ fetch: (() => Promise.reject(new Error("no fetch expected"))) as typeof fetch });
    setTarget({ base: "", token: "" });
    expect(await liveURL()).toBe("wss://m.ts.net/v1/live");
  });

  it("a failed ticket request fails liveURL, so the socket retries", async () => {
    vi.stubGlobal("location", { href: "https://pwa.example/" });
    setTransport({ fetch: (() => Promise.resolve(new Response("unauthorized", { status: 401 }))) as typeof fetch });
    setTarget({ base: "https://box.example", token: "bad" });
    await expect(liveURL()).rejects.toThrow();
  });

  it("the live channel uses the injected WebSocket", async () => {
    const urls: string[] = [];
    class FakeWS {
      readyState = 0;
      onopen: (() => void) | null = null;
      onmessage = null;
      onclose = null;
      constructor(u: string) {
        urls.push(u);
      }
      send() {}
      close() {}
    }
    setTransport({ WebSocket: FakeWS as unknown as typeof WebSocket });
    const { connect } = await import("./socket");
    const s = connect("wss://box.example/v1/live", { WS: transport().WebSocket });
    expect(urls).toEqual(["wss://box.example/v1/live"]);
    s.close();
  });
});

describe("ticketURL", () => {
  it("is same-origin without a base", () => {
    vi.stubGlobal("location", { href: "http://127.0.0.1:7477/#/new" });
    return expect(ticketURL({ base: "", token: "" }, "/v1/live")).resolves.toBe("ws://127.0.0.1:7477/v1/live");
  });
});

describe("checkBase", () => {
  it("takes only https targets from a detached page", () => {
    expect(checkBase("https://box.example.ts.net", "https://pwa.example/")).toBe("");
    expect(checkBase("http://100.64.0.1:7478", "https://pwa.example/")).toMatch(/https/);
    expect(checkBase("https://box.example/path", "https://pwa.example/")).toMatch(/origin/);
    expect(checkBase("javascript:alert(1)", "https://pwa.example/")).not.toBe("");
  });
  it("allows http between loopback hosts, for a local daemon", () => {
    expect(checkBase("http://127.0.0.1:7479", "http://localhost:5173/")).toBe("");
    expect(checkBase("http://127.0.0.1:7479", "https://pwa.example/")).not.toBe("");
  });
});

describe("readTarget", () => {
  const page = "https://pwa.example/";
  it("takes the shell's injected target first and never stores its token", () => {
    const s = mem();
    const r = readTarget({ injected: { base: "https://a.example", token: "k" }, hash: "#/board", store: s, page });
    expect(r.target).toEqual({ base: "https://a.example", token: "k" });
    expect(s.getItem("smithy.target")).toBeNull();
  });
  it("reads #server= and #token= once, keeps them and strips them from the hash", () => {
    const s = mem();
    const r = readTarget({ hash: "#server=https%3A%2F%2Fbox.example&token=abc&/board", store: s, page });
    expect(r.target).toEqual({ base: "https://box.example", token: "abc" });
    expect(r.hash).toBe("#/board");
    expect(readTarget({ hash: "", store: s, page }).target).toEqual({ base: "https://box.example", token: "abc" });
  });
  it("has no target until one is set", () => {
    expect(readTarget({ hash: "", store: mem(), page }).target).toBeNull();
  });
  it("refuses an http target from an https page", () => {
    const r = readTarget({ hash: "#server=http://100.64.0.1:7478", store: mem(), page });
    expect(r.target).toBeNull();
    expect(r.error).toMatch(/https/);
  });
  it("takes an http target from the shell, whose native transport has no mixed-content rule", () => {
    const r = readTarget({
      injected: { base: "http://100.64.0.1:7478", token: "k" },
      shell: true,
      hash: "",
      store: mem(),
      page: "http://tauri.localhost/app/index.html",
    });
    expect(r.target).toEqual({ base: "http://100.64.0.1:7478", token: "k" });
    expect(
      readTarget({ injected: { base: "http://h/x", token: "k" }, shell: true, hash: "", store: mem(), page }).target,
    ).toBeNull();
  });
  it("uses the server set by hand when the shell found no daemon", () => {
    const s = mem();
    const injected = { base: "", token: "" };
    expect(readTarget({ injected, shell: true, hash: "", store: s, page })).toEqual({ target: null, hash: "" });
    saveTarget(s, { base: "http://100.64.0.1:7478", token: "t" });
    expect(readTarget({ injected, shell: true, hash: "", store: s, page }).target).toEqual({
      base: "http://100.64.0.1:7478",
      token: "t",
    });
  });
  it("saveTarget trims a trailing slash", () => {
    const s = mem();
    saveTarget(s, { base: "https://box.example/", token: "t" });
    expect(readTarget({ hash: "", store: s, page }).target).toEqual({ base: "https://box.example", token: "t" });
  });
});

describe("shellTransport", () => {
  afterEach(() => setTransport(null));
  it("swaps in the desktop shell's fetch and WebSocket when it gives both", () => {
    const f = vi.fn() as unknown as typeof fetch;
    const W = class {} as unknown as typeof WebSocket;
    expect(shellTransport({})).toBe(false);
    expect(shellTransport({ __SMITHY_TRANSPORT__: { fetch: f } })).toBe(false);
    expect(shellTransport({ __SMITHY_TRANSPORT__: { fetch: f, WebSocket: W } })).toBe(true);
    expect(transport().fetch).toBe(f);
    expect(transport().WebSocket).toBe(W);
  });
});

describe("version handshake", () => {
  it("talks only to a daemon on the same API version", () => {
    expect(compatible(API_VERSION)).toBe(true);
    expect(compatible(API_VERSION + 1)).toBe(false);
    expect(compatible(undefined)).toBe(false);
  });
  it("offers the daemon's own UI, with the token in the fragment", () => {
    expect(daemonUI({ base: "https://box.example", token: "a b" })).toBe("https://box.example/#token=a%20b");
    expect(daemonUI({ base: "https://box.example", token: "" })).toBe("https://box.example/");
  });
});

describe("appAuth", () => {
  afterEach(() => (setTransport(null), setTarget({ base: "", token: "" })));
  const reply = (code: number, body: unknown) =>
    setTransport({ fetch: (async () => new Response(JSON.stringify(body), { status: code })) as typeof fetch });
  it("is ok against a daemon on this API version", async () => {
    setTarget({ base: "https://box.example", token: "t" });
    reply(200, { api: API_VERSION });
    expect(await appAuth()).toEqual({ state: "ok" });
  });
  it("offers the daemon's own UI on another version, or an old daemon without one", async () => {
    setTarget({ base: "https://box.example", token: "t" });
    reply(200, { api: API_VERSION + 1 });
    expect(await appAuth()).toEqual({ state: "skew", target: { base: "https://box.example", token: "t" } });
    reply(200, { version: "0.29.0" });
    expect((await appAuth()).state).toBe("skew");
  });
  it("asks for a new token when the daemon refuses it", async () => {
    setTarget({ base: "https://box.example", token: "old" });
    reply(401, {});
    expect((await appAuth()).state).toBe("unset");
  });
});

describe("shellTitlebar", () => {
  it("is overlay only when the desktop shell says so", () => {
    expect(shellTitlebar({})).toBe("");
    expect(shellTitlebar({ __SMITHY_SHELL__: { titlebar: "overlay" } })).toBe("overlay");
    expect(shellTitlebar({ __SMITHY_SHELL__: { titlebar: "<x>" } })).toBe("");
  });
  it("asks the window about its buttons, and goes by its size without an answer", async () => {
    // A screen with a notch: the page is shorter than the screen.
    const notch = { innerWidth: 1512, innerHeight: 945, screen: { width: 1512, height: 982 } };
    const says = (on: boolean) => ({
      window: {
        getCurrentWindow: () => ({
          isFullscreen: async () => on,
          innerSize: async () => ({ width: 3024 }),
          scaleFactor: async () => 2,
        }),
      },
    });
    expect(await buttons({ ...notch, __TAURI__: says(true) })).toEqual({ hidden: true, zoom: 1 });
    expect(await buttons({ ...notch, innerWidth: 1890, __TAURI__: says(false) })).toEqual({ hidden: false, zoom: 0.8 });
    expect(await buttons(notch)).toEqual({ hidden: false, zoom: 1 });
    expect((await buttons({ ...notch, innerHeight: 982 })).hidden).toBe(true);
  });
});

describe("winRadius", () => {
  it("is the window's corner radius only when the shell gives a sane number", () => {
    expect(winRadius({})).toBe(0);
    expect(winRadius({ __SMITHY_SHELL__: {} })).toBe(0);
    expect(winRadius({ __SMITHY_SHELL__: { radius: "16" } })).toBe(0);
    expect(winRadius({ __SMITHY_SHELL__: { radius: -4 } })).toBe(0);
    expect(winRadius({ __SMITHY_SHELL__: { radius: 500 } })).toBe(0);
    expect(winRadius({ __SMITHY_SHELL__: { radius: 10 } })).toBe(10);
  });
});
