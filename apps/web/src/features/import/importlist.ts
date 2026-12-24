// What the Import page shows: the sessions other harnesses left on the daemon's machine, grouped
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

// found narrows the sessions to one harness ("" is all) and to those whose title or folder holds q.
export function found(l: ImportableSession[], harness: string, q: string): ImportableSession[] {
  const f = q.trim().toLowerCase();
  return groups(l)
    .flatMap((g) => g.rows)
    .filter(
      (s) =>
        (!harness || s.harness === harness) && (s.title + " " + (s.dir ?? "") + " " + s.id).toLowerCase().includes(f),
    )
    .sort((a, b) => Date.parse(b.updated) - Date.parse(a.updated));
}

export const harnessName = (h: string) => HARNESSES.find((x) => x[0] === h)?.[1] ?? h;

// targets are the agents a session can start on: the usual one (""), then each ready agent.
export const targets = (agents: Ready[]) => [
  { value: "", label: "The usual agent" },
  ...agents.filter((a) => a.ready).map((a) => ({ value: a.name, label: a.display ?? a.name })),
];
