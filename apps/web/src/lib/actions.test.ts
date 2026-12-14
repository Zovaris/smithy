import { afterEach, describe, expect, it, vi } from "vitest";
import { connectTest, loadRoster, removeKey, removeProvider, saveRoster, testProvider, unsetSetting } from "./actions";

// daemonLike answers as the daemon's sameOrigin does: a body must be JSON, a body-less DELETE needs no type.
function daemonLike(calls: { method: string; url: string }[]) {
  return vi.fn(async (url: string, init: RequestInit = {}) => {
    calls.push({ method: init.method ?? "GET", url });
    const ct = (init.headers as Record<string, string> | undefined)?.["Content-Type"] ?? "";
    const bodyless = init.method === "DELETE" && init.body == null;
    if (ct !== "application/json" && !bodyless)
      return new Response(JSON.stringify({ error: "Content-Type must be application/json" }), { status: 415 });
    return new Response(JSON.stringify({ found: true }), { status: 200 });
  });
}

afterEach(() => vi.unstubAllGlobals());

describe("removing a key and resetting a setting", () => {
  it("send a body-less DELETE the daemon accepts", async () => {
    const calls: { method: string; url: string }[] = [];
    vi.stubGlobal("fetch", daemonLike(calls));
    await expect(removeKey("linear")).resolves.toEqual({ found: true });
    await expect(unsetSetting("linear.team")).resolves.toEqual({ found: true });
    expect(calls).toEqual([
      { method: "DELETE", url: "/v1/keys/linear" },
      { method: "DELETE", url: "/v1/settings/linear.team" },
    ]);
  });
});

describe("the chat channels test-send", () => {
  it("posts a JSON body to /v1/connect/test", async () => {
    const calls: { method: string; url: string }[] = [];
    vi.stubGlobal("fetch", daemonLike(calls));
    await connectTest();
    expect(calls).toEqual([{ method: "POST", url: "/v1/connect/test" }]);
  });
});

describe("a custom provider's connection test", () => {
  it("posts a JSON body to /v1/providers/<name>/test and drops every setting on remove", async () => {
    const calls: { method: string; url: string }[] = [];
    vi.stubGlobal("fetch", daemonLike(calls));
    await testProvider("kodo");
    await removeProvider("kodo");
    expect(calls).toEqual([
      { method: "POST", url: "/v1/providers/kodo/test" },
      { method: "DELETE", url: "/v1/settings/provider.kodo.url" },
      { method: "DELETE", url: "/v1/settings/provider.kodo.protocol" },
      { method: "DELETE", url: "/v1/settings/provider.kodo.models" },
      { method: "DELETE", url: "/v1/settings/provider.kodo.harness" },
      { method: "DELETE", url: "/v1/keys/provider-kodo" },
    ]);
  });
});

describe("the roster", () => {
  it("reads /v1/roster and saves it whole with a JSON body", async () => {
    const calls: { method: string; url: string }[] = [];
    const like = daemonLike(calls);
    vi.stubGlobal("fetch", (url: string, init: RequestInit = {}) =>
      init.method === "GET"
        ? (calls.push({ method: "GET", url }), Promise.resolve(new Response("{}")))
        : like(url, init),
    );
    await loadRoster();
    await saveRoster({ limits: { max_depth: 3, max_running: 20 }, models: [], roles: {} });
    expect(calls).toEqual([
      { method: "GET", url: "/v1/roster" },
      { method: "PUT", url: "/v1/roster" },
    ]);
  });
});
