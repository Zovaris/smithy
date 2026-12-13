import { describe, expect, it, vi } from "vitest";
import {
  connectingLabel,
  desktopNotify,
  desktopShell,
  lastSeen,
  localDaemonOn,
  qrPath,
  sortServers,
  transportOf,
} from "./servers";

describe("local daemon (desktop only)", () => {
  it("finds the desktop shell only when it set its transport and offers invoke", () => {
    expect(desktopShell({})).toBe(null);
    expect(desktopShell({ __SMITHY_TRANSPORT__: {} })).toBe(null);
    const invoke = () => Promise.resolve();
    expect(desktopShell({ __SMITHY_TRANSPORT__: {}, __TAURI__: { core: { invoke } } })).toBe(invoke);
  });
  it("reads client.local_daemon: on unless off", () => {
    expect(localDaemonOn(undefined)).toBe(true);
    expect(localDaemonOn({ value: "", default: "on" })).toBe(true);
    expect(localDaemonOn({ value: "off", default: "on" })).toBe(false);
    expect(localDaemonOn({ value: " OFF ", default: "on" })).toBe(false);
  });
});

describe("servers", () => {
  it("draws each dark module once", () => {
    expect(qrPath(["10", "01"])).toBe("M0 0h1v1h-1zM1 1h1v1h-1z");
    expect(qrPath([])).toBe("");
  });
  it("puts the default first, then by name", () => {
    expect(sortServers([{ name: "b" }, { name: "c" }, { name: "a" }], "c").map((r) => r.name)).toEqual(["c", "a", "b"]);
  });
  it("says never for a device not seen yet", () => {
    expect(lastSeen(undefined)).toBe("never");
    expect(lastSeen(new Date(Date.now() - 120_000).toISOString())).toBe("2 min ago");
  });
});

describe("transportOf", () => {
  it("names how a server is reached from its URL", () => {
    expect(transportOf("ssh://me@box")).toBe("SSH");
    expect(transportOf("https://box.tail1234.ts.net")).toBe("tailnet");
    expect(transportOf("http://100.101.2.3:7478")).toBe("tailnet");
    expect(transportOf("https://odd-words.trycloudflare.com")).toBe("cloudflare");
    expect(transportOf("http://127.0.0.1:7480")).toBe("");
    expect(transportOf("https://smithy.example.com")).toBe("https");
    expect(transportOf("http://192.168.1.4:7478")).toBe("http");
    expect(transportOf("not a url")).toBe("");
  });
  it("says what a connecting row waits on", () => {
    expect(connectingLabel("SSH")).toBe("Connecting over SSH…");
    expect(connectingLabel("")).toBe("Connecting…");
  });
});

describe("desktop notifications switch", () => {
  it("exists only in the desktop app and calls its shell", async () => {
    expect(desktopNotify({})).toBeNull();
    const invoke = vi.fn(async (c: string) => (c === "os_notify" ? true : undefined));
    const d = desktopNotify({ __SMITHY_TRANSPORT__: {}, __TAURI__: { core: { invoke } } })!;
    expect(await d.get()).toBe(true);
    await d.set(false);
    expect(invoke).toHaveBeenLastCalledWith("set_os_notify", { on: false });
  });
});
