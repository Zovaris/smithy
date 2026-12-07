// The window's status bar, the bench's bottom line: the live channel, the mode (auto and tend),
// how many sessions work and how many decisions wait, the keys of the view in front, then the
// plan's 5-hour and weekly limits as dot meters and today's spend. Loaded after the first paint.
// A part shows only when the daemon has its number.
import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { currentServer } from "../lib/auth";
import { loadBudget, type Budget } from "../lib/budget";
import { barKeys, barLimits, dots, meter, type BarWindow } from "../lib/shellbar";
import type { Store } from "../lib/store";
import "./shellbar.css";

const ServiceSwitches = lazy(() => import("./services").then((m) => ({ default: m.ServiceSwitches })));
const N = 12;

function Limit({ label, name, w, hot, store }: { label: string; name: string; w?: BarWindow; hot?: boolean; store: Store }) {
  if (!w) return null;
  const m = meter(w.utilization);
  const resets = w.resets_at ? ", resets " + new Date(w.resets_at * 1000).toLocaleString([], { weekday: "short", hour: "numeric", minute: "2-digit" }) : "";
  return (
    <span class="g" title={`${name}: ${m.pct}% used${resets}. Reported by ${store.sessions[w.from]?.title || w.from}.`}>
      {label}<i class={"dotm " + (m.tone || (hot ? "hot" : ""))} style={`--n:${N};--v:${dots(w.utilization, N)}`} role="meter" aria-label={name} aria-valuemin={0} aria-valuemax={100} aria-valuenow={m.pct} /><b>{m.pct}%</b>
    </span>
  );
}

export default function ShellBar({ store, conn, view, working, waiting }: { store: Store; conn: string; view: string; working: number; waiting: number }) {
  const [now, setNow] = useState(() => Date.now() / 1000);
  const [b, setB] = useState<Budget | null>(null);
  useEffect(() => {
    const load = () => (setNow(Date.now() / 1000), void loadBudget().then(setB, () => {}));
    load();
    const t = setInterval(load, 60000);
    return () => clearInterval(t);
  }, [working]);
  const lim = barLimits(store.limits, store.sessions, now);
  const live = conn === "connected";
  return (
    <footer class="statusbar" data-down={live ? undefined : ""} aria-label="Status">
      <span class={"st " + (live ? "done q" : "need")} role="status" title={live ? "Connected: updates arrive live" : undefined}>{live ? "live" : conn}</span>
      {!currentServer() && <Suspense fallback={null}><ServiceSwitches /></Suspense>}
      {working > 0 && <a class="st run" href="#/sessions" title="Sessions working now">{working} working</a>}
      {waiting > 0 && <a class="st need" href="#/decisions" title="Decisions waiting on you">{waiting} need you</a>}
      <span class="keys" aria-hidden="true">{barKeys(view).map(([k, l]) => <span><b>{k}</b>{l}</span>)}</span>
      <Limit label="5h" name="5-hour limit" w={lim.five_hour} hot store={store} />
      <Limit label="week" name="Weekly limit" w={lim.seven_day} store={store} />
      {b && <span class={"g" + (b.cap != null && b.today >= b.cap ? " over" : "")} title={"Reported agent spend today" + (b.cap != null ? `, cap $${b.cap.toFixed(2)} (auto.max_cost_per_day)` : "")}><b>${b.today.toFixed(2)}</b>today</span>}
    </footer>
  );
}
