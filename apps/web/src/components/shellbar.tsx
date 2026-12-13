// The window's status bar, the bench's bottom line: the live channel, the mode (auto and tend),
// how many sessions work and how many decisions wait, the keys of the view in front, then an
// plan limits (always there: the fullest 5-hour window of any agent, a click away from every
// agent's windows) and today's spend. Loaded after the first paint. A meter shows only a number an
// agent reported.
import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { currentServer } from "../lib/auth";
import { loadBudget, type Budget } from "../lib/budget";
import { Popover } from "@zovaris/sephiro/popover";
import "@zovaris/sephiro/css/popover.css";
import { agentName, barKeys, topWindow, usageAgents, type AgentLimits } from "../lib/shellbar";
import type { Store } from "../lib/store";
import { from, loadLimits, Meter, UsageMenu, when } from "./limits";
import "./shellbar.css";

const ServiceSwitches = lazy(() => import("./services").then((m) => ({ default: m.ServiceSwitches })));

export default function ShellBar({
  store,
  conn,
  view,
  working,
  waiting,
}: {
  store: Store;
  conn: string;
  view: string;
  working: number;
  waiting: number;
}) {
  const [now, setNow] = useState(() => Date.now() / 1000);
  const [b, setB] = useState<Budget | null>(null);
  const [lim, setLim] = useState<AgentLimits[]>();
  const [old, setOld] = useState(false);
  useEffect(() => {
    const load = () => (
      setNow(Date.now() / 1000),
      void loadBudget().then(setB, () => {}),
      void loadLimits().then(
        (l) => (setLim(l), setOld(false)),
        () => setOld(true),
      )
    );
    load();
    const t = setInterval(load, 60000);
    return () => clearInterval(t);
  }, [working, store.limits]);
  const as = usageAgents(old ? undefined : lim, store.limits, now);
  const top = topWindow(as),
    hit = as.find((x) => x.limited_until),
    spent = as.filter((x) => x.spend_today != null);
  const live = conn === "connected";
  return (
    <footer class="statusbar" data-down={live ? undefined : ""} aria-label="Status">
      <span
        class={"st " + (live ? "done q" : "need")}
        role="status"
        title={live ? "Connected: updates arrive live" : undefined}
      >
        {live ? "live" : conn}
      </span>
      {!currentServer() && (
        <Suspense fallback={null}>
          <ServiceSwitches />
        </Suspense>
      )}
      {working > 0 && (
        <a class="st run" href="#/sessions" title="Sessions working now">
          {working} working
        </a>
      )}
      {waiting > 0 && (
        <a class="st need" href="#/decisions" title="Decisions waiting on you">
          {waiting} need you
        </a>
      )}
      <span class="keys" aria-hidden="true">
        {barKeys(view).map(([k, l]) => (
          <span>
            <b>{k}</b>
            {l}
          </span>
        ))}
      </span>
      {hit && (
        <span class="g lim" title={`An account of ${agentName(hit.agent)} hit its usage limit (smithy pool).`}>
          limited until {when(hit.limited_until!)}
        </span>
      )}
      <Popover
        className="use-pop"
        placement="end"
        ariaLabel="Plan limits"
        trigger={
          <span
            class="use-btn"
            title={
              top
                ? `Plan limits: ${agentName(top.a.agent)} is the fullest. Open for every agent.`
                : "Plan limits of every agent"
            }
          >
            {top ? (
              <>
                <span class="t3">{agentName(top.a.agent)}</span>
                <Meter a={top.a} w={top.w} hot />
              </>
            ) : (
              <span>limits</span>
            )}
          </span>
        }
      >
        <UsageMenu agents={as} old={old} />
      </Popover>
      {spent.map((x) => (
        <span class="g" title={`Spend today at ${agentName(x.agent)}, reported by ${from(x)}`}>
          <b>${x.spend_today!.toFixed(2)}</b>
          {agentName(x.agent)}
        </span>
      ))}
      {b && (
        <span
          class={"g" + (b.cap != null && b.today >= b.cap ? " over" : "")}
          title={
            "Reported agent spend today" + (b.cap != null ? `, cap $${b.cap.toFixed(2)} (auto.max_cost_per_day)` : "")
          }
        >
          <b>${b.today.toFixed(2)}</b>today
        </span>
      )}
    </footer>
  );
}
