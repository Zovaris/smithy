// Tasks is the sidebar's background tasks: commands the daemon keeps running past the chat
// (`!&cmd`, a `!cmd` past shell.background_after, a long agent command). The live channel's
// "jobs" topic keeps the list and a toast says when one ends; opening one streams its output
// ("job/<id>"); stop kills it. Without the socket (SSE) it polls. Nothing shows while there are
// no tasks.
import { Button } from "@zovaris/sephiro/button";
import "@zovaris/sephiro/css/button.css";
import { useEffect, useState } from "preact/hooks";
import type { Job, ShellLine } from "../../lib/api.gen";
import { stopJob } from "../../lib/actions";
import { get, getJSON } from "../../lib/client";
import { sock } from "../../lib/live";
import { notify } from "../../lib/notify";
import { took } from "../chat/shellblock";
import { byStart, ended, foldJobs, foldOutput, status } from "./jobs";
import "./tasks.css";

// out keeps each opened task's lines across remounts, as the socket resumes its topic.
const out = new Map<string, ShellLine[]>();

function Output({ j }: { j: Job }) {
  const [lines, setLines] = useState(out.get(j.id) ?? []);
  useEffect(() => {
    const keep = (l: ShellLine[]) => (out.set(j.id, l), setLines(l));
    const s = sock;
    if (s) return s.on("job/" + j.id, (m) => keep(foldOutput(out.get(j.id) ?? [], m)));
    const load = () => getJSON<Job>("/v1/jobs/" + encodeURIComponent(j.id)).then((x) => keep(x.lines ?? []), () => {});
    load();
    const t = setInterval(load, 2000);
    return () => clearInterval(t);
  }, [j.id]);
  return <pre class="out" aria-live="polite">{(lines.length ? lines.slice(-200) : [{ text: "(no output yet)" }]).map((l, i) => <span key={i} class={l.err ? "e" : undefined}>{l.text + "\n"}</span>)}</pre>;
}

export default function Tasks() {
  const [jobs, setJobs] = useState<Job[]>([]);
  const [open, setOpen] = useState("");
  const [, tick] = useState(0);
  useEffect(() => {
    const since = Date.now();
    const load = () => get("/v1/jobs").then((l) => setJobs(byStart(l ?? [])), () => {});
    const s = sock;
    if (!s) {
      load();
      const t = setInterval(load, 3000);
      return () => clearInterval(t);
    }
    let cur: Job[] = [];
    return s.on("jobs", (m) => {
      const r = foldJobs(cur, m);
      cur = r.list;
      setJobs(cur);
      if (r.ended && (m.ts ?? 0) >= since) notify(ended(r.ended));
    });
  }, []);
  const running = jobs.some((j) => j.state === "running");
  useEffect(() => {
    if (!running) return;
    const t = setInterval(() => tick((n) => n + 1), 1000);
    return () => clearInterval(t);
  }, [running]);
  if (!jobs.length) return null;
  return (
    <div class="grp tasks" id="tasks" tabIndex={-1}>
      <h4>Background tasks<span class="sp" /><span class="mono">{jobs.filter((j) => j.state === "running").length || jobs.length}</span></h4>
      {jobs.slice(0, 8).map((j) => (
        <div class={"task " + j.state} key={j.id}>
          <button type="button" class="row" aria-expanded={open === j.id} onClick={() => setOpen(open === j.id ? "" : j.id)} title={j.cmd}>
            <span class="c">{j.cmd}</span>
            <span class="m">{j.id}{j.agent ? " · agent" : ""} · {status(j)} · {took(j.state === "running" ? Date.now() - j.started : j.took_ms)}</span>
          </button>
          {open === j.id && (
            <div class="body">
              <Output j={j} />
              {j.state === "running" && <Button variant="secondary" size="sm" onClick={() => stopJob(j.id).catch(() => {})}>Stop</Button>}
            </div>
          )}
        </div>
      ))}
    </div>
  );
}
