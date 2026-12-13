// The Servers section's calls and helpers: saved servers (this device's list), the devices paired
// with this machine's daemon, and pairing a new one (join string and QR).
import { api } from "./auth";
import { ago } from "./store";

async function call<T = any>(method: string, path: string, body?: unknown): Promise<T> {
  const r = await api(
    path,
    body === undefined
      ? { method }
      : { method, headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) },
  );
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw Object.assign(new Error(j.error || `HTTP ${r.status}`), { status: r.status, body: j });
  return j;
}

export type Device = {
  id: string;
  name: string;
  scope: "rw" | "ro";
  created: string;
  last_seen?: string;
  last_addr?: string;
};
export type Peer = { host: string; url: string; version: string };
export type Pairing = { code: string; expires: string; scope: string; join?: string; qr?: string[] };

const srv = (n: string) => "/v1/servers/" + encodeURIComponent(n);

export const joinServer = (join: string, code = "", name = ""): Promise<{ name: string; url: string }> =>
  call("POST", "/v1/servers", { join, code, name });
export const renameServer = (name: string, to: string) => call("PATCH", srv(name), { name: to });
export const makeDefault = (name: string) => call("PATCH", srv(name), { default: true });
export const removeServer = (name: string) => call("DELETE", srv(name));
export const listPeers = (): Promise<{ peers: Peer[]; error?: string }> => call("GET", "/v1/peers");
export const listDevices = (): Promise<Device[]> => call("GET", "/v1/devices");
export const revokeDevice = (id: string) => call("DELETE", "/v1/devices/" + encodeURIComponent(id));
export const pairDevice = (scope: "rw" | "ro"): Promise<Pairing> => call("POST", "/v1/pair/code", { scope });

// needsCode says a join failed only for want of a pairing code.
export const needsCode = (e: unknown) => (e as { status?: number }).status === 409;

// qrPath is one SVG path over the QR's dark modules (rows of 0 and 1).
export function qrPath(rows: string[]): string {
  let d = "";
  rows.forEach((r, y) => {
    for (let x = 0; x < r.length; x++) if (r[x] === "1") d += `M${x} ${y}h1v1h-1z`;
  });
  return d;
}

export function sortServers<T extends { name: string }>(rows: T[], def: string): T[] {
  return [...rows].sort((a, b) => Number(b.name === def) - Number(a.name === def) || a.name.localeCompare(b.name));
}

// transportOf names how a saved server is reached, from its URL: the sidebar's badge (none for
// one on this machine).
export function transportOf(url: string): string {
  let u: URL;
  try {
    u = new URL(url);
  } catch {
    return "";
  }
  const h = u.hostname;
  if (u.protocol === "ssh:") return "SSH";
  if (h.endsWith(".ts.net") || /^100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7])\./.test(h)) return "tailnet";
  if (h.endsWith(".trycloudflare.com") || h.endsWith(".cfargotunnel.com")) return "cloudflare";
  if (h === "localhost" || h === "127.0.0.1" || h === "[::1]") return "";
  return u.protocol.replace(":", "");
}

export const connectingLabel = (transport: string) => (transport ? `Connecting over ${transport}…` : "Connecting…");

type Invoke = (cmd: string, args?: Record<string, unknown>) => Promise<unknown>;

// desktopShell is the desktop app's command call, null in a browser (the shell sets its transport).
export function desktopShell(w: {
  __SMITHY_TRANSPORT__?: unknown;
  __TAURI__?: { core?: { invoke?: Invoke } };
}): Invoke | null {
  return w.__SMITHY_TRANSPORT__ ? (w.__TAURI__?.core?.invoke ?? null) : null;
}

// desktopNotify is the desktop app's OS-notification switch (on by default), null in a browser.
export function desktopNotify(w: Parameters<typeof desktopShell>[0]) {
  const inv = desktopShell(w);
  return (
    inv && { get: async () => (await inv("os_notify")) !== false, set: (on: boolean) => inv("set_os_notify", { on }) }
  );
}

// localDaemonOn reads client.local_daemon: on unless set off.
export const localDaemonOn = (r?: { value: string; default: string }) =>
  !["off", "false", "0", "no"].includes((r?.value || r?.default || "on").trim().toLowerCase());

export const lastSeen = (iso?: string) => (iso ? ago(iso) : "never");
