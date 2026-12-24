// What the Agents page adds to lib/setup: how a CLI is signed in, its version, the skills it lacks.
import { getJSON } from "./client";
import type { Harness, Ready } from "./setup";

export const loadVersion = (agent: string) =>
  getJSON<{ version: string }>(`/v1/agents/${encodeURIComponent(agent)}/version`).then((r) => r.version);

/** binary is the command a CLI is run as: the file it was found at, else what was looked for. */
export const binary = (r: Ready) => (r.ready ? (r.detail.split(/[/\\]/).pop() ?? r.name) : r.detail.split(" ")[0]);

/** harnessOf is what one agent has installed. */
export const harnessOf = (all: Harness[], agent: string) => all.find((h) => h.harness === agent);

export const skillsLine = (h: Harness) =>
  `${h.smithy.length} of ${h.smithy.length + h.missing.length} from smithy` +
  (h.other.length ? `, ${h.other.length} of your own` : "");

/** split is the CLIs that can run, the ones that are not installed, and the API providers. */
export function split(agents: Ready[]) {
  const cli = agents.filter((a) => a.kind === "cli");
  return {
    ready: cli.filter((a) => a.ready),
    missing: cli.filter((a) => !a.ready),
    api: agents.filter((a) => a.kind === "api"),
  };
}
