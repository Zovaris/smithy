import { afterEach, describe, expect, it } from "vitest";
import { setTransport } from "./transport";
import { older, updateDaemon, updatePlan, vtag, type Where } from "./update";
import { APP_VERSION, checkVersion, sameVersion } from "./version";

const hello = (body: unknown, status = 200) =>
  setTransport({
    fetch: (async (u: string) => {
      expect(String(u)).toBe("https://box.example/v1/hello");
      return new Response(JSON.stringify(body), { status });
    }) as typeof fetch,
  });

afterEach(() => setTransport(null));

describe("version rule", () => {
  it("matches the exact version and skips dev builds", () => {
    expect(sameVersion("0.32.0", "0.32.0")).toBe(true);
    expect(sameVersion("v0.32.0", "0.32.0")).toBe(true);
    expect(sameVersion("0.32.0", "0.32.1")).toBe(false);
    expect(sameVersion("dev", "0.32.0")).toBe(true);
    expect(sameVersion("0.32.0", "dev")).toBe(true);
    expect(APP_VERSION).toBe("dev");
  });

  it("orders versions numerically", () => {
    expect(older("0.9.0", "0.10.0")).toBe(true);
    expect(older("0.10.0", "0.9.0")).toBe(false);
    expect(older("", "0.1.0")).toBe(true);
    expect(vtag("0.32.0")).toBe("v0.32.0");
  });

  it("reads the daemon's version from hello on connect", async () => {
    hello({ smithy: true, version: "0.32.0" });
    expect(await checkVersion("https://box.example", "0.32.0")).toBeNull();
    hello({ smithy: true, version: "0.33.0" });
    expect(await checkVersion("https://box.example", "0.32.0")).toEqual({
      state: "version",
      app: "0.32.0",
      daemon: "0.33.0",
    });
    hello({ smithy: true, version: "dev" });
    expect(await checkVersion("https://box.example", "0.32.0")).toBeNull();
    hello({}, 500);
    expect(await checkVersion("https://box.example", "0.32.0")).toBeNull();
  });
});

describe("the blocking screen", () => {
  const app = (w: Partial<Where>): Where => ({ appBuild: true, desktop: false, local: true, host: "127.0.0.1", ...w });
  const newer = { state: "version" as const, app: "0.32.0", daemon: "0.33.0" };
  const behind = { state: "version" as const, app: "0.32.0", daemon: "0.31.0" };

  it("says both versions", () => {
    expect(updatePlan(newer, app({})).title).toBe("This app is v0.32.0, the daemon is v0.33.0.");
    expect(updatePlan(behind, app({})).title).toBe("This app is v0.32.0, the daemon is v0.31.0.");
  });

  it("reloads the page the daemon serves, in both directions", () => {
    for (const s of [newer, behind]) expect(updatePlan(s, app({ appBuild: false })).action).toBe("reload");
  });

  it("updates the desktop app when the daemon is newer", () => {
    const p = updatePlan(newer, app({ desktop: true }));
    expect([p.action, p.label]).toEqual(["desktop", "Update the app"]);
    expect(updatePlan(newer, app({})).action).toBe("reload");
  });

  it("updates an older daemon on this machine, and shows the command for one elsewhere", () => {
    const p = updatePlan(behind, app({ desktop: true }));
    expect([p.action, p.label]).toEqual(["daemon", "Update the daemon"]);
    const far = updatePlan(behind, app({ local: false, host: "box.tailnet.ts.net" }));
    expect([far.action, far.command]).toEqual(["command", "smithy update"]);
    expect(far.text).toContain("box.tailnet.ts.net");
  });
});

describe("the daemon's one-click update", () => {
  it("posts /v1/update and waits for hello to answer with this build's version", async () => {
    const calls: string[] = [];
    const versions = ["0.31.0", "", "0.32.0"];
    setTransport({
      fetch: (async (u: string, init?: RequestInit) => {
        calls.push(`${init?.method ?? "GET"} ${u}`);
        if (String(u).endsWith("/v1/update")) return new Response('{"started":"smithy update"}', { status: 202 });
        const v = versions.shift();
        return v ? new Response(JSON.stringify({ smithy: true, version: v })) : new Response("", { status: 502 });
      }) as typeof fetch,
    });
    expect(await updateDaemon("", "0.32.0", "127.0.0.1", 1)).toBe("");
    expect(calls).toEqual(["POST /v1/update", "GET /v1/hello", "GET /v1/hello", "GET /v1/hello"]);
  });

  it("says what to run when the daemon refuses", async () => {
    setTransport({
      fetch: (async () =>
        new Response('{"error":"this needs this machine\'s daemon token"}', { status: 403 })) as typeof fetch,
    });
    expect(await updateDaemon("", "0.32.0", "box", 1)).toBe(
      "this needs this machine's daemon token. Run smithy update on box, then reload.",
    );
  });
});
