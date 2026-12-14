// /handoff [to <agent>] [path], loaded on first use: a subagent writes the open session's handoff
// file and, with `to`, a session on that harness starts from it and opens. The TUI's handoff.go.
import type { Handoff } from "../../lib/api.gen";
import { postJSON } from "../../lib/client";
import { go } from "../../lib/router";

// args splits the argument into the harness after "to" and the path, as the TUI's handoffArgs.
export function args(arg: string): { to: string; path: string } {
  const f = arg.split(/\s+/).filter(Boolean);
  let to = "";
  const rest: string[] = [];
  for (let i = 0; i < f.length; i++) {
    if (f[i] === "to" && i + 1 < f.length && !to) to = f[++i];
    else rest.push(f[i]);
  }
  return { to, path: rest.join(" ") };
}

// done is what the composer note says once the daemon answers.
export const done = (h: Handoff): string =>
  h.migrated
    ? "continued in session " + h.migrated + " on " + [h.agent, h.model].filter(Boolean).join(" ") + " from " + h.path
    : "handoff written: " + h.path;

export async function run(id: string, arg: string, note: (n: string) => void): Promise<void> {
  const { to, path } = args(arg);
  note(to ? "writing the handoff for " + to + "…" : "writing the handoff…");
  try {
    const h = await postJSON<Handoff>("/v1/sessions/" + encodeURIComponent(id) + "/handoff", { to, path });
    if (h.migrated) go({ name: "session", id: h.migrated });
    note(done(h));
  } catch (e) {
    note("could not write the handoff: " + String((e as Error).message ?? e));
  }
}
