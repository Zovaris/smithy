import { afterEach, describe, expect, it, vi } from "vitest";
import { API_VERSION, compatible, setTransport, transport, wsURL } from "./transport";
import { appAuth, checkBase, daemonUI, readTarget, saveTarget } from "./target";
import { api, liveURL, setTarget, UNREACHABLE } from "./auth";

function mem() {
  const m = new Map<string, string>();
  return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v), removeItem: (k: string) => void m.delete(k) };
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
    expect(f.mock.calls[0][1]!.headers).toEqual({ Authorization: "Bearer dev", "Content-Type": "application/json" });
  });

  it("api keeps the unreachable wording through an injected fetch", async () => {
    setTransport({ fetch: (() => Promise.reject(new TypeError("Failed to fetch"))) as typeof fetch });
    setTarget({ base: "https://box.example", token: "" });
    await expect(api("/v1/state")).rejects.toThrow(UNREACHABLE);
  });

  it("liveURL points the socket at the target with the token in the query", () => {
    vi.stubGlobal("location", { href: "https://pwa.example/" });
    setTarget({ base: "https://box.example:8443", token: "t k" });
    expect(liveURL()).toBe("wss://box.example:8443/v1/live?token=t+k");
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

describe("wsURL", () => {
  it("is same-origin without a base", () => {
    expect(wsURL({ base: "", token: "" }, "/v1/live", "http://127.0.0.1:7477/#/new")).toBe("ws://127.0.0.1:7477/v1/live");
    expect(wsURL({ base: "", token: "x" }, "/v1/live", "https://m.ts.net/")).toBe("wss://m.ts.net/v1/live?token=x");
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
  it("saveTarget trims a trailing slash", () => {
    const s = mem();
    saveTarget(s, { base: "https://box.example/", token: "t" });
    expect(readTarget({ hash: "", store: s, page }).target).toEqual({ base: "https://box.example", token: "t" });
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
  const reply = (code: number, body: unknown) => setTransport({ fetch: (async () => new Response(JSON.stringify(body), { status: code })) as typeof fetch });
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
