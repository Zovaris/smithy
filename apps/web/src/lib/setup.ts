import { api } from "./auth";
import { type EffortRules, setEffortRules } from "./parity";

export type Ready = {
  name: string;
  display?: string;
  kind: "cli" | "api";
  ready: boolean;
  detail: string;
  fix?: string;
  installable?: boolean;
};
export type Choice = { agent: string; model?: string };
export type Kit = { mcp: boolean; skills: string[] };
export type Harness = {
  harness: string;
  present: boolean;
  skills_dir: string;
  smithy: string[];
  missing: string[];
  other: string[];
  mcp: string[];
  mcp_file?: string;
  mcp_error?: string;
};
export type Setup = {
  agents: Ready[];
  default: Choice;
  chosen: boolean;
  kit: Kit;
  skills: string[];
  paths?: Record<string, string>;
  descs?: Record<string, string>;
  harnesses: Harness[];
  effort?: EffortRules;
  welcome?: boolean;
};

// choice is what PUT /v1/setup/default gets for row r and a typed model; an API agent needs one.
export function choice(r: Ready, model: string): { agent: string; model: string } | null {
  const m = model.trim();
  if (r.kind === "api") return m ? { agent: r.name + "/" + m, model: "" } : null;
  return { agent: r.name, model: m };
}

export type Model = {
  id: string;
  name?: string;
  default?: boolean;
  alias?: string;
  in_per_m?: number;
  out_per_m?: number;
};
export type ModelList = { agent: string; models: Model[]; source: string; fetched: string; error?: string };
export type ModelRow = {
  id: string;
  label: string;
  hint: string;
  other?: boolean;
  isDefault?: boolean;
  group?: string;
};

// groupAt is how many models a list needs before its rows carry their provider as a group.
const groupAt = 15;

const usd = (v: number) => "$" + v.toFixed(2);

// modelRows is what the model select shows for filter f: the agent default first (a CLI, no
// filter), the reported models whose id, name or alias target holds f, and Other when none is
// exactly f. A long list whose ids name their provider (provider/model) is grouped by it.
export function modelRows(l: ModelList | null, f: string, kind: "cli" | "api"): ModelRow[] {
  const q = f.trim().toLowerCase();
  const rows: ModelRow[] = [];
  if (!q && kind === "cli") rows.push({ id: "", label: "agent default", hint: "whatever the agent starts with" });
  const models = l?.models ?? [];
  const grouped = models.length >= groupAt && models.some((m) => m.id.includes("/"));
  let exact = false;
  for (const m of models) {
    if (![m.id, m.name ?? "", m.alias ?? ""].some((s) => s.toLowerCase().includes(q))) continue;
    exact ||= m.id.toLowerCase() === q;
    const price = m.in_per_m != null && m.out_per_m != null ? usd(m.in_per_m) + "/" + usd(m.out_per_m) + " per M" : "";
    const named = !!m.name && m.name !== m.id;
    const hint = m.alias ? "alias → " + m.alias : [named ? m.id : "", price].filter(Boolean).join(" · ");
    const row: ModelRow = { id: m.id, label: named ? m.name! : m.id, hint, ...(m.default ? { isDefault: true } : {}) };
    if (grouped) row.group = m.id.includes("/") ? m.id.slice(0, m.id.indexOf("/")) : "other";
    rows.push(row);
  }
  if (q && !exact)
    rows.push({ id: f.trim(), label: "Other: " + f.trim(), hint: "use this name as typed", other: true });
  return rows;
}

// defaultsLine is the New session summary row: "Claude Code · haiku · default effort · skills".
export const defaultsLine = (d: { agent: string; model: string; effort: string; project: string }) =>
  [d.agent, d.model || "default model", (d.effort || "default") + " effort", d.project].filter(Boolean).join(" · ");

export async function loadModels(agent: string, refresh = false): Promise<ModelList> {
  const r = await api("/v1/agents/" + encodeURIComponent(agent) + "/models" + (refresh ? "?refresh=1" : ""));
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || "HTTP " + r.status);
  return j;
}

export const isDefault = (r: Ready, d: Choice) => d.agent === r.name || d.agent.startsWith(r.name + "/");

export function toggleSkill(k: Kit, s: string): Kit {
  return { mcp: k.mcp, skills: k.skills.includes(s) ? k.skills.filter((x) => x !== s) : [...k.skills, s] };
}

async function send(method: string, path: string, body: unknown): Promise<any> {
  const r = await api(path, { method, headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || `HTTP ${r.status}`);
  return j;
}

export async function loadSetup(): Promise<Setup> {
  const r = await api("/v1/setup");
  if (!r.ok) throw new Error(`HTTP ${r.status}`);
  const s: Setup = await r.json();
  setEffortRules(s.effort);
  return s;
}
export const setDefault = (c: { agent: string; model: string }) => send("PUT", "/v1/setup/default", c);
export const setKit = (k: Kit) => send("PUT", "/v1/setup/kit", k);
export const installSkills = (harness = ""): Promise<{ output: string }> =>
  send("POST", "/v1/setup/skills/install", { harness });
// installAgent runs the catalog's install command for agent CLI name on this machine; found says
// whether the daemon's PATH now has it.
export const installAgent = (agent: string): Promise<{ ok: boolean; output: string; found: boolean }> =>
  send("POST", "/v1/setup/agents/install", { agent });

// modelShown is the Model field's closed text: the reported name with its id, or the id as typed.
export function modelShown(l: ModelList | null, value: string, kind: "cli" | "api"): string {
  if (!value) return kind === "api" ? "" : "agent default";
  const m = l?.models.find((x) => x.id === value);
  return m?.name && m.name !== m.id ? m.name + " · " + m.id : value;
}
