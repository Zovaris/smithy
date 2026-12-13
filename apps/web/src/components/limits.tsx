// An agent's plan limits as GET /v1/usage/limits gives them: Meter is one window as a dot meter
// (the status bar's), Limits the Usage page's list of every agent. Only numbers an agent, its CLI
// or the user's usage script reported are drawn.
import { useEffect, useState } from "preact/hooks";
import { getJSON } from "../lib/client";
import { agentName, dots, meter, windowName, type AgentLimits, type LimitWindow } from "../lib/shellbar";
import "./limits.css";

const N = 12;
export const when = (t: number) =>
  new Date(t * 1000).toLocaleString([], { weekday: "short", hour: "numeric", minute: "2-digit" });
const SOURCE: Record<string, string> = { session: "its last turn", cli: "its CLI" };
export const loadLimits = () => getJSON<{ agents: AgentLimits[] }>("/v1/usage/limits").then((r) => r.agents);

// from is who reported an agent's numbers.
export const from = (a: AgentLimits) =>
  a.source === "script" ? `the usage script ${a.script}` : (SOURCE[a.source ?? ""] ?? agentName(a.agent));

// none is why an agent shows no meter.
export const none = (a: AgentLimits) =>
  a.error
    ? `No limit data: the usage script ${a.script} failed (${a.error}).`
    : `No limit data: ${agentName(a.agent)} has not reported a plan limit to smithy.`;

export function Meter({ a, w, hot }: { a: AgentLimits; w: LimitWindow; hot?: boolean }) {
  const m = meter(w.utilization),
    [label, name] = windowName(w),
    who = agentName(a.agent);
  return (
    <span
      class="g"
      title={`${who} ${name}: ${m.pct}% used${w.resets_at ? ", resets " + when(w.resets_at) : ""}. Reported by ${from(a)}.`}
    >
      {label}
      <i
        class={"dotm " + (m.tone || (hot ? "hot" : ""))}
        style={`--n:${N};--v:${dots(w.utilization, N)}`}
        role="meter"
        aria-label={`${who} ${name}`}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={m.pct}
      />
      <b>{m.pct}%</b>
    </span>
  );
}

// Limits is every agent smithy knows a limit, a spend or a run of: one row each.
export function Limits() {
  const [as, setAs] = useState<AgentLimits[]>();
  useEffect(() => void loadLimits().then(setAs, () => setAs([])), []);
  const now = Date.now() / 1000;
  if (!as?.length) return <p class="t3 lim-none">{as ? "No agent has reported a plan limit yet." : ""}</p>;
  return (
    <ul class="lim-list">
      {as.map((a) => {
        const ws = a.windows.filter((w) => !w.resets_at || w.resets_at > now);
        return (
          <li>
            <b>{agentName(a.agent)}</b>
            <span class="lim-ws">
              {ws.map((w, i) => (
                <Meter a={a} w={w} hot={i === 0} />
              ))}
              {!ws.length && <span class="t3">{none(a)}</span>}
            </span>
            {a.spend_today != null && (
              <span class="g" title={`Spend today, reported by ${from(a)}`}>
                <b>${a.spend_today.toFixed(2)}</b>today
              </span>
            )}
            <span class="t3 lim-from">{ws.length ? from(a) : ""}</span>
          </li>
        );
      })}
    </ul>
  );
}

// UsageMenu is the status bar's limits popover: every agent smithy knows, each window as a meter
// with its reset, or why it has none. old is a daemon without the limits route: only claude's own
// session reports can show, and it says so.
export function UsageMenu({ agents, old }: { agents: AgentLimits[]; old?: boolean }) {
  return (
    <div class="use-menu" role="group" aria-label="Plan limits">
      <div class="use-h">Plan limits</div>
      {!agents.length && <p class="use-none">No agent has reported a plan limit yet.</p>}
      {agents.map((a) => (
        <section class="use-a" key={a.agent} aria-label={agentName(a.agent)}>
          <b>{agentName(a.agent)}</b>
          {a.windows.map((w, i) => (
            <div class="use-w">
              <Meter a={a} w={w} hot={i === 0} />
              <span class="t3">{w.resets_at ? "resets " + when(w.resets_at) : ""}</span>
            </div>
          ))}
          {!a.windows.length && <span class="t3">No limit data</span>}
          {a.windows.length > 0 && <span class="use-from">{"Reported by " + from(a)}</span>}
        </section>
      ))}
      {old && (
        <p class="use-none">
          This daemon does not list plan limits yet; update smithy to see Codex and usage scripts too.
        </p>
      )}
      <a class="use-more" href="#/usage">
        Open Usage
      </a>
    </div>
  );
}
