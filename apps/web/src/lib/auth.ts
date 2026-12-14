// The daemon's token arrives once in the URL fragment (`smithy web` prints it); it never reaches
// a server log or Referer. It is kept in sessionStorage and stripped from the address bar.
// Behind tailscale serve there is no token: the proxy's login header authorizes each request.
// The app build (--mode app) reads its daemon from the target instead (transport.ts).
import { transport, type Target } from "./transport";
import { APP_VERSION, VERSION_EVENT, VERSION_HEADER } from "./version";

type Store = Pick<Storage, "getItem" | "setItem">;
const KEY = "smithy.token";

export function takeToken(hash: string, store: Store): { token: string; hash: string } {
  const parts = hash.replace(/^#/, "").split("&").filter(Boolean);
  let token = "";
  const rest: string[] = [];
  for (const p of parts) {
    if (p.startsWith("token=")) token = decodeURIComponent(p.slice(6));
    else rest.push(p);
  }
  if (token) store.setItem(KEY, token);
  else token = store.getItem(KEY) ?? "";
  return { token, hash: rest.length ? "#" + rest.join("&") : "" };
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
const SERVER = "smithy.server";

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

export function storage(s: () => Storage): Store {
  try {
    return s();
  } catch {
    const m = new Map<string, string>();
    return { getItem: (k) => m.get(k) ?? null, setItem: (k, v) => void m.set(k, v) };
  }
}

// initAuth takes the token from the fragment; the app build (target.ts initApp) passes the
// target it found and the fragment without it instead.
export function initAuth(app?: { target: Target; hash: string }): void {
  const store = storage(() => sessionStorage);
  const r = app ?? takeToken(location.hash, store);
  target = app ? app.target : { base: "", token: (r as { token: string }).token };
  server = store.getItem(SERVER) ?? "";
  if (r.hash !== location.hash) history.replaceState(null, "", location.pathname + location.search + r.hash);
}

// liveURL is the live channel with a fresh one-use ticket (socket.ts ticketURL); a picked server's
// goes through this daemon's proxy, which swaps in that server's token.
export const liveURL = () => import("./socket").then((m) => m.ticketURL(target, serverPath("/v1/live", server)));

export const UNREACHABLE = "the daemon is not reachable; start it with smithy daemon, then retry";

// api calls the daemon; a request that never reaches it (daemon down, network gone) fails with
// UNREACHABLE instead of the browser's own wording, and an abort stays an abort.
export function api(path: string, init: RequestInit = {}): Promise<Response> {
  return transport()
    .fetch(target.base + serverPath(path, server), {
      ...init,
      headers: {
        ...authHeaders(target.token),
        [VERSION_HEADER]: APP_VERSION,
        ...(init.headers as Record<string, string>),
      },
    })
    .then((r) => (r.status === 426 && dispatchEvent(new Event(VERSION_EVENT)), r))
    .catch((e: unknown) => {
      throw (e as Error)?.name === "AbortError" ? e : new Error(UNREACHABLE);
    });
}
