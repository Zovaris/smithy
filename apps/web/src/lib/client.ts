// The one way screens reach the daemon's REST API. Components never call fetch or api() directly:
// they use getJSON / postJSON (or a typed helper in lib built on them). Errors carry the daemon's
// {"error": ...} text when it sends one.
import { api } from "./auth";
import type { BotList, Job, PlanList, ProjectList, SessionList, Setup, State, StatsReport, TaskBoard } from "./api.gen";

// Routes maps the GET paths with generated types (tools/gen-ts) to their payloads; get() is typed
// by it. Paths without a Go-generated type still use getJSON<T>.
export type Routes = {
  "/v1/bots": BotList;
  "/v1/projects": ProjectList;
  "/v1/state": State;
  "/v1/sessions": SessionList;
  "/v1/setup": Setup;
  "/v1/tasks": TaskBoard;
  "/v1/jobs": Job[];
  "/v1/stats": StatsReport;
  "/v1/plans": PlanList;
};

async function decode<T>(r: Response): Promise<T> {
  const j = await r.json().catch(() => null);
  if (!r.ok) throw new Error((j && typeof j === "object" && "error" in j && String(j.error)) || `HTTP ${r.status}`);
  return j as T;
}

export const getJSON = <T>(path: string): Promise<T> => api(path).then((r) => decode<T>(r));

export const get = <P extends keyof Routes>(path: P): Promise<Routes[P]> => getJSON<Routes[P]>(path);

// send is a JSON request with a body; postJSON is send("POST", …).
export const send = <T = unknown>(method: string, path: string, body: unknown = {}): Promise<T> =>
  api(path, { method, headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }).then((r) =>
    decode<T>(r),
  );

export const postJSON = <T = unknown>(path: string, body: unknown = {}): Promise<T> => send<T>("POST", path, body);

// status is a bare reachability probe: the HTTP status of path, or the network error.
export const status = (path: string): Promise<number> => api(path).then((r) => r.status);
