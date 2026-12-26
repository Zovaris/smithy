// Where the app build's daemon is (--mode app: the desktop shell, the detached PWA): the shell's
// injected target, else the one this page was given and kept. Not in the daemon-served build's
// first load: only the app build and the gate read it.
import { api, getTarget, initAuth, storage } from "./auth";
import { compatible, setTransport, type Target, type Transport } from "./transport";
import "./titlebar.css";

type Store = Pick<Storage, "getItem" | "setItem">;
export const TARGET = "smithy.target";

const loopback = (h: string) => h === "localhost" || h === "127.0.0.1" || h === "[::1]";

// checkBase says why a target base cannot be used from this page, "" when it can: an origin only,
// https, or http when both the page and the daemon are on this machine.
export function checkBase(base: string, page: string, shell = false): string {
  let u: URL, p: URL;
  try {
    u = new URL(base);
    p = new URL(page);
  } catch {
    return "not a URL";
  }
  if (u.origin === "null" || base.replace(/\/$/, "") !== u.origin)
    return "give the server's origin only, like https://host:port";
  if (u.protocol === "https:" || (shell && u.protocol === "http:")) return "";
  if (u.protocol === "http:" && loopback(u.hostname) && loopback(p.hostname)) return "";
  return "the server must be https (tailscale serve or a proxy); http only between localhost pages";
}

const norm = (t: Target): Target => ({ base: t.base.replace(/\/+$/, ""), token: t.token });

export function saveTarget(store: Store, t: Target): void {
  store.setItem(TARGET, JSON.stringify(norm(t)));
}

// readTarget finds the app build's daemon: the shell's injected target, else #server= (and
// #token=) once, kept for the next visits, else the kept one. With the shell's own transport
// (shell) an http daemon is fine: its fetch is native, so no mixed-content rule applies.
export function readTarget(o: { injected?: unknown; shell?: boolean; hash: string; store: Store; page: string }): {
  target: Target | null;
  hash: string;
  error?: string;
} {
  const parts = o.hash.replace(/^#/, "").split("&").filter(Boolean);
  const rest: string[] = [];
  let base = "";
  let token = "";
  for (const p of parts) {
    if (p.startsWith("server=")) base = decodeURIComponent(p.slice(7));
    else if (p.startsWith("token=")) token = decodeURIComponent(p.slice(6));
    else rest.push(p);
  }
  const hash = rest.length ? "#" + rest.join("&") : "";
  const inj = o.injected as Partial<Target> | undefined;
  let t: Target | null = null;
  // The shell gives an empty base when it found no daemon: the one set by hand counts then.
  if (inj?.base && typeof inj.base === "string") t = norm({ base: inj.base, token: inj.token ?? "" });
  else if (base) t = norm({ base, token });
  else {
    try {
      const k = JSON.parse(o.store.getItem(TARGET) ?? "null") as Target | null;
      if (k && typeof k.base === "string") t = norm({ base: k.base, token: String(k.token ?? "") });
    } catch {
      /* a broken entry is no target */
    }
  }
  if (!t) return { target: null, hash };
  const error = checkBase(t.base, o.page, !!o.shell);
  if (error) return { target: null, hash, error };
  if (!inj?.base && base) saveTarget(o.store, t);
  return { target: t, hash };
}

// daemonUI is the daemon's own web page, which always matches its API.
export const daemonUI = (t: Target): string => t.base + "/" + (t.token ? "#token=" + encodeURIComponent(t.token) : "");

// unset says why the app build has no daemon yet ("" once it has one).
let unset = "";

// shellTransport swaps in the desktop shell's fetch and WebSocket (apps/desktop bridge.js) when it
// gives both.
export function shellTransport(w: { __SMITHY_TRANSPORT__?: Partial<Transport> }): boolean {
  const t = w.__SMITHY_TRANSPORT__;
  if (typeof t?.fetch !== "function" || typeof t.WebSocket !== "function") return false;
  setTransport(t);
  return true;
}

// shellTitlebar is the desktop shell's title bar style: "overlay" when the window draws none of
// its own (macOS), so the page makes room for the window buttons and lets its header drag.
export const shellTitlebar = (w: { __SMITHY_SHELL__?: { titlebar?: string } }) =>
  w.__SMITHY_SHELL__?.titlebar === "overlay" ? "overlay" : "";

// winRadius is the window's corner radius in px when the shell says it (0 when it does not): the
// sheet's corner is drawn concentric with it (titlebar.css).
export const winRadius = (w: { __SMITHY_SHELL__?: { radius?: unknown } }): number => {
  const r = w.__SMITHY_SHELL__?.radius;
  return typeof r === "number" && r > 0 && r <= 64 ? r : 0;
};

type AppWindow = {
  isFullscreen(): Promise<boolean>;
  innerSize(): Promise<{ width: number }>;
  scaleFactor(): Promise<number>;
};
type Win = {
  innerWidth: number;
  innerHeight: number;
  screen: { width: number; height: number };
  __TAURI__?: { window?: { getCurrentWindow(): AppWindow } };
};
// buttons is what the page has to know of the window buttons: full screen hides them, and they keep
// their size when the page is zoomed. The window says both: its size cannot tell full screen on a
// screen with a notch, where the page is shorter than the screen. Without an answer the size decides.
export async function buttons(w: Win): Promise<{ hidden: boolean; zoom: number }> {
  try {
    const win = w.__TAURI__!.window!.getCurrentWindow();
    const [hidden, size, scale] = await Promise.all([win.isFullscreen(), win.innerSize(), win.scaleFactor()]);
    return { hidden, zoom: size.width / scale / w.innerWidth || 1 };
  } catch {
    return { hidden: w.innerHeight >= w.screen.height && w.innerWidth >= w.screen.width, zoom: 1 };
  }
}

// initApp starts the app build: the shell's __SMITHY_TARGET__ and transport, else #server= or the
// kept target.
export function initApp(): void {
  const shell = shellTransport(window as { __SMITHY_TRANSPORT__?: Partial<Transport> });
  const bar = shell && shellTitlebar(window as { __SMITHY_SHELL__?: { titlebar?: string } });
  if (bar) {
    document.documentElement.dataset.titlebar = bar;
    const r = winRadius(window as { __SMITHY_SHELL__?: { radius?: unknown } });
    if (r) document.documentElement.style.setProperty("--win-r", r + "px");
    const fs = () =>
      void buttons(window as unknown as Win).then((b) => {
        document.documentElement.toggleAttribute("data-fullscreen", b.hidden);
        document.documentElement.style.setProperty("--win-z", String(b.zoom));
      });
    fs();
    window.addEventListener("resize", fs);
  }
  if (shell && (window as { __SMITHY_SHELL__?: { glass?: unknown } }).__SMITHY_SHELL__?.glass === true) {
    document.documentElement.dataset.glass = "";
    void import("./glassstart");
  }
  const t = readTarget({
    injected: (window as { __SMITHY_TARGET__?: unknown }).__SMITHY_TARGET__,
    shell,
    hash: location.hash,
    store: storage(() => localStorage),
    page: location.href,
  });
  // Signing out in one window of the detached app takes the others to "Connect to a server".
  if (!shell)
    addEventListener("storage", (e) => t.target && (e.key === TARGET || !e.key) && !e.newValue && location.reload());
  unset = t.target ? "" : (t.error ?? "no server set");
  initAuth({ target: t.target ?? { base: "", token: "" }, hash: t.hash });
}

export type AppAuth =
  | { state: "ok" }
  | { state: "down"; error: string }
  | { state: "unset"; error: string }
  | { state: "skew"; target: Target };

// appAuth is the app build's check before it talks: a server is set, takes the token and speaks
// this build's API version (a mismatch offers the server's own UI).
export async function appAuth(): Promise<AppAuth> {
  if (unset) return { state: "unset", error: unset };
  const r = await api("/v1/state");
  if (r.status === 401)
    return { state: "unset", error: "the server refused this token; pair this device again (smithy pair)" };
  if (r.status !== 200) return { state: "down", error: `HTTP ${r.status}` };
  const st = (await r.json().catch(() => ({}))) as { api?: number };
  return compatible(st.api) ? { state: "ok" } : { state: "skew", target: getTarget() };
}
