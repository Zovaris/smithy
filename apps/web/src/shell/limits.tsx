// The subscriptions: one ring for each agent with its mark inside, and its windows with when each
// one renews. Only what an agent, its CLI or your usage script reported.
import { useEffect, useMemo, useState } from "preact/hooks";
import { loadLimits, none, when } from "../components/limits";
import { Dial, Harness } from "../kit/kit";
import type { Live } from "../lib/live";
import { type AgentLimits, usageAgents, windowName } from "../lib/shellbar";
import { agentName } from "../lib/store";

/** useLimits is every agent's limits, read again each minute and when a turn ends. */
export function useLimits(live: Live): AgentLimits[] {
  const [l, set] = useState<AgentLimits[]>();
  const [now, setNow] = useState(() => Date.now() / 1000);
  useEffect(() => {
    const load = () => {
      setNow(Date.now() / 1000);
      void loadLimits().then(set, () => {});
    };
    load();
    const t = setInterval(load, 60000);
    return () => clearInterval(t);
  }, [live.store.limits]);
  return useMemo(() => usageAgents(l, live.store.limits, now), [l, live.store.limits, now]);
}
/** full is how full an agent's nearest limit is: its 5 hours, else its fullest window; -1 when it reports none. */
export const full = (a: AgentLimits) =>
  a.limited_until
    ? 100
    : (a.windows.find((w) => w.id === "five_hour")?.utilization ??
      Math.max(-1, ...a.windows.map((w) => w.utilization)));

export const Limits = ({ of }: { of: AgentLimits[] }) => (
  <>
    {of.map((a) => (
      <div class="lrow" key={a.agent}>
        <Dial v={full(a)} z={40}>
          <Harness a={a.agent} z={37.6} />
        </Dial>
        <div class="tx">
          <b>{agentName(a.agent)}</b>
          <span class="d">
            {a.limited_until
              ? `Limited until ${when(a.limited_until)}`
              : `${a.turns} message${a.turns === 1 ? "" : "s"} in 7 days`}
          </span>
        </div>
        {a.windows.length ? (
          <div class="wins">
            {a.windows.map((w) => (
              <div class={`win ${w.utilization >= 90 ? "bad" : w.utilization >= 75 ? "warn" : ""}`} key={w.id}>
                <span>
                  {windowName(w)[1]}
                  <b>{Math.round(w.utilization)}%</b>
                </span>
                <i>
                  <u style={{ width: Math.min(100, w.utilization) + "%" }} />
                </i>
                {w.resets_at && <small>{when(w.resets_at)}</small>}
              </div>
            ))}
          </div>
        ) : (
          <span class="d" title={none(a)}>
            {a.spend_today != null ? `$${a.spend_today.toFixed(2)} today` : "Reports no limits"}
          </span>
        )}
      </div>
    ))}
    {!of.length && <p class="nil">No agent has reported a limit yet.</p>}
  </>
);
