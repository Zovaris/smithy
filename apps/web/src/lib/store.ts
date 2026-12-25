// The daemon's session events (session_*, decision_*) folded into what the web shows: each
// session with its status and usage, its conversation as turns, its latest diff, and every
// decision with the session it belongs to.
import type { Wake } from "./api.gen";
import type { Question } from "./api.gen";
import type { Links } from "./links";

export type Status = "working" | "needs_you" | "done" | "failed" | "cancelled";
export type Usage = { input_tokens?: number; output_tokens?: number; cost_usd?: number };
export type Sess = {
  id: string;
  agent: string;
  model?: string;
  effort?: string;
  dir: string;
  title: string;
  status: Status;
  detail?: string;
  created: string;
  updated: string;
  usage?: Usage;
  parent?: string;
  role?: string;
  goal?: string;
  goal_state?: string;
  archived?: boolean;
  active?: string;
  fork_of?: string;
  fork_at?: number;
  cut_from?: string;
  cut_to?: string;
  // A conversation with a bot: which one, the chat channel it is in ("web" for here) and the routine that started it.
  bot?: string;
  channel?: string;
  routine?: string;
  // When the bot comes back to it by itself.
  wakes?: Wake[];
};
// Cache is a turn's token split (session_cache), for the cache hit rate.
export type Cache = {
  input_tokens?: number;
  cache_read_tokens?: number;
  cache_write_tokens?: number;
  cache_read_known?: boolean;
  cache_read_incomplete?: boolean;
  cache_expires_at?: string;
  cache_expiry_minimum?: boolean;
};
// Limits is the plan's 5-hour and weekly windows claude last reported (session_limits): the share used (0 to 1) and the reset in Unix seconds.
export type Window = { utilization: number; resets_at?: number; status?: string };
export type Limits = { five_hour?: Window; seven_day?: Window };
export type PR = { number: number; title: string; url: string; branch?: string; checks?: string; draft?: boolean };
// Changes is session_changes: the folder's branch, uncommitted lines and open PRs.
export type Changes = {
  branch?: string;
  added: number;
  removed: number;
  files: number;
  gh: boolean;
  pr?: PR;
  mine?: PR[];
};
// at is when the call finished (its event's time) and took how long it ran, when the runner said.
export type Tool = {
  id?: string;
  name: string;
  args?: unknown;
  output?: string;
  is_error?: boolean;
  took?: string;
  at?: string;
  // It began at `at` and has not said its end: it runs, or its turn was stopped.
  running?: boolean;
};
export type Part = { kind: "text"; text: string } | { kind: "tools"; tools: Tool[] } | { kind: "decision"; id: string };
// Shell is a `!cmd` run (session_shell): the first and last 250 lines, cut set when a "… N lines
// cut …" line sits between them.
export type ShellLine = { text: string; err?: boolean };
export type Shell = {
  id?: string;
  cmd: string;
  dir?: string;
  lines: ShellLine[];
  code: number;
  error?: string;
  took_ms?: number;
  cut?: boolean;
};
// seq is the session_message event's: the message a fork starts from. wait is a message sent while a turn
// ran: "next" until its own turn starts, "lost" when the session was stopped before that.
export type Item =
  | { kind: "you"; text: string; at: string; seq?: number; by?: string; wait?: "next" | "lost" }
  | {
      kind: "agent";
      parts: Part[];
      at: string;
      end?: string;
      out?: number;
      gen?: number;
      failed?: boolean;
      seq?: number;
    }
  | { kind: "shell"; x: Shell; at: string }
  | { kind: "note"; text: string; at: string };

export type Diff = { stat: string; patch: string; truncated: boolean; at: string };
// multi: several options may be picked (the answer joins them with ", "); other: free text is taken;
// free: it came without options, so yes and no are only a guess.
export type Dec = {
  id: string;
  session: string;
  question: string;
  options: string[];
  asked: string;
  multi?: boolean;
  other?: boolean;
  free?: boolean;
  answer?: string;
  by?: string;
  previews?: string[];
  topic?: string;
  questions?: Question[];
};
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
  limits?: Record<string, Limits>;
  // compacting is the sessions whose start is being summed up now.
  compacting?: Record<string, boolean>;
  // busy is the sessions with a turn that has not ended: a message sent to one of them waits.
  busy?: Record<string, boolean>;
};

export type Ev = { seq: number; time: string; kind: string; session?: string; data: unknown };
export type Note = { at: string; workflow: string; title: string; text: string };

export const blank = (): Store => ({
  last: 0,
  order: [],
  sessions: {},
  convo: {},
  diffs: {},
  decisions: [],
  log: [],
  notes: [],
});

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

const STATUSES: Status[] = ["working", "needs_you", "done", "failed", "cancelled"];

// sessionOf is the session a decision belongs to: the event's, else perm:<session>/<n>.
export function sessionOf(id: string, session = ""): string {
  if (session) return session;
  const m = /^perm:([^/]+)\//.exec(id);
  return m ? m[1] : "";
}

type Turn = Extract<Item, { kind: "agent" }>;
type You = Extract<Item, { kind: "you" }>;
type Keyed = "sessions" | "convo" | "diffs" | "changes" | "cache" | "ctx" | "links" | "limits" | "compacting" | "busy";

// taken is how many of the items are the conversation so far: the messages that wait are after them.
export function taken(l: Item[]): number {
  let n = l.length;
  for (let it = l[n - 1]; it?.kind === "you" && it.wait === "next"; it = l[n - 1]) n--;
  return n;
}
const bare = (t: string) => t.replace(/\s+/g, "");

// fold applies one event; a live event costs a copy of the maps it touches.
export const fold = (s: Store, e: Ev): Store => foldAll(s, [e]);

// foldAll applies a run of events as one draft: each map, list and turn it changes is copied once
// and then written in place, and the order is rebuilt once, so a replayed backlog costs its length,
// not its length times the sessions. The store passed in is never changed.
// copied counts the entries foldAll copies, so a test can check a replay stays linear without a clock.
export const copied = { n: 0 };

export function foldAll(s: Store, evs: Ev[]): Store {
  const n: Store = { ...s };
  const mine = new WeakSet<object>();
  const touched: string[] = [];
  let at = "";
  let idx: Map<string, number[]> | undefined;
  const own = <K extends Keyed>(k: K): NonNullable<Store[K]> => {
    let m = n[k] as object | undefined;
    if (!m || !mine.has(m)) {
      copied.n += m ? Object.keys(m).length : 0;
      mine.add((m = (n as Record<string, unknown>)[k] = { ...m }));
    }
    return m as NonNullable<Store[K]>;
  };
  const list = <K extends "decisions" | "log" | "notes">(k: K): Store[K] => {
    if (!mine.has(n[k])) {
      copied.n += n[k].length;
      mine.add(((n as Record<string, unknown>)[k] = [...n[k]]) as object);
    }
    return n[k];
  };
  const items = (id: string): Item[] => {
    const c = own("convo");
    let l = c[id];
    if (!l || !mine.has(l)) {
      copied.n += l?.length ?? 0;
      mine.add((l = c[id] = [...(l ?? [])]));
    }
    return l;
  };
  // What happens now goes before the messages that wait for their turn.
  const add = (id: string, it: Item) => {
    const l = items(id);
    l.splice(taken(l), 0, it);
  };
  const agentTurn = (id: string): Turn => {
    const l = items(id);
    const k = taken(l) - 1;
    let last = l[k];
    if (last?.kind === "agent") {
      if (!mine.has(last)) {
        copied.n += last.parts.length;
        mine.add((last = l[k] = { ...last, parts: [...last.parts] }));
      }
      last.end = at;
      return last;
    }
    const turn: Turn = { kind: "agent", parts: [], at, end: at };
    mine.add(turn);
    add(id, turn);
    return turn;
  };
  // A session that ended has no next message: a stop drops those that waited, else they were answered.
  const settle = (id: string, wait?: "lost") => {
    const from = taken(n.convo[id] ?? []);
    if (from >= (n.convo[id]?.length ?? 0)) return;
    const l = items(id);
    for (let i = from; i < l.length; i++) l[i] = { ...(l[i] as You), wait };
  };
  const toolsOf = (parts: Part[]): Tool[] => {
    const p = parts[parts.length - 1];
    if (p?.kind === "tools" && mine.has(p)) return p.tools;
    const q = { kind: "tools" as const, tools: p?.kind === "tools" ? [...p.tools] : [] };
    mine.add(q);
    if (p?.kind === "tools") parts[parts.length - 1] = q;
    else parts.push(q);
    return q.tools;
  };
  const decs = () => {
    if (!idx) {
      const m = (idx = new Map<string, number[]>());
      n.decisions.forEach((x, i) => m.set(x.id, [...(m.get(x.id) ?? []), i]));
    }
    return idx;
  };
  for (const e of evs) {
    if (e.seq <= n.last) continue;
    n.last = e.seq;
    at = e.time;
    step(e);
  }
  if (n.last === s.last) return s;
  if (touched.length) {
    const seen = new Set<string>(),
      order: string[] = [];
    for (let i = touched.length - 1; i >= 0; i--)
      if (!seen.has(touched[i])) {
        seen.add(touched[i]);
        order.push(touched[i]);
      }
    for (const x of s.order) if (!seen.has(x)) order.push(x);
    n.order = order;
  }
  if (n.log.length > 200) n.log = n.log.slice(-200);
  if (n.notes.length > 20) n.notes = n.notes.slice(-20);
  return n;

  function step(e: Ev) {
    const d = obj(e.data),
      id = e.session ?? "";
    const sess = n.sessions[id];
    switch (e.kind) {
      case "session_started": {
        const sid = str(d.id) || id;
        if (!sid) return;
        own("sessions")[sid] = {
          ...(d as Sess),
          id: sid,
          title: background({ id: sid }) && /\.md$/.test(str(d.title)) ? "Background run" : str(d.title),
          status: STATUSES.includes(d.status) ? d.status : "done",
          created: at,
          updated: at,
        };
        touched.push(sid);
        if (!n.convo[sid]) own("convo")[sid] = [];
        return;
      }
      case "session_status": {
        if (!sess) return;
        const st: Status = STATUSES.includes(d.status) ? d.status : sess.status;
        own("sessions")[id] = { ...sess, status: st, detail: str(d.detail), updated: at };
        const cv = n.convo[id] ?? [];
        const end = cv[taken(cv) - 1];
        // A failed status ends the answer before it: that answer is an error, not a reply.
        if (st === "failed" && end?.kind === "agent" && !end.failed) agentTurn(id).failed = true;
        if (st === "done") settle(id, d.detail === "stopped" ? "lost" : undefined);
        touched.push(id);
        return;
      }
      case "session_archive":
      case "session_wakes":
        if (sess) own("sessions")[id] = { ...sess, ...d };
        return;
      case "session_cut":
        if (sess) own("sessions")[id] = { ...sess, cut_to: str(d.to) };
        return;
      case "session_changes":
        own("changes")[id] = d as Changes;
        return;
      case "session_cache": {
        own("cache")[id] = d as Cache;
        // It ends a turn: the message that waits longest is answered now.
        const cv = n.convo[id] ?? [];
        const next = taken(cv);
        own("busy")[id] = next < cv.length;
        if (next < cv.length) items(id)[next] = { ...(cv[next] as You), wait: undefined, at };
        return;
      }
      case "session_limits":
        own("limits")[id] = d as Limits;
        return;
      case "session_context":
        if (d.used) own("ctx")[id] = d.estimated ? { used: d.used, est: true } : { used: d.used };
        return;
      case "session_compaction": {
        if (!sess) return;
        const state = str(d.state);
        own("compacting")[id] = state === "queued" || state === "running";
        if (state === "done")
          add(id, { kind: "note", text: "The start of this chat was summed up to free space.", at });
        if (state === "failed")
          add(id, {
            kind: "note",
            text: "The chat could not be summed up" + (d.detail ? ": " + str(d.detail) : "."),
            at,
          });
        return;
      }
      case "session_links":
        own("links")[id] = d as Links;
        return;
      case "session_model":
        if (sess)
          own("sessions")[id] = {
            ...sess,
            model: str(d.model),
            effort: str(d.effort),
            agent: str(d.agent) || sess.agent,
          };
        return;
      case "session_goal": {
        if (!sess) return;
        const goal = str(d.goal),
          state = str(d.state);
        own("sessions")[id] = { ...sess, goal, goal_state: state };
        agentTurn(id).parts.push({ kind: "text", text: "\n\ngoal " + (!goal ? "cleared" : state || "set: " + goal) });
        return;
      }
      case "session_usage": {
        if (!sess) return;
        const u = sess.usage ?? {};
        const cost = d.cost_usd == null && u.cost_usd == null ? undefined : (u.cost_usd ?? 0) + (d.cost_usd ?? 0);
        const used =
          d.context_tokens || (d.input_tokens ?? 0) + (d.cache_read_tokens ?? 0) + (d.cache_write_tokens ?? 0);
        if (used) own("ctx")[id] = { used };
        const cv = n.convo[id] ?? [];
        // A harness whose answer comes whole (codex) reports its usage before the answer: it opens
        // the turn the answer then lands in.
        const lastKind = cv[taken(cv) - 1]?.kind;
        if (d.output_tokens && (lastKind === "agent" || lastKind === "you")) {
          const t = agentTurn(id);
          t.out = (t.out ?? 0) + d.output_tokens;
          if (d.gen_ms) t.gen = (t.gen ?? 0) + d.gen_ms;
        }
        own("sessions")[id] = {
          ...sess,
          usage: {
            input_tokens: (u.input_tokens ?? 0) + (d.input_tokens ?? 0),
            output_tokens: (u.output_tokens ?? 0) + (d.output_tokens ?? 0),
            cost_usd: cost,
          },
        };
        return;
      }
      case "session_message": {
        if (!sess) return;
        const text = str(d.text);
        if (d.role === "user") {
          const works = sess.status === "working" || sess.status === "needs_you";
          const wait = works && !!n.busy?.[id];
          const l = items(id);
          if (!works) settle(id, "lost");
          l.push({ kind: "you", text, at, seq: e.seq, by: d.by, ...(wait && { wait: "next" as const }) });
          own("busy")[id] = true;
        } else {
          const turn = agentTurn(id);
          turn.seq = e.seq;
          // The reply streams as session_text first, with what it says between its steps; the final message
          // may be only the end of that. When it says something else (a CLI's log can stream noise), it
          // replaces the streamed text and keeps the tools.
          const streamed = turn.parts.flatMap((p) => (p.kind === "text" ? [p.text] : [])).join("");
          if (text.trim() && !bare(streamed).endsWith(bare(text))) {
            turn.parts = turn.parts.filter((p) => p.kind !== "text");
            turn.parts.push({ kind: "text", text });
          }
        }
        own("sessions")[id] = { ...sess, updated: at, active: at };
        touched.push(id);
        return;
      }
      case "session_text": {
        const t = str(d.text);
        if (!sess || !t) return;
        const parts = agentTurn(id).parts;
        const p = parts[parts.length - 1];
        if (p?.kind === "text") parts[parts.length - 1] = { kind: "text", text: p.text + t };
        else parts.push({ kind: "text", text: t });
        return;
      }
      case "session_tool_start":
        if (sess && str(d.name)) toolsOf(agentTurn(id).parts).push({ ...d, at, running: true } as Tool);
        return;
      case "session_tool": {
        if (!sess || !str(d.name)) return;
        const parts = agentTurn(id).parts;
        const t = { ...d, at } as Tool;
        // Its end takes the place of its start, wherever the turn is by now.
        for (let k = parts.length - 1; k >= 0; k--) {
          const p = parts[k];
          const i = p.kind === "tools" ? p.tools.findIndex((x) => x.running && x.id === t.id && x.name === t.name) : -1;
          if (p.kind !== "tools" || i < 0) continue;
          mine.add((parts[k] = { kind: "tools", tools: p.tools.map((x, j) => (j === i ? t : x)) }));
          return;
        }
        toolsOf(parts).push(t);
        return;
      }
      case "session_notice":
        if (sess && str(d.text)) add(id, { kind: "note", text: str(d.text), at });
        return;
      case "session_shell": {
        if (!sess || !str(d.cmd) || (d.id && (n.convo[id] ?? []).some((i) => i.kind === "shell" && i.x.id === d.id)))
          return;
        const x: Shell = {
          id: str(d.id),
          cmd: str(d.cmd),
          dir: str(d.dir),
          lines: Array.isArray(d.lines) ? d.lines : [],
          code: Number(d.code) || 0,
          error: str(d.error) || undefined,
          took_ms: Number(d.took_ms) || 0,
          cut: d.cut === true,
        };
        add(id, { kind: "shell", x, at });
        return;
      }
      case "session_diff":
        if (sess) own("diffs")[id] = { stat: str(d.stat), patch: str(d.patch), truncated: !!d.truncated, at };
        return;
      case "decision_asked": {
        const did = str(d.id);
        if (!did) return;
        const sid = sessionOf(did, id);
        const known = decs().get(did);
        const l = list("decisions");
        // /v1/state may seed an open decision before the replay reaches it: keep the seeded one
        // (with the event's session) and still put its card in the conversation.
        if (known) for (const i of known) l[i] = !l[i].session && sid ? { ...l[i], session: sid } : l[i];
        else {
          decs().set(did, [l.length]);
          l.push({
            id: did,
            session: sid,
            question: str(d.question),
            options: options(d.options),
            free: !given(d.options),
            asked: str(d.asked) || at,
            multi: d.multi === true,
            other: d.other === true,
            ...extras(d),
          });
        }
        const shown = (n.convo[sid] ?? []).some(
          (i) => i.kind === "agent" && i.parts.some((p) => p.kind === "decision" && p.id === did),
        );
        if (sid && n.sessions[sid] && !shown) agentTurn(sid).parts.push({ kind: "decision", id: did });
        return;
      }
      case "workflow_note":
        list("notes").push({ at, workflow: str(d.workflow), title: str(d.title), text: str(d.text) });
        return;
      case "log":
        if (str(d.line)) list("log").push(str(d.line));
        return;
      case "decision_answered": {
        const did = str(d.id),
          l = list("decisions");
        for (const i of decs().get(did) ?? []) l[i] = { ...l[i], answer: str(d.answer), by: str(d.by) };
        return;
      }
    }
  }
}

// extras keeps a decision's optional option previews, topic and stepped questions (the daemon
// checks them: questions only when there are two or more).
const extras = (d: Partial<Pick<Dec, "previews" | "topic" | "questions">>) => ({
  previews: d.previews,
  topic: d.topic,
  questions: d.questions,
});

// seed adds the pending decisions /v1/state lists that the stream has not shown yet.
export function seed(
  s: Store,
  pending: {
    id: string;
    question: string;
    options?: string[];
    asked?: string;
    multi?: boolean;
    other?: boolean;
    previews?: string[];
    topic?: string;
    questions?: Question[];
  }[],
): Store {
  const add = pending.filter((p) => !s.decisions.some((d) => d.id === p.id));
  if (!add.length) return s;
  return {
    ...s,
    decisions: [
      ...s.decisions,
      ...add.map((p) => ({
        id: p.id,
        session: sessionOf(p.id),
        question: p.question,
        options: options(p.options),
        free: !given(p.options),
        asked: p.asked ?? "",
        multi: p.multi === true,
        other: p.other === true,
        ...extras(p),
      })),
    ],
  };
}

// options are a decision's choices, yes or no when it names none.
const given = (o: unknown): o is string[] => Array.isArray(o) && o.length > 0;
const options = (o: unknown): string[] => (given(o) ? o : ["yes", "no"]);

export const open = (s: Store) => s.decisions.filter((d) => d.answer == null);
export const tree = (l: Sess[], up?: string): Sess[] =>
  l.filter((s) => s.parent == up || (!up && !l.some((p) => p.id == s.parent))).flatMap((s) => [s, ...tree(l, s.id)]);

export const sessions = (s: Store) => s.order.map((id) => s.sessions[id]).filter(Boolean);

export const STATUS_WORD: Record<Status, string> = {
  working: "working",
  needs_you: "needs you",
  done: "done",
  failed: "failed",
  cancelled: "cancelled",
};
export const STATUS_CLASS: Record<Status, string> = {
  working: "run",
  needs_you: "need",
  done: "done",
  failed: "fail",
  cancelled: "done",
};

// guardKind names what a decision is, for the small label over its card.
export function kindOf(d: Dec): string {
  if (d.id.startsWith("guard:"))
    return d.question.startsWith("Fetch from") ? "guard · blocked fetch" : "guard · blocked command";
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

// agentName is how a session's agent reads in the UI: the daemon's display name, else the raw
// name; one that names no agent runs whichever smithy picks.
export function agentName(agent: string): string {
  const a = agent.replace(/^acp:/, "");
  return names[a] ?? (a.startsWith("api:") ? names[a.split("/")[0]] : undefined) ?? (a || "smithy");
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
  for (const k of ["file_path", "path", "command", "cmd", "pattern", "url", "query", "description"])
    if (typeof a[k] === "string") return a[k];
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
export const groupSessions = (ss: Sess[]) => ({
  running: ss.filter((s) => s.status === "working" || s.status === "needs_you"),
  recent: ss.filter((s) => s.status !== "working" && s.status !== "needs_you"),
});

// projectGroups groups sessions by project, in the order each project first appears (the list
// comes newest first, so the most recently active project leads); inside one, the running and
// waiting sessions go first, the rest keep their order. live counts the running and waiting ones.
export function projectGroups(ss: Sess[]): { name: string; items: Sess[]; live: number }[] {
  const by = new Map<string, Sess[]>();
  for (const s of ss) {
    const k = place(s);
    by.set(k, [...(by.get(k) ?? []), s]);
  }
  return [...by].map(([name, l]) => {
    const g = groupSessions(l);
    return { name, items: [...g.running, ...g.recent], live: g.running.length };
  });
}

// place is the session's project: its folder's last name.
export const place = (s: Sess) => s.dir.replace(/\/+$/, "").split("/").pop() ?? "";

/** alone says the folder is this session's only, so its uncommitted lines are too. The sessions it called and the one it continues count as itself. */
export const alone = (st: Store, s: Sess): boolean =>
  !Object.values(st.sessions).some(
    (x) => x.id !== s.id && x.dir === s.dir && x.parent !== s.id && x.id !== s.cut_from && x.cut_to !== s.id,
  );

/** background is a run made outside a chat: it has a state, and no conversation. */
export const background = (s: { id: string }) => s.id.startsWith("h-");

// filterSessions keeps the sessions whose title, project or agent holds q.
export function filterSessions(list: Sess[], q: string): Sess[] {
  const f = q.trim().toLowerCase();
  return f
    ? list.filter((s) =>
        (s.title + " " + place(s) + " " + s.agent + " " + agentName(s.agent)).toLowerCase().includes(f),
      )
    : list;
}

// isSample is a question /ask or the demo pinned to show how decisions look, not real work.
export const isSample = (d: Dec) => /^ask:(web-|demo)/.test(d.id);
