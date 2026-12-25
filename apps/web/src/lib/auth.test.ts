import { afterEach, describe, expect, it, vi } from "vitest";
import {
  api,
  authHeaders,
  getTarget,
  onOtherTab,
  serverPath,
  setTarget,
  settleToken,
  takeToken,
  TOKEN,
  UNREACHABLE,
} from "./auth";
import { DENIED_EVENT } from "./transport";

function mem() {
  const m = new Map<string, string>();
  return {
    getItem: (k: string) => m.get(k) ?? null,
    setItem: (k: string, v: string) => void m.set(k, v),
    removeItem: (k: string) => void m.delete(k),
  };
}

describe("takeToken", () => {
  it("reads the token from the link, holds it in this tab only and returns the hash without it", () => {
    const [tab, kept] = [mem(), mem()];
    const r = takeToken("#token=abc123&/decisions", tab, kept);
    expect(r).toEqual({ token: "abc123", hash: "#/decisions" });
    expect(tab.getItem(TOKEN)).toBe("abc123");
    expect(kept.getItem(TOKEN)).toBeNull();
  });
  it("falls back to this tab's token, then to the remembered one", () => {
    const [tab, kept] = [mem(), mem()];
    kept.setItem(TOKEN, "kept");
    expect(takeToken("#/board", tab, kept)).toEqual({ token: "kept", hash: "#/board" });
    tab.setItem(TOKEN, "tab");
    expect(takeToken("#/board", tab, kept).token).toBe("tab");
  });
  it("returns no token when there is none (Tailscale login carries auth)", () => {
    expect(takeToken("", mem(), mem())).toEqual({ token: "", hash: "" });
  });
});

describe("settleToken", () => {
  it("remembers a token the daemon took, for the next tab", () => {
    const [tab, kept] = [mem(), mem()];
    takeToken("#token=good", tab, kept);
    expect(settleToken("good", true, tab, kept)).toBe("");
    expect(tab.getItem(TOKEN)).toBeNull();
    expect(takeToken("", mem(), kept).token).toBe("good");
  });
  it("forgets one it refused, and there is nothing left to try: no loop", () => {
    const [tab, kept] = [mem(), mem()];
    kept.setItem(TOKEN, "old");
    expect(settleToken("old", false, tab, kept)).toBe("");
    expect(takeToken("", mem(), kept).token).toBe("");
    expect(settleToken("", false, tab, kept)).toBe("");
  });
  it("keeps the good one when a link brings a bad one", () => {
    const [tab, kept] = [mem(), mem()];
    kept.setItem(TOKEN, "good");
    takeToken("#token=bad", tab, kept);
    expect(settleToken("bad", false, tab, kept)).toBe("good");
    expect(tab.getItem(TOKEN)).toBeNull();
    expect(kept.getItem(TOKEN)).toBe("good");
  });
  it("leaves the token in this tab when the browser cannot store it", () => {
    const [tab, kept] = [mem(), mem()];
    kept.setItem = () => {
      throw new Error("QuotaExceededError");
    };
    takeToken("#token=good", tab, kept);
    settleToken("good", true, tab, kept);
    expect(tab.getItem(TOKEN)).toBe("good");
  });
});

describe("another tab", () => {
  const was = getTarget();
  afterEach(() => (setTarget(was), vi.unstubAllGlobals()));
  const listen = (base = "") => {
    const on: Record<string, (e: unknown) => void> = {};
    vi.stubGlobal("addEventListener", (t: string, f: (e: unknown) => void) => void (on[t] = f));
    vi.stubGlobal("removeEventListener", () => {});
    setTarget({ base, token: "mine" });
    const [gone, came] = [vi.fn(), vi.fn()];
    onOtherTab(gone, came);
    return { on, gone, came };
  };
  it("signs this one out when it forgets this page's token", () => {
    const { on, gone, came } = listen();
    on.storage({ key: TOKEN, oldValue: "other", newValue: null });
    on.storage({ key: "smithy.theme", oldValue: "mine", newValue: null });
    expect(gone).not.toHaveBeenCalled();
    on.storage({ key: TOKEN, oldValue: "mine", newValue: null });
    on.storage({ key: null, oldValue: null, newValue: null });
    expect(gone).toHaveBeenCalledTimes(2);
    expect(came).not.toHaveBeenCalled();
  });
  it("says when it signs in", () => {
    const { on, gone, came } = listen();
    on.storage({ key: TOKEN, oldValue: null, newValue: "new" });
    expect(came).toHaveBeenCalledOnce();
    expect(gone).not.toHaveBeenCalled();
  });
  it("a page shown again from the browser's cache looks whether it was signed out", () => {
    const { on, gone } = listen();
    on.pageshow({ persisted: false });
    expect(gone).not.toHaveBeenCalled();
    on.pageshow({ persisted: true });
    expect(gone).toHaveBeenCalledOnce();
  });
  it("does not touch the app build, whose daemon comes from its target", () => {
    const { on, gone } = listen("https://box.example");
    on.storage({ key: TOKEN, oldValue: "mine", newValue: null });
    expect(gone).not.toHaveBeenCalled();
  });
});

describe("a 401 while the page is in use", () => {
  afterEach(() => vi.unstubAllGlobals());
  it("tells the page to check its session", async () => {
    const say = vi.fn();
    vi.stubGlobal("dispatchEvent", say);
    vi.stubGlobal("fetch", () => Promise.resolve(new Response("unauthorized", { status: 401 })));
    await api("/v1/state");
    expect(say).toHaveBeenCalledWith(expect.objectContaining({ type: DENIED_EVENT }));
  });
});

describe("authHeaders", () => {
  it("sends a bearer only when there is a token", () => {
    expect(authHeaders("t")).toEqual({ Authorization: "Bearer t" });
    expect(authHeaders("")).toEqual({});
  });
});

describe("serverPath", () => {
  it("leaves paths alone on this machine", () => {
    expect(serverPath("/v1/state", "")).toBe("/v1/state");
  });
  it("sends a picked server's API through this daemon", () => {
    expect(serverPath("/v1/live", "home")).toBe("/v1/servers/home/v1/live");
    expect(serverPath("/v1/sessions/s1/stop", "mac mini")).toBe("/v1/servers/mac%20mini/v1/sessions/s1/stop");
  });
  it("never proxies the server list itself or non-API paths", () => {
    expect(serverPath("/v1/servers", "home")).toBe("/v1/servers");
    expect(serverPath("/assets/x.js", "home")).toBe("/assets/x.js");
  });
});

describe("api when the daemon is down", () => {
  afterEach(() => vi.unstubAllGlobals());
  it("says the daemon is not reachable instead of the browser's fetch error", async () => {
    vi.stubGlobal("fetch", () => Promise.reject(new TypeError("Failed to fetch")));
    await expect(api("/v1/state")).rejects.toThrow(UNREACHABLE);
  });
  it("keeps an abort an abort", async () => {
    vi.stubGlobal("fetch", () => Promise.reject(new DOMException("gone", "AbortError")));
    await expect(api("/v1/state")).rejects.toMatchObject({ name: "AbortError" });
  });
});
