// The daemon's token arrives once in the URL fragment (`smithy web` prints it); it never reaches
// a server log or Referer and is stripped from the address bar. This tab holds it (sessionStorage)
// until the daemon takes it; then the browser remembers it (localStorage, which only this scheme, host
// and port can read; ADR 0022 says why not a cookie) until Settings > Devices signs out.
// Behind tailscale serve there is no token: the proxy's login header authorizes each request.
// The app build (--mode app) reads its daemon from the target instead (transport.ts).
import { DENIED_EVENT, transport, type Target } from "./transport";
import { APP_VERSION, VERSION_EVENT, VERSION_HEADER } from "./version";

type Store = Pick<Storage, "getItem" | "setItem" | "removeItem">;
export const TOKEN = "smithy.token";

// takeToken is this page's token: the link's, else the one this tab holds, else the remembered one.
export function takeToken(hash: string, tab: Store, kept: Store): { token: string; hash: string } {
  const parts = hash.replace(/^#/, "").split("&").filter(Boolean);
  let token = "";
  const rest: string[] = [];
  for (const p of parts) {
    if (p.startsWith("token=")) token = decodeURIComponent(p.slice(6));
    else rest.push(p);
  }
  if (token) tab.setItem(TOKEN, token);
  else token = tab.getItem(TOKEN) || kept.getItem(TOKEN) || "";
  return { token, hash: rest.length ? "#" + rest.join("&") : "" };
}

// settleToken records the daemon's answer. A token it took is remembered; one it refused is forgotten,
// and what comes back is the remembered one still to try ("" when there is none). So a link with a bad
// token never costs the browser its good one.
export function settleToken(token: string, took: boolean, tab: Store, kept: Store): string {
  if (!token) return "";
  if (took) {
    try {
      if (kept.getItem(TOKEN) !== token) kept.setItem(TOKEN, token);
      tab.removeItem(TOKEN);
    } catch {
      /* storage is full or blocked: this tab keeps it */
    }
    return "";
  }
  for (const s of [tab, kept]) if (s.getItem(TOKEN) === token) s.removeItem(TOKEN);
  return kept.getItem(TOKEN) ?? "";
}

export function authHeaders(token: string): Record<string, string> {
  return token ? { Authorization: `Bearer ${token}` } : {};
}

let target: Target = { base: "", token: "" };
let server = "";

export const getTarget = (): Target => target;
export function setTarget(t: Target): void {
  target = t;
}
export const SERVER = "smithy.server";

// serverPath sends a picked server's API through this daemon's /v1/servers/<name> proxy, which
// adds that server's token; "" is this machine. The server list itself is always this machine's.
export function serverPath(path: string, srv: string): string {
  if (!srv || !path.startsWith("/v1/") || path === "/v1/servers" || path.startsWith("/v1/servers/")) return path;
  return `/v1/servers/${encodeURIComponent(srv)}${path}`;
}

export function currentServer(): string {
  return server;
}

// pickServer remembers the server for this tab and reloads into it ("" is this machine).
export function pickServer(srv: string, hash = "#/new"): void {
  try {
    if (srv) sessionStorage.setItem(SERVER, srv);
    else sessionStorage.removeItem(SERVER);
  } catch {
    /* no storage: the pick lasts until the reload */
  }
  location.hash = hash;
  location.reload();
}

// storage is the browser's store, or one that lasts as long as the page when it is blocked.
export function storage(s: () => Storage | undefined): Store {
  try {
    const own = s();
    if (own) return own;
  } catch {
    /* blocked */
  }
  const m = new Map<string, string>();
  return {
    getItem: (k) => m.get(k) ?? null,
    setItem: (k, v) => void m.set(k, v),
    removeItem: (k) => void m.delete(k),
  };
}

const tab = storage(() => sessionStorage);
const kept = storage(() => localStorage);

// settle is settleToken for this page: true when another token is left to try.
export function settle(took: boolean): boolean {
  const next = settleToken(target.token, took, tab, kept);
  if (!took) target = { ...target, token: next };
  return !!next;
}

// forget drops this browser's session: the token here and in every other tab (onOtherTab), and the
// server this tab was on. target keeps the token until the page reloads.
export function forget(): void {
  for (const s of [tab, kept]) s.removeItem(TOKEN);
  tab.removeItem(SERVER);
}

// onOtherTab calls gone when another tab signs this page's session out, and came when one signs in.
export function onOtherTab(gone: () => void, came: () => void): () => void {
  const f = (e: StorageEvent) => {
    if (target.base || (e.key !== TOKEN && e.key !== null)) return;
    if (e.newValue) return came();
    if (!target.token || (e.key && e.oldValue !== target.token)) return;
    tab.removeItem(TOKEN);
    gone();
  };
  // A page the browser kept frozen (Back) heard nothing meanwhile: it looks when it is shown again.
  const back = (e: PageTransitionEvent) => {
    const t = target.token;
    if (e.persisted && t && !target.base && tab.getItem(TOKEN) !== t && kept.getItem(TOKEN) !== t) gone();
  };
  addEventListener("storage", f);
  addEventListener("pageshow", back);
  return () => (removeEventListener("storage", f), removeEventListener("pageshow", back));
}

// initAuth takes the token from the fragment; the app build (target.ts initApp) passes the
// target it found and the fragment without it instead.
export function initAuth(app?: { target: Target; hash: string }): void {
  const r = app ?? takeToken(location.hash, tab, kept);
  target = app ? app.target : { base: "", token: (r as { token: string }).token };
  server = tab.getItem(SERVER) ?? "";
  if (r.hash !== location.hash) history.replaceState(null, "", location.pathname + location.search + r.hash);
}

// liveURL is the live channel with a fresh one-use ticket (socket.ts ticketURL); a picked server's
// goes through this daemon's proxy, which swaps in that server's token.
export const liveURL = () => import("./socket").then((m) => m.ticketURL(target, serverPath("/v1/live", server)));

export const UNREACHABLE = "the daemon is not reachable; start it with smithy daemon, then retry";

// api calls the daemon; a request that never reaches it (daemon down, network gone) fails with
// UNREACHABLE instead of the browser's own wording, and an abort stays an abort.
// A 401 of this daemon's own (not of a picked server behind it) tells the page to check its session.
export function api(path: string, init: RequestInit = {}): Promise<Response> {
  const to = serverPath(path, server);
  return transport()
    .fetch(target.base + to, {
      ...init,
      headers: {
        ...authHeaders(target.token),
        [VERSION_HEADER]: APP_VERSION,
        ...(init.headers as Record<string, string>),
      },
    })
    .then((r) => {
      if (r.status === 426) dispatchEvent(new Event(VERSION_EVENT));
      if (r.status === 401 && to === path && !target.base) dispatchEvent(new Event(DENIED_EVENT));
      return r;
    })
    .catch((e: unknown) => {
      throw (e as Error)?.name === "AbortError" ? e : new Error(UNREACHABLE);
    });
}
