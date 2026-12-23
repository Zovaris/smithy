// The daemon calls behind the TUI commands the web now has: a session's model and effort, `!cmd`,
// pasted images, /ask, settings, API keys, serve, and doctor.
import { api } from "./auth";
import type { SettingRow } from "./parity";
import type { Sess } from "./store";

async function call(method: string, path: string, body?: unknown): Promise<any> {
  const r = await api(
    path,
    body === undefined
      ? { method }
      : { method, headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) },
  );
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || `HTTP ${r.status}`);
  return j;
}

const sid = (id: string) => "/v1/sessions/" + encodeURIComponent(id);

export const setSessionModel = (id: string, model: string, effort: string): Promise<Sess> =>
  call("PUT", sid(id) + "/model", { model, effort });
export const addLink = (id: string, ref: string) => call("POST", sid(id) + "/links", { ref });
// forkSession starts a new session with the conversation up to message at (its event seq).
export const forkSession = (id: string, at: number): Promise<Sess> => call("POST", sid(id) + "/fork", { at });
// cutSession continues the session in a new one that starts from its compact summary.
export const cutSession = (id: string): Promise<Sess> => call("POST", sid(id) + "/cut", {});
export const setSessionGoal = (id: string, goal: string): Promise<Sess> => call("PUT", sid(id) + "/goal", { goal });
// runShell runs `!cmd` in the session folder; the run comes back and reaches every client as a
// session_shell event. background (`!&cmd`) starts it as a background task.
export const runShell = (id: string, cmd: string, background = false): Promise<import("./store").Shell> =>
  call("POST", sid(id) + "/shell", { cmd, background });
// stopJob stops a background task.
export const stopJob = (id: string): Promise<unknown> =>
  call("POST", "/v1/jobs/" + encodeURIComponent(id) + "/stop", {});

// uploadImage sends a pasted or dropped image to the session's daemon, this machine's or a
// picked server's, and gives the path that goes with the next message.
export async function uploadImage(f: Blob, session = ""): Promise<string> {
  if (f.size > 32 << 20) throw new Error("image over 32 MiB");
  if (!/^image\/(png|jpeg|gif|webp)$/.test(f.type)) throw new Error("only png, jpeg, gif or webp images");
  const b = new Uint8Array(await f.arrayBuffer());
  let s = "";
  for (let i = 0; i < b.length; i += 0x8000) s += String.fromCharCode(...b.subarray(i, i + 0x8000));
  return (await call("POST", session ? sid(session) + "/images" : "/v1/images", { data: btoa(s) })).path;
}

// sampleAsk is /ask: a question pinned so you can see and try how decisions work.
export const sampleAsk = (q: string) =>
  call("POST", "/v1/asks", {
    id: "ask:web-" + Date.now().toString(36),
    question: q || "Ship the sample change?",
    options: ["yes", "no"],
  });

export type Settings = {
  settings: SettingRow[];
  keys: { service: string; masked: string }[];
  serve: boolean;
  prompt?: { path: string; active: boolean };
};
export const loadSettings = (): Promise<Settings> => call("GET", "/v1/settings");
export const setSetting = (k: string, v: string) => call("PUT", "/v1/settings/" + encodeURIComponent(k), { value: v });
export const unsetSetting = (k: string) => call("DELETE", "/v1/settings/" + encodeURIComponent(k));
export const setKey = (svc: string, key: string) => call("PUT", "/v1/keys/" + encodeURIComponent(svc), { key });
export const removeKey = (svc: string) => call("DELETE", "/v1/keys/" + encodeURIComponent(svc));
export type ProviderTest = { ok: boolean; models: string[]; error?: string };
export const testProvider = (name: string): Promise<ProviderTest> =>
  call("POST", "/v1/providers/" + encodeURIComponent(name) + "/test", {});
// removeProvider drops a custom provider's settings, then its key.
export async function removeProvider(name: string) {
  for (const f of ["url", "protocol", "models", "harness"]) await unsetSetting("provider." + name + "." + f);
  await removeKey("provider-" + name);
}
/** The roster (models, tiers, roles, limits): read with built-in roles filled in, saved whole. */
export const loadRoster = (): Promise<import("./roles").RosterView> => call("GET", "/v1/roster");
export const saveRoster = (roster: import("./roles").Roster) => call("PUT", "/v1/roster", { roster });
export const setServe = (on: boolean) => call("PUT", "/v1/serve", { on });
export const runDoctor = (): Promise<{ lines: string[] }> => call("GET", "/v1/doctor");
export const tokenUsage = <R>(session: string): Promise<R> =>
  call("GET", "/v1/usage?session=" + encodeURIComponent(session));
export const loadChannels = (): Promise<import("./api.gen").ChannelList> => call("GET", "/v1/connect/channels");
/** Sends a test message to the channel with this key, or to every one. */
export const connectTest = (channel = ""): Promise<import("./api.gen").ConnectTestResult> =>
  call("POST", "/v1/connect/test", { channel });
