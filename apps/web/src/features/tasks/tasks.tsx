// What keeps running past the chat: a command sent to the background, or one an agent left going. The
// list comes over the live channel; opening one shows its output as it arrives.
import { useEffect, useState } from "preact/hooks";
import { Btn, Fold, Grp, I } from "../../kit/kit";
import { stopJob } from "../../lib/actions";
import type { Job, ShellLine } from "../../lib/api.gen";
import { withSock } from "../../lib/live";
import { fails, notify } from "../../lib/notify";
import { took } from "../chat/shellblock";
import { ended, foldJobs, foldOutput, status } from "./jobs";
import "./tasks.css";

// One list for the whole page, so what ends is told once.
let jobs: Job[] = [];
let off: (() => void) | undefined;
const subs = new Set<(l: Job[]) => void>();
function listen() {
  const since = Date.now();
  off ??= withSock((s) =>
    s.on("jobs", (m) => {
      const r = foldJobs(jobs, m);
      jobs = r.list;
      subs.forEach((f) => f(jobs));
      const say = r.ended && (m.ts ?? 0) >= since && ended(r.ended);
      if (say) notify(say);
    }),
  );
}
export function useJobs(): Job[] {
  const [l, set] = useState(jobs);
  useEffect(() => {
    subs.add(set);
    listen();
    set(jobs);
    return () => void subs.delete(set);
  }, []);
  return l;
}

// The output stays when the list closes: the channel goes on from where it was.
const out = new Map<string, ShellLine[]>();
function Output({ j }: { j: Job }) {
  const [lines, setLines] = useState(out.get(j.id) ?? []);
  useEffect(() => {
    const keep = (l: ShellLine[]) => (out.set(j.id, l), setLines(l));
    return withSock((s) => s.on("job/" + j.id, (m) => keep(foldOutput(out.get(j.id) ?? [], m))));
  }, [j.id]);
  return (
    <pre class="jb-out" aria-live="polite">
      {lines.length
        ? lines.slice(-200).map((l) => <span class={l.err ? "e" : ""}>{l.text + "\n"}</span>)
        : "Nothing yet."}
    </pre>
  );
}

export default function Tasks({ session }: { session?: string }) {
  const l = useJobs().filter((j) => !session || !j.session || j.session === session);
  const [open, setOpen] = useState("");
  const [, tick] = useState(0);
  const live = l.some((j) => j.state === "running");
  useEffect(() => {
    if (!live) return;
    const t = setInterval(() => tick((n) => n + 1), 1000);
    return () => clearInterval(t);
  }, [live]);
  if (!l.length)
    return session ? (
      <Grp t="In the background">
        <p class="nil">Nothing. Start a message with !& to run a command here while you go on.</p>
      </Grp>
    ) : null;
  return (
    <Grp t="In the background">
      {l.slice(0, 8).map((j) => (
        <div class="jb-row" key={j.id}>
          <div class="row go">
            <span class="ic s">
              <I n="terminal" z={16} />
            </span>
            <button
              type="button"
              class="tx"
              aria-expanded={open === j.id}
              title={j.cmd}
              onClick={() => setOpen(open === j.id ? "" : j.id)}
            >
              <b class="cut">{j.cmd}</b>
              <span class="d cut">
                {j.state === "running" ? "Running for " : status(j).replace(/^./, (c) => c.toUpperCase()) + ", "}
                {took(j.state === "running" ? Date.now() - j.started : j.took_ms)}
                {j.agent ? ", by the agent" : ""}
              </span>
            </button>
            {j.state === "running" && (
              <span class="rt">
                <Btn s i="stop" on={() => void stopJob(j.id).catch(fails("Could not stop it"))}>
                  Stop
                </Btn>
              </span>
            )}
          </div>
          <Fold open={open === j.id}>
            <Output j={j} />
          </Fold>
        </div>
      ))}
    </Grp>
  );
}
