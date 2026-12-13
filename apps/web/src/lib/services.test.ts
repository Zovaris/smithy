import { afterEach, describe, expect, it, vi } from "vitest";
import { loadServices, serviceLabel, setAuto, setTend, shouldOffer, type Services } from "./services";

const svc: Services = {
  daemon: { pid: 1, port: 7478 },
  auto: { enabled: false, sources: [], max_per_day: 5, hours: "", running: 0 },
  tend: { mode: "off", prs: 0 },
  tailscale: { serving: false, url: "" },
  webhooks: { github: false, linear: false },
};

function daemon(status: number, putStatus = 200) {
  const calls: { method: string; url: string; body?: string }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init: RequestInit = {}) => {
      calls.push({ method: init.method ?? "GET", url, body: init.body as string | undefined });
      if ((init.method ?? "GET") === "GET")
        return new Response(status === 200 ? JSON.stringify(svc) : "{}", { status });
      return new Response(putStatus === 200 ? "{}" : JSON.stringify({ error: "nope" }), { status: putStatus });
    }),
  );
  return calls;
}

afterEach(() => vi.unstubAllGlobals());

describe("services", () => {
  it("a daemon without /v1/services (404) hides the controls", async () => {
    daemon(404);
    expect(await loadServices()).toBeNull();
  });

  it("switches auto and tend through PUT /v1/auto and /v1/tend", async () => {
    const calls = daemon(200);
    expect((await loadServices())?.tend.mode).toBe("off");
    await setAuto(true);
    await setTend("fix");
    expect(calls.slice(1)).toEqual([
      { method: "PUT", url: "/v1/auto", body: '{"enabled":true}' },
      { method: "PUT", url: "/v1/tend", body: '{"mode":"fix"}' },
    ]);
  });

  it("puts the state back when the daemon refuses", async () => {
    daemon(200, 500);
    await loadServices();
    await expect(setTend("watch")).rejects.toThrow("nope");
    expect((await loadServices())?.tend.mode).toBe("off");
  });

  it("offers tend once: a PR, tend off and no answer yet", () => {
    expect(shouldOffer(svc, true, "")).toBe(true);
    expect(shouldOffer(svc, true, "true")).toBe(false);
    expect(shouldOffer(svc, false, "")).toBe(false);
    expect(shouldOffer({ ...svc, tend: { mode: "watch", prs: 1 } }, true, "")).toBe(false);
    expect(shouldOffer(null, true, "")).toBe(false);
  });
});

describe("serviceLabel", () => {
  it("names the one short state the header pill shows", () => {
    expect(serviceLabel(false, "off")).toBe("Manual");
    expect(serviceLabel(true, "off")).toBe("Auto");
    expect(serviceLabel(false, "watch")).toBe("Watch");
    expect(serviceLabel(true, "fix")).toBe("Auto · Fix");
  });
});
