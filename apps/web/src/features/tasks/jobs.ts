// The background tasks' state as the live channel sends it: the "jobs" topic's snapshot is the
// whole list, each event one job's new state; "job/<id>" sends its output as new lines, or (a
// snapshot) all it keeps.
import type { Job, JobOutput, ShellLine } from "../../lib/api.gen";
import type { Push } from "../../lib/socket";

export const byStart = (l: Job[]) => [...l].sort((a, b) => b.started - a.started);

// foldJobs applies one push to the list; ended is the job that just stopped running, if any.
export function foldJobs(l: Job[], m: Push): { list: Job[]; ended?: Job } {
  if (m.method === "snapshot") return { list: byStart((m.data as Job[] | null) ?? []) };
  const j = m.data as Job;
  if (!j?.id) return { list: l };
  const was = l.find((x) => x.id === j.id);
  return {
    list: byStart([j, ...l.filter((x) => x.id !== j.id)]),
    ended: was?.state === "running" && j.state !== "running" ? j : undefined,
  };
}

export function foldOutput(l: ShellLine[], m: Push): ShellLine[] {
  const o = m.data as JobOutput | null;
  return m.method === "snapshot" ? (o?.lines ?? []) : l.concat(o?.lines ?? []);
}

// status is a job's last word: running, stopped, its error, or its exit code.
export const status = (j: Job) =>
  j.state === "running" || j.state === "stopped" ? j.state : j.error || "exit " + j.code;

export const ended = (j: Job) => `Task ${j.id} ${j.state === "done" ? "finished" : j.state}: ${j.cmd}`;
