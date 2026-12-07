// The window's status bar, the bench's bottom line: the live channel, the mode (auto and tend),
// how many sessions work and how many decisions wait, the keys of the view in front, then an
// agent's plan limits as dot meters (the agent of the session in front, else the most used one)
// and today's spend. Loaded after the first paint. A meter shows only a number the agent reported;
// an agent with none is named, and says so on hover.
import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { currentServer } from "../lib/auth";
import { loadBudget, type Budget } from "../lib/budget";
import { getJSON } from "../lib/client";
import { barAgent, barKeys, dots, meter, windowName, type AgentLimits, type LimitWindow } from "../lib/shellbar";
import type { Store } from "../lib/store";
import "./shellbar.css";

const ServiceSwitches = lazy(() => import("./services").then((m) => ({ default: m.ServiceSwitches })));
const N = 12;
const when = (t: number) => new Date(t * 1000).toLocaleString([], { weekday: "short", hour: "numeric", minute: "2-digit" });
const SOURCE: Record<string, string> = { session: "its last turn", cli: "its CLI" };

function Limit({ a, w, hot }: { a: AgentLimits; w: LimitWindow; hot?: boolean }) {
  const m = meter(w.utilization), [label, name] = windowName(w);
  return (
    <span class="g" title={`${a.agent} ${name}: ${m.pct}% used${w.resets_at ? ", resets " + when(w.resets_at) : ""}. Reported by ${SOURCE[a.source ?? ""] ?? a.agent}.`}>
      {label}<i class={"dotm " + (m.tone || (hot ? "hot" : ""))} style={`--n:${N};--v:${dots(w.utilization, N)}`} role="meter" aria-label={`${a.agent} ${name}`} aria-valuemin={0} aria-valuemax={100} aria-valuenow={m.pct} /><b>{m.pct}%</b>
    </span>
  );
}

export default function ShellBar({ store, conn, view, agent, working, waiting }: { store: Store; conn: string; view: string; agent?: string; working: number; waiting: number }) {
  const [now, setNow] = useState(() => Date.now() / 1000);
  const [b, setB] = useState<Budget | null>(null);
  const [lim, setLim] = useState<AgentLimits[]>();
  useEffect(() => {
    const load = () => (setNow(Date.now() / 1000), void loadBudget().then(setB, () => {}), void getJSON<{ agents: AgentLimits[] }>("/v1/usage/limits").then((r) => setLim(r.agents), () => {}));
    load();
    const t = setInterval(load, 60000);
    return () => clearInterval(t);
  }, [working, store.limits]);
  const a = barAgent(lim, agent, now);
  const live = conn === "connected";
  return (
    <footer class="statusbar" data-down={live ? undefined : ""} aria-label="Status">
      <span class={"st " + (live ? "done q" : "need")} role="status" title={live ? "Connected: updates arrive live" : undefined}>{live ? "live" : conn}</span>
      {!currentServer() && <Suspense fallback={null}><ServiceSwitches /></Suspense>}
      {working > 0 && <a class="st run" href="#/sessions" title="Sessions working now">{working} working</a>}
      {waiting > 0 && <a class="st need" href="#/decisions" title="Decisions waiting on you">{waiting} need you</a>}
      <span class="keys" aria-hidden="true">{barKeys(view).map(([k, l]) => <span><b>{k}</b>{l}</span>)}</span>
      {a && <span class="g who" title={a.windows.length ? `Plan limits of ${a.agent}` : `No limit data: ${a.agent} has not reported a plan limit to smithy.`}>{a.agent}</span>}
      {a?.limited_until && <span class="g lim" title={`An account of ${a.agent} hit its usage limit (smithy pool).`}>limited until {when(a.limited_until)}</span>}
      {a?.windows.map((w, i) => <Limit a={a} w={w} hot={i === 0} />)}
      {b && <span class={"g" + (b.cap != null && b.today >= b.cap ? " over" : "")} title={"Reported agent spend today" + (b.cap != null ? `, cap $${b.cap.toFixed(2)} (auto.max_cost_per_day)` : "")}><b>${b.today.toFixed(2)}</b>today</span>}
    </footer>
  );
}
