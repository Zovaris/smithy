import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const src = readFileSync(new URL("../bridge.js", import.meta.url), "utf8");

type Listener = (m: unknown) => void;
function setup(connect: (url: string) => Promise<unknown>) {
  const calls: { input: unknown; init: { headers: Headers; method?: string } }[] = [];
  const w: Record<string, any> = {
    __TAURI__: {
      http: { fetch: (input: unknown, init: { headers: Headers }) => (calls.push({ input, init }), Promise.resolve("ok")) },
      websocket: { connect },
    },
  };
  new Function("window", src)(w);
  return { w, calls };
}

function fakeWS() {
  const ls: Listener[] = [];
  const sent: unknown[] = [];
  let gone = 0;
  return {
    ws: { addListener: (f: Listener) => ls.push(f), send: (d: unknown) => (sent.push(d), Promise.resolve()), disconnect: () => (gone++, Promise.resolve()) },
    emit: (m: unknown) => ls.forEach((f) => f(m)),
    sent,
    gone: () => gone,
  };
}

const tick = () => new Promise((r) => setTimeout(r, 0));

describe("bridge", () => {
  it("does nothing outside the shell", () => {
    const w: Record<string, unknown> = {};
    new Function("window", src)(w);
    expect(w.__SMITHY_TRANSPORT__).toBeUndefined();
  });

  it("fetches through the http plugin with no Origin", async () => {
    const { w, calls } = setup(() => Promise.reject());
    await w.__SMITHY_TRANSPORT__.fetch("https://box/v1/state", { method: "POST", headers: { Authorization: "Bearer t" } });
    expect(calls[0].input).toBe("https://box/v1/state");
    expect(calls[0].init.method).toBe("POST");
    expect(calls[0].init.headers.get("Authorization")).toBe("Bearer t");
    expect(calls[0].init.headers.get("Origin")).toBe("");
  });

  it("acts as a WebSocket over the websocket plugin", async () => {
    const f = fakeWS();
    const { w } = setup(() => Promise.resolve(f.ws));
    const s = new w.__SMITHY_TRANSPORT__.WebSocket("wss://box/v1/live");
    const got: string[] = [];
    s.onopen = () => got.push("open");
    s.onmessage = (e: { data: string }) => got.push("msg " + e.data);
    s.onclose = (e: { code: number }) => got.push("close " + e.code);
    expect(s.readyState).toBe(0);
    expect(() => s.send("x")).toThrow();
    await tick();
    expect(s.readyState).toBe(1);
    s.send("hi");
    f.emit({ type: "Text", data: "yo" });
    f.emit({ type: "Ping", data: [] });
    f.emit({ type: "Close", data: { code: 4001, reason: "bye" } });
    f.emit({ type: "Close", data: null });
    expect(f.sent).toEqual(["hi"]);
    expect(got).toEqual(["open", "msg yo", "close 4001"]);
    expect(s.readyState).toBe(3);
  });

  it("closes on a failed connect and on close before open", async () => {
    const { w } = setup(() => Promise.reject(new Error("refused")));
    const s = new w.__SMITHY_TRANSPORT__.WebSocket("wss://box/v1/live");
    let code = 0;
    s.onclose = (e: { code: number }) => (code = e.code);
    await tick();
    expect(code).toBe(1006);

    const f = fakeWS();
    const b = setup(() => Promise.resolve(f.ws)).w;
    const s2 = new b.__SMITHY_TRANSPORT__.WebSocket("wss://box/v1/live");
    s2.close();
    await tick();
    expect(s2.readyState).toBe(3);
    expect(f.gone()).toBe(1);
  });
});
