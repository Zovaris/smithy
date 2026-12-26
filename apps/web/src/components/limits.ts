// An agent's plan limits as GET /v1/usage/limits gives them, and the words for them.
import { getJSON } from "../lib/client";
import { agentName, type AgentLimits } from "../lib/shellbar";

export const when = (t: number) =>
  new Date(t * 1000).toLocaleString([], { weekday: "short", hour: "2-digit", minute: "2-digit", hourCycle: "h23" });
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
