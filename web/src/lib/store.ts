// The daemon's session events (session_*, decision_*) folded into what the web shows: each
// session with its status and usage, its conversation as turns, its latest diff, and every
// decision with the session it belongs to.
import type { Ev } from "./model";
import type { Links } from "./links";

export type Status = "working" | "needs_you" | "done" | "failed";
export type Usage = { input_tokens?: number; output_tokens?: number; cost_usd?: number };
export type Sess = {
  id: string; agent: string; model?: string; effort?: string; dir: string; title: string;
  status: Status; detail?: string; created: string; updated: string; usage?: Usage; parent?: string;
  goal?: string; goal_state?: string; archived?: boolean; active?: string;
};
// Cache is a turn's token split (session_cache), for the cache hit rate.
export type Cache = { input_tokens?: number; cache_read_tokens?: number; cache_write_tokens?: number; cache_read_known?: boolean; cache_read_incomplete?: boolean };
export type PR = { number: number; title: string; url: string; branch?: string; checks?: string; draft?: boolean };
// Changes is session_changes: the folder's branch, uncommitted lines and open PRs.
export type Changes = { branch?: string; added: number; removed: number; files: number; gh: boolean; pr?: PR; mine?: PR[] };
export type Tool = { id?: string; name: string; args?: unknown; output?: string; is_error?: boolean };
export type Part = { kind: "text"; text: string } | { kind: "tools"; tools: Tool[] } | { kind: "decision"; id: string };
// Shell is a `!cmd` run (session_shell): the first and last 250 lines, cut set when a "… N lines
// cut …" line sits between them.
export type ShellLine = { text: string; err?: boolean };
export type Shell = { id?: string; cmd: string; dir?: string; lines: ShellLine[]; code: number; error?: string; took_ms?: number; cut?: boolean };
export type Item = { kind: "you"; text: string; at: string } | { kind: "agent"; parts: Part[]; at: string } | { kind: "shell"; x: Shell; at: string } | { kind: "note"; text: string; at: string };

export type Diff = { stat: string; patch: string; truncated: boolean; at: string };
// multi: several options may be picked (the answer joins them with ", "); other: free text is taken.
export type Dec = { id: string; session: string; question: string; options: string[]; asked: string; multi?: boolean; other?: boolean; answer?: string; by?: string };
export type Store = {
  last: number;
  order: string[];
  sessions: Record<string, Sess>;
  convo: Record<string, Item[]>;
  diffs: Record<string, Diff>;
  decisions: Dec[];
  log: string[];
  links?: Record<string, Links>;
  notes: Note[];
  changes?: Record<string, Changes>;
  // ctx is the context in use: the last measured turn, or a later estimate (est) after a compaction.
  ctx?: Record<string, { used: number; est?: boolean }>;
  cache?: Record<string, Cache>;
};

export type Note = { at: string; workflow: string; title: string; text: string };

export const blank = (): Store => ({ last: 0, order: [], sessions: {}, convo: {}, diffs: {}, decisions: [], log: [], notes: [] });

const obj = (d: unknown): Record<string, any> => (d && typeof d === "object" ? (d as Record<string, any>) : {});
const str = (v: unknown) => (typeof v === "string" ? v : "");
// prose drops the machine lines a CLI agent's log can leak into its text (one JSON object per
// line, stream-json); people never write those, so the conversation keeps only what reads. It
// drops a goal turn's GOAL MET: line too: the "goal met" line says it.
export function prose(t: string): string {
  return t
    .split("\n")
    .filter((l) => {
      const x = l.trim();
      if (x.startsWith("GOAL MET:")) return false;
      if (!x.startsWith("{") || !x.endsWith("}")) return true;
      try {
        return typeof JSON.parse(x) !== "object";
      } catch {
        return true;
      }
    })
    .join("\n");
}

const STATUSES: Status[] = ["working", "needs_you", "done", "failed"];

// sessionOf is the session a decision belongs to: the event's, else perm:<session>/<n>.
export function sessionOf(id: string, session = ""): string {
  if (session) return session;
  const m = /^perm:([^/]+)\//.exec(id);
  return m ? m[1] : "";
}

// touch moves a session to the top of the list: the most recently updated first, like the API.
const touch = (s: Store, id: string) => [id, ...s.order.filter((x) => x !== id)];

function agentTurn(items: Item[], at: string): { items: Item[]; turn: Extract<Item, { kind: "agent" }> } {
  const last = items[items.length - 1];
  if (last?.kind === "agent") {
    const turn = { ...last, parts: [...last.parts] };
    return { items: [...items.slice(0, -1), turn], turn };
  }
  const turn: Extract<Item, { kind: "agent" }> = { kind: "agent", parts: [], at };
  return { items: [...items, turn], turn };
}

export function fold(s: Store, e: Ev): Store {
  if (e.seq <= s.last) return s;
  const d = obj(e.data), id = e.session ?? "", at = e.time;
  const next: Store = { ...s, last: e.seq };
  const sess = s.sessions[id];
  const convo = s.convo[id] ?? [];
  switch (e.kind) {
    case "session_started": {
      const sid = str(d.id) || id;
      if (!sid) return next;
      next.sessions = { ...s.sessions, [sid]: { ...(d as Sess), id: sid, status: STATUSES.includes(d.status) ? d.status : "done", created: at, updated: at } };
      next.order = [sid, ...s.order.filter((x) => x !== sid)];
      next.convo = { ...s.convo, [sid]: s.convo[sid] ?? [] };
      return next;
    }
    case "session_status": {
      if (!sess) return next;
      const st: Status = STATUSES.includes(d.status) ? d.status : sess.status;
      next.sessions = { ...s.sessions, [id]: { ...sess, status: st, detail: str(d.detail), updated: at } };
      next.order = touch(s, id);
      return next;
    }
    case "session_archive": {
      if (sess) next.sessions = { ...s.sessions, [id]: { ...sess, archived: d.archived === true } };
      return next;
    }
    case "session_changes": {
      next.changes = { ...s.changes, [id]: d as Changes };
      return next;
    }
    case "session_cache": {
      next.cache = { ...s.cache, [id]: d as Cache };
      return next;
    }
    case "session_context": {
      if (d.used) next.ctx = { ...s.ctx, [id]: d.estimated ? { used: d.used, est: true } : { used: d.used } };
      return next;
    }
    case "session_links": {
      next.links = { ...s.links, [id]: d as Links };
      return next;
    }
    case "session_model": {
      if (!sess) return next;
      next.sessions = { ...s.sessions, [id]: { ...sess, model: str(d.model), effort: str(d.effort), agent: str(d.agent) || sess.agent } };
      return next;
    }
    case "session_goal": {
      if (!sess) return next;
      const goal = str(d.goal), state = str(d.state);
      next.sessions = { ...s.sessions, [id]: { ...sess, goal, goal_state: state } };
      const { items, turn } = agentTurn(convo, at);
      turn.parts.push({ kind: "text", text: "\n\ngoal " + (!goal ? "cleared" : state || "set: " + goal) });
      next.convo = { ...s.convo, [id]: items };
      return next;
    }
    case "session_usage": {
      if (!sess) return next;
      const u = sess.usage ?? {};
      const cost = d.cost_usd == null && u.cost_usd == null ? undefined : (u.cost_usd ?? 0) + (d.cost_usd ?? 0);
      const used = d.context_tokens || (d.input_tokens ?? 0) + (d.cache_read_tokens ?? 0) + (d.cache_write_tokens ?? 0);
      if (used) next.ctx = { ...s.ctx, [id]: { used } };
      next.sessions = { ...s.sessions, [id]: { ...sess, usage: { input_tokens: (u.input_tokens ?? 0) + (d.input_tokens ?? 0), output_tokens: (u.output_tokens ?? 0) + (d.output_tokens ?? 0), cost_usd: cost } } };
      return next;
    }
    case "session_message": {
      if (!sess) return next;
      const text = str(d.text);
      if (d.role === "user") next.convo = { ...s.convo, [id]: [...convo, { kind: "you", text, at }] };
      else {
        const { items, turn } = agentTurn(convo, at);
        // The reply streams as session_text first. When the final message says something else (a
        // CLI's log can stream noise), it replaces the streamed text and keeps the tools.
        const streamed = turn.parts.flatMap((p) => (p.kind === "text" ? [p.text] : [])).join("");
        if (text.trim() && streamed.trim() !== text.trim()) {
          turn.parts = turn.parts.filter((p) => p.kind !== "text");
          turn.parts.push({ kind: "text", text });
        }
        next.convo = { ...s.convo, [id]: items };
      }
      next.sessions = { ...s.sessions, [id]: { ...sess, updated: at, active: at } };
      next.order = touch(s, id);
      return next;
    }
    case "session_text": {
      const t = str(d.text);
      if (!sess || !t) return next;
      const { items, turn } = agentTurn(convo, at);
      const p = turn.parts[turn.parts.length - 1];
      if (p?.kind === "text") turn.parts[turn.parts.length - 1] = { kind: "text", text: p.text + t };
      else turn.parts.push({ kind: "text", text: t });
      next.convo = { ...s.convo, [id]: items };
      return next;
    }
    case "session_tool": {
      if (!sess || !str(d.name)) return next;
      const { items, turn } = agentTurn(convo, at);
      const p = turn.parts[turn.parts.length - 1];
      if (p?.kind === "tools") turn.parts[turn.parts.length - 1] = { kind: "tools", tools: [...p.tools, d as Tool] };
      else turn.parts.push({ kind: "tools", tools: [d as Tool] });
      next.convo = { ...s.convo, [id]: items };
      return next;
    }
    case "session_notice": {
      if (!sess || !str(d.text)) return next;
      next.convo = { ...s.convo, [id]: [...convo, { kind: "note", text: str(d.text), at }] };
      return next;
    }
    case "session_shell": {
      if (!sess || !str(d.cmd) || (d.id && convo.some((i) => i.kind === "shell" && i.x.id === d.id))) return next;
      const x: Shell = { id: str(d.id), cmd: str(d.cmd), dir: str(d.dir), lines: Array.isArray(d.lines) ? d.lines : [], code: Number(d.code) || 0, error: str(d.error) || undefined, took_ms: Number(d.took_ms) || 0, cut: d.cut === true };
      next.convo = { ...s.convo, [id]: [...convo, { kind: "shell", x, at }] };
      return next;
    }
    case "session_diff": {
      if (!sess) return next;
      next.diffs = { ...s.diffs, [id]: { stat: str(d.stat), patch: str(d.patch), truncated: !!d.truncated, at } };
      return next;
    }
    case "decision_asked": {
      const did = str(d.id);
      if (!did) return next;
      const sid = sessionOf(did, id);
      const known = s.decisions.find((x) => x.id === did);
      // /v1/state may seed an open decision before the replay reaches it: keep the seeded one
      // (with the event's session) and still put its card in the conversation.
      if (known) next.decisions = s.decisions.map((x) => (x.id === did && !x.session && sid ? { ...x, session: sid } : x));
      else next.decisions = [...s.decisions, { id: did, session: sid, question: str(d.question), options: Array.isArray(d.options) && d.options.length ? d.options : ["yes", "no"], asked: str(d.asked) || at, multi: d.multi === true, other: d.other === true }];
      const shown = (s.convo[sid] ?? []).some((i) => i.kind === "agent" && i.parts.some((p) => p.kind === "decision" && p.id === did));
      if (sid && s.sessions[sid] && !shown) {
        const { items, turn } = agentTurn(s.convo[sid] ?? [], at);
        turn.parts.push({ kind: "decision", id: did });
        next.convo = { ...s.convo, [sid]: items };
      }
      return next;
    }
    case "workflow_note": {
      next.notes = [...s.notes, { at, workflow: str(d.workflow), title: str(d.title), text: str(d.text) }].slice(-20);
      return next;
    }
    case "log": {
      if (str(d.line)) next.log = [...s.log, str(d.line)].slice(-200);
      return next;
    }
    case "decision_answered": {
      const did = str(d.id);
      next.decisions = s.decisions.map((x) => (x.id === did ? { ...x, answer: str(d.answer), by: str(d.by) } : x));
      return next;
    }
  }
  return next;
}

// seed adds the pending decisions /v1/state lists that the stream has not shown yet.
export function seed(s: Store, pending: { id: string; question: string; options?: string[]; asked?: string; multi?: boolean; other?: boolean }[]): Store {
  const add = pending.filter((p) => !s.decisions.some((d) => d.id === p.id));
  if (!add.length) return s;
  return { ...s, decisions: [...s.decisions, ...add.map((p) => ({ id: p.id, session: sessionOf(p.id), question: p.question, options: p.options?.length ? p.options : ["yes", "no"], asked: p.asked ?? "", multi: p.multi === true, other: p.other === true }))] };
}

export const open = (s: Store) => s.decisions.filter((d) => d.answer == null);
export const tree = (l: Sess[], up?: string): Sess[] =>
  l.filter((s) => s.parent == up || (!up && !l.some((p) => p.id == s.parent))).flatMap((s) => [s, ...tree(l, s.id)]);

export const sessions = (s: Store) => s.order.map((id) => s.sessions[id]).filter(Boolean);

export const STATUS_WORD: Record<Status, string> = { working: "working", needs_you: "needs you", done: "done", failed: "failed" };
export const STATUS_CLASS: Record<Status, string> = { working: "run", needs_you: "need", done: "done", failed: "fail" };

// guardKind names what a decision is, for the small label over its card.
export function kindOf(d: Dec): string {
  if (d.id.startsWith("guard:")) return d.question.startsWith("Fetch from") ? "guard · blocked fetch" : "guard · blocked command";
  if (d.id.startsWith("perm:")) return "permission";
  return "decision";
}

// primary is the option the ↵ key answers: deny for the guard (the safe one), else the first.
// picks is a multi-select answer: the picked options in their listed order, joined as the daemon checks them.
export const picks = (options: string[], picked: Set<number>) => options.filter((_, i) => picked.has(i)).join(", ");

export const primary = (d: Dec) => (d.options.includes("deny") ? "deny" : d.options[0]);

let names: Record<string, string> = {};

// setNames keeps the display names the daemon serves in /v1/setup (from its agent catalog).
export function setNames(agents: { name: string; display?: string }[]): void {
  names = Object.fromEntries(agents.filter((a) => a.display).map((a) => [a.name, a.display!]));
}

// agentName is how a session's agent reads in the UI: the daemon's display name, else the raw name.
export function agentName(agent: string): string {
  const a = agent.replace(/^acp:/, "");
  return names[a] ?? (a.startsWith("api:") ? names[a.split("/")[0]] : undefined) ?? (a || "agent");
}

// sessionModel is the model a session runs: its own, else the one in an api:<provider>/<model>
// agent ("" for a CLI's default).
export function sessionModel(agent: string, model?: string): string {
  if (model || !agent.startsWith("api:")) return model ?? "";
  const i = agent.indexOf("/");
  return i < 0 ? "" : agent.slice(i + 1);
}

export function initials(agent: string): string {
  const n = agentName(agent).replace(/ API$/, "").split(/\s+/);
  return (n.length > 1 ? n[0][0] + n[1][0] : n[0].slice(0, 2)).toUpperCase();
}

export function ago(iso: string, now = Date.now()): string {
  const t = Date.parse(iso);
  if (isNaN(t)) return "";
  const s = Math.max(0, Math.round((now - t) / 1000));
  if (s < 45) return "now";
  if (s < 3600) return Math.round(s / 60) + " min ago";
  if (s < 86400) return Math.round(s / 3600) + " h ago";
  return Math.round(s / 86400) + " d ago";
}

// argLine is the one-line argument a tool row shows: the path, command or pattern it got.
export function argLine(t: Tool): string {
  const a = obj(typeof t.args === "string" ? safe(t.args) : t.args);
  for (const k of ["file_path", "path", "command", "cmd", "pattern", "url", "query", "description"]) if (typeof a[k] === "string") return a[k];
  const v = Object.values(a).find((x) => typeof x === "string");
  return typeof v === "string" ? v : typeof t.args === "string" ? t.args : "";
}

function safe(s: string): unknown {
  try {
    return JSON.parse(s);
  } catch {
    return s;
  }
}

// The sidebar's two groups: sessions at work or waiting on you, then the rest; order is kept.
export const groupSessions = (ss: Sess[]) => ({ running: ss.filter((s) => s.status === "working" || s.status === "needs_you"), recent: ss.filter((s) => s.status !== "working" && s.status !== "needs_you") });


// place is the session's project: its folder's last name.
export const place = (s: Sess) => s.dir.replace(/\/+$/, "").split("/").pop() ?? "";

// filterSessions keeps the sessions whose title, project or agent holds q.
export function filterSessions(list: Sess[], q: string): Sess[] {
  const f = q.trim().toLowerCase();
  return f ? list.filter((s) => (s.title + " " + place(s) + " " + s.agent + " " + agentName(s.agent)).toLowerCase().includes(f)) : list;
}

// isSample is a question /ask or the demo pinned to show how decisions look, not real work.
export const isSample = (d: Dec) => /^ask:(web-|demo)/.test(d.id);
