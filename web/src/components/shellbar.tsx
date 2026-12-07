// The window's status bar, the bench's bottom line: the live channel, the mode (auto and tend),
// how many sessions work and how many decisions wait, the keys of the view in front, then an
// agent's plan limits as dot meters (the agent of the session in front, else the most used one)
// and today's spend. Loaded after the first paint. A meter shows only a number the agent reported;
// an agent with none is named, and says so on hover.
import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { currentServer } from "../lib/auth";
import { loadBudget, type Budget } from "../lib/budget";
import { agentName, barAgent, barKeys, type AgentLimits } from "../lib/shellbar";
import type { Store } from "../lib/store";
import { from, loadLimits, Meter, none, when } from "./limits";
import "./shellbar.css";

const ServiceSwitches = lazy(() => import("./services").then((m) => ({ default: m.ServiceSwitches })));

export default function ShellBar({ store, conn, view, agent, working, waiting }: { store: Store; conn: string; view: string; agent?: string; working: number; waiting: number }) {
  const [now, setNow] = useState(() => Date.now() / 1000);
  const [b, setB] = useState<Budget | null>(null);
  const [lim, setLim] = useState<AgentLimits[]>();
  useEffect(() => {
    const load = () => (setNow(Date.now() / 1000), void loadBudget().then(setB, () => {}), void loadLimits().then(setLim, () => {}));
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
      {a && <span class="g who" title={a.windows.length ? `Plan limits of ${agentName(a.agent)}, reported by ${from(a)}` : none(a)}>{agentName(a.agent)}</span>}
      {a?.limited_until && <span class="g lim" title={`An account of ${agentName(a.agent)} hit its usage limit (smithy pool).`}>limited until {when(a.limited_until)}</span>}
      {a?.windows.map((w, i) => <Meter a={a} w={w} hot={i === 0} />)}
      {a?.spend_today != null && <span class="g" title={`Spend today at ${agentName(a.agent)}, reported by ${from(a)}`}><b>${a.spend_today.toFixed(2)}</b>{agentName(a.agent)}</span>}
      {b && <span class={"g" + (b.cap != null && b.today >= b.cap ? " over" : "")} title={"Reported agent spend today" + (b.cap != null ? `, cap $${b.cap.toFixed(2)} (auto.max_cost_per_day)` : "")}><b>${b.today.toFixed(2)}</b>today</span>}
    </footer>
  );
}
