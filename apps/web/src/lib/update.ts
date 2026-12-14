// What the version gate offers (components/gate): which side is behind and its one-click update.
// Loaded with the gate only.
import { postJSON } from "./client";
import { transport } from "./transport";
import { sameVersion, type VersionSkew } from "./version";

export const vtag = (v: string) => (v ? "v" + v.trim().replace(/^v/, "") : "an older version");

// older reports whether version a comes before b; an empty a (a daemon too old to say) is older.
export function older(a: string, b: string): boolean {
  if (!a) return true;
  const pa = a.replace(/^v/, "").split(".").map(Number);
  const pb = b.replace(/^v/, "").split(".").map(Number);
  for (let i = 0; i < Math.min(pa.length, pb.length); i++) if (pa[i] !== pb[i]) return (pa[i] || 0) < (pb[i] || 0);
  return pa.length < pb.length;
}

// Where the page runs: served by the daemon (not the app build), in the desktop shell, and whether
// the daemon is on this machine (its host is loopback).
export type Where = { appBuild: boolean; desktop: boolean; local: boolean; host: string };

// reload: the daemon serves its own matching build; desktop: the app's own updater; daemon: POST
// /v1/update on this machine's daemon; command: a daemon elsewhere is updated there.
export type UpdatePlan = {
  title: string;
  text: string;
  action: "reload" | "desktop" | "daemon" | "command";
  label: string;
  command?: string;
};

export function updatePlan(s: VersionSkew, w: Where): UpdatePlan {
  const title = `This app is ${vtag(s.app)}, the daemon is ${vtag(s.daemon)}.`;
  const daemonOlder = older(s.daemon, s.app);
  if (!w.appBuild)
    return {
      title,
      text: "Update to continue: the daemon serves its own version of this page.",
      action: "reload",
      label: "Reload",
    };
  if (!daemonOlder) {
    if (w.desktop)
      return {
        title,
        text: "Update to continue: the app installs the new version and restarts.",
        action: "desktop",
        label: "Update the app",
      };
    return {
      title,
      text: "Update to continue: reload to fetch this app's new version.",
      action: "reload",
      label: "Reload",
    };
  }
  if (w.local)
    return {
      title,
      text: "Update to continue: the daemon updates itself and restarts.",
      action: "daemon",
      label: "Update the daemon",
      command: "smithy update",
    };
  return {
    title,
    text: `Update to continue: run this on ${w.host}, then reload.`,
    action: "command",
    label: "Reload",
    command: "smithy update",
  };
}

export const isLoopback = (host: string) => host === "localhost" || host === "127.0.0.1" || host === "[::1]";

// updateDaemon asks this machine's daemon to update (POST /v1/update) and waits, up to three
// minutes, until hello answers with this build's version; "" when it does, else why not.
export async function updateDaemon(base: string, app: string, host: string, every = 2000): Promise<string> {
  try {
    await postJSON("/v1/update");
  } catch (e) {
    return `${(e as Error).message}. Run smithy update on ${host}, then reload.`;
  }
  for (let i = 0; i < 180_000 / every; i++) {
    await new Promise((r) => setTimeout(r, every));
    const r = await transport()
      .fetch(base + "/v1/hello")
      .catch(() => null);
    const v = r?.ok ? ((await r.json().catch(() => ({}))) as { version?: string }).version : undefined;
    if (v && sameVersion(app, v)) return "";
  }
  return "The daemon did not come back on the new version; see ~/.smithy/update.log.";
}
