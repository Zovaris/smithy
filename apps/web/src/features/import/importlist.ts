// What the /import picker shows: the sessions other harnesses left on the daemon's machine, grouped
// by harness in the order and names of the TUI's importpick.go.
import type { ImportableSession } from "../../lib/api.gen";
import type { Ready } from "../../lib/setup";

export const HARNESSES = [
  ["claude", "Claude Code"],
  ["codex", "Codex"],
  ["opencode", "OpenCode"],
];

export type Group = { harness: string; name: string; rows: ImportableSession[] };

export function groups(l: ImportableSession[]): Group[] {
  const known = HARNESSES.map(([h]) => h);
  const rest = [...new Set(l.map((x) => x.harness).filter((h) => !known.includes(h)))];
  return [...HARNESSES, ...rest.map((h) => [h, h])]
    .map(([harness, name]) => ({
      harness,
      name,
      rows: l.filter((x) => x.harness === harness).sort((a, b) => Date.parse(b.updated) - Date.parse(a.updated)),
    }))
    .filter((g) => g.rows.length);
}

// targets are the agents a session can start on: the usual one (""), then each ready agent.
export const targets = (agents: Ready[]) => [
  { value: "", label: "The usual agent" },
  ...agents.filter((a) => a.ready).map((a) => ({ value: a.name, label: a.display ?? a.name })),
];
