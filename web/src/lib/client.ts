// The one way screens reach the daemon's REST API. Components never call fetch or api() directly:
// they use getJSON / postJSON (or a typed helper in lib built on them). Errors carry the daemon's
// {"error": ...} text when it sends one.
import { api } from "./auth";

async function decode<T>(r: Response): Promise<T> {
  const j = await r.json().catch(() => null);
  if (!r.ok) throw new Error((j && typeof j === "object" && "error" in j && String(j.error)) || `HTTP ${r.status}`);
  return j as T;
}

export const getJSON = <T>(path: string): Promise<T> => api(path).then((r) => decode<T>(r));

export const postJSON = <T = unknown>(path: string, body: unknown = {}): Promise<T> =>
  api(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }).then((r) => decode<T>(r));

// status is a bare reachability probe: the HTTP status of path, or the network error.
export const status = (path: string): Promise<number> => api(path).then((r) => r.status);
