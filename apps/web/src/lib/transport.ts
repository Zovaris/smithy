// The seam between the app and a daemon: which daemon (Target) and how to reach it (Transport).
// Served by the daemon, base is "" and every call stays same-origin as before. The app build
// (--mode app: the desktop shell and the detached PWA) talks to a daemon on another origin: the
// shell injects its target and may swap in its own fetch and WebSocket; the PWA keeps the target
// it was given in localStorage.

export type Target = { base: string; token: string };
export type Transport = { fetch: typeof fetch; WebSocket: typeof WebSocket };

// API_VERSION is the daemon API this build speaks (daemon.APIVersion in Go).
export const API_VERSION = 1;

// DENIED_EVENT says the daemon answered 401 to this page's token.
export const DENIED_EVENT = "smithy:denied";

let custom: Partial<Transport> = {};

// transport is the injected fetch and WebSocket, else the page's own, looked up at call time.
export function transport(): Transport {
  return { fetch: custom.fetch ?? ((i, n) => fetch(i, n)), WebSocket: custom.WebSocket ?? globalThis.WebSocket };
}

export function setTransport(t: Partial<Transport> | null): void {
  custom = t ?? {};
}

export const compatible = (api: number | undefined): boolean => api === API_VERSION;
