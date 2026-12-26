// What an agent can reach: its skills, its tools and the apps the user connected (GET /v1/skills,
// /v1/tools, /v1/apps), with how often each was used.
import type {
  AppInfo,
  AppLink,
  AppList,
  AppPage,
  AppUse,
  MCPChange,
  MCPState,
  SkillEdit,
  SkillInfo,
  SkillList,
  SkillText,
  ToolInfo,
  ToolList,
  ToolServer,
  Use,
} from "./api.gen";
import { getJSON, postJSON, send } from "./client";
import { ago } from "./store";
import { plural } from "./text";

export type { AppInfo, AppList, AppUse, SkillInfo, SkillList, ToolInfo, ToolList, ToolServer, Use };

const at = (path: string, name: string) => path + "/" + encodeURIComponent(name);
export const loadSkills = () => getJSON<SkillList>("/v1/skills");
export const readSkill = (name: string) => getJSON<SkillText>(at("/v1/skills", name));
export const changeSkill = (name: string, e: SkillEdit) => send<SkillList>("PUT", at("/v1/skills", name), e);
export const loadTools = () => getJSON<ToolList>("/v1/tools");
export const serverTools = (name: string) => getJSON<MCPState>(at("/v1/mcp", name) + "/tools");
const change = (c: Omit<MCPChange, "tools" | "enabled"> & { tools?: string[]; enabled?: boolean }) =>
  send<MCPState>("PUT", "/v1/mcp", c);
export const switchTool = (name: string, enabled: boolean) => change({ kind: "tool", action: "enable", name, enabled });
export const switchServer = (name: string, enabled: boolean) =>
  change({ kind: "server", action: "enable", name, enabled });
/** pickTools limits a server to these tools; undefined is every tool it has, now and later. */
export const pickTools = (name: string, tools?: string[]) => change({ kind: "server", action: "tools", name, tools });
export const removeServer = (name: string) => change({ kind: "server", action: "remove", name });
/** addServer adds a server and turns it on: someone who just added one wants it. */
export async function addServer(name: string, where: string): Promise<void> {
  const at = /^https?:\/\//i.test(where.trim()) ? { url: where.trim() } : { argv: words(where) };
  await change({ kind: "server", action: "add", name, ...at });
  await switchServer(name, true);
}
export const loadApps = () => getJSON<AppList>("/v1/apps");
export const findApps = (q: string, cursor = "") =>
  getJSON<AppPage>("/v1/apps/find?" + new URLSearchParams({ q, cursor }));
export const connectApp = (slug: string) => postJSON<AppLink>(at("/v1/apps", slug) + "/connect");
export const signedIn = (slug: string, account: string) =>
  getJSON<AppInfo>(at(at("/v1/apps", slug) + "/connect", account));
export const changeApp = (slug: string, u: AppUse) => send<AppUse>("PUT", at("/v1/apps", slug), u);
export const disconnectApp = (slug: string) => send("DELETE", at("/v1/apps", slug));

/** words splits a command into its words, as a shell does with quotes and backslashes. */
export function words(line: string): string[] {
  const out: string[] = [];
  let w = "",
    q = "",
    on = false;
  for (let i = 0; i < line.length; i++) {
    const c = line[i];
    if (c === "\\" && q !== "'" && i + 1 < line.length) ((w += line[++i]), (on = true));
    else if (q) c === q ? (q = "") : (w += c);
    else if (c === '"' || c === "'") ((q = c), (on = true));
    else if (/\s/.test(c)) (on && out.push(w), (w = ""), (on = false));
    else ((w += c), (on = true));
  }
  if (on) out.push(w);
  return out;
}

/** nameOf proposes a name for a server from its address or command. */
export function nameOf(where: string): string {
  let s = where.trim();
  const url = /^https?:\/\/([^/:?#]+)/i.exec(s);
  if (url)
    s =
      url[1]
        .split(".")
        .filter((p) => !/^(mcp|www|api|com|org|net|io|app|dev|ai)$/i.test(p))
        .pop() ?? "";
  else {
    const l = words(s).filter((x) => !x.startsWith("-"));
    s = (/^(npx|bunx|uvx|node|bun|deno|python3?)$/.test(l[0] ?? "") ? l[1] : l[0]) ?? "";
    const p = s.split("/").filter(Boolean);
    const last = (p.pop() ?? "").replace(/@[^@]*$/, "");
    s = /^(mcp|server|mcp-server)$/.test(last) && p.length ? p[p.length - 1] : last;
  }
  return s
    .toLowerCase()
    .replace(/(^|[-_])(mcp|server)(?=[-_]|$)/g, "")
    .replace(/[^a-z0-9_-]+/g, "-")
    .replace(/^[-_]+|[-_]+$/g, "")
    .slice(0, 40);
}

export type Days = 7 | 30;
export const calls = (u: Use, d: Days) => (d === 7 ? u.calls7 : u.calls30);
export const failed = (u: Use, d: Days) => (d === 7 ? u.failed7 : u.failed30);

/** used says how often something was used in the last days, and when last if it was before them. */
export function used(u: Use, d: Days, now = Date.now()): string {
  const n = calls(u, d);
  if (n) return plural(n, "time", "times");
  return u.last ? "last " + when(u.last, now) : "never";
}
export const when = (iso: string, now = Date.now()) => {
  const a = ago(iso, now);
  return a === "now" ? "just now" : a;
};

/** first is a text's first sentence: the descriptions are written for the agents and run long. */
export const first = (s = "") => /^[\s\S]*?[.!?](?=\s|$)/.exec(s)?.[0].replace(/[.]$/, "") ?? s;

// Smithy's own skills, for a person: their descriptions tell an agent when to use them.
const SKILLS: Record<string, string> = {
  hush: "Works without talking, and tells you only the result",
  ledger: "Writes down decisions and keeps the docs true to the code",
  refine: "Turns a rough idea into a clear request",
  scout: "Looks things up and answers with its sources, without changing anything",
  simple: "Keeps answers short and plain",
  smelt: "Takes a change from plan to pull request, tested on the way",
  tend: "Keeps open pull requests green and ready to merge",
  "use-smithy": "Picks the skill that fits what you ask for",
  warden: "Runs several tasks at once, each in its own copy of the repo",
};
/** skillLine is what a skill does, in a line. */
export const skillLine = (s: Pick<SkillInfo, "name" | "about" | "from">) =>
  (s.from === "smithy" && SKILLS[s.name]) || first(s.about) || "It does not say what it does";

export type Ranked = { server: string; name: string; n: number; bad: number };
/** ranked are the tools that were used, the most used first. */
export const ranked = (l: ToolServer[], d: Days): Ranked[] =>
  l
    .flatMap((s) => s.tools.map((t) => ({ server: s.name, name: t.name, n: calls(t.use, d), bad: failed(t.use, d) })))
    .filter((t) => t.n)
    .sort((a, b) => b.n - a.n || a.name.localeCompare(b.name));

/** shaky are the tools that fail often enough to look at: three times or more, and one call in five. */
export const shaky = (l: Ranked[]) =>
  l.filter((t) => t.bad >= 3 && t.bad / t.n >= 0.2).sort((a, b) => b.bad / b.n - a.bad / a.n);

/** idle are the servers of the user that are on and that no session used in 30 days, but not those just added. */
export const idle = (l: ToolServer[], fresh: Set<string> = new Set()) =>
  l.filter((s) => s.kind === "external" && s.enabled && !s.use.calls30 && !fresh.has(s.name));

/** health is what the counts say when nothing is wrong: the calls that failed, and the tools nobody used. */
export function health(l: ToolServer[], d: Days) {
  const all = l.filter((s) => s.enabled).flatMap((s) => s.tools.filter((t) => t.enabled));
  const sum = (of: (u: Use, d: Days) => number) => all.reduce((n, t) => n + of(t.use, d), 0);
  return {
    calls: sum(calls),
    failed: sum(failed),
    tools: all.length,
    unused: all.filter((t) => !calls(t.use, d)).length,
  };
}

/** groups keeps a list's order and puts what shares a group together. */
export function groups<T>(l: T[], of: (x: T) => string): [string, T[]][] {
  const m = new Map<string, T[]>();
  for (const x of l) m.set(of(x), [...(m.get(of(x)) ?? []), x]);
  return [...m];
}

const RANK = { smithy: 0, user: 1, project: 2 } as Record<string, number>;
/** skillGroup is the heading a skill is under. */
export const skillGroup = (s: SkillInfo) =>
  s.from === "smithy"
    ? "From smithy"
    : s.from === "user"
      ? "Yours"
      : s.projects?.length === 1
        ? "In " + s.projects[0].split("/").pop()
        : "In several projects";
export const sortSkills = (l: SkillInfo[]) =>
  [...l].sort(
    (a, b) => RANK[a.from] - RANK[b.from] || skillGroup(a).localeCompare(skillGroup(b)) || a.name.localeCompare(b.name),
  );

/** bare is a SKILL.md without its frontmatter, with the lines of each paragraph and list item joined. */
export function bare(t: string): string {
  const out: string[] = [];
  let code = false;
  for (const l of t
    .replace(/^---\r?\n[\s\S]*?\n---\r?\n/, "")
    .trim()
    .split(/\r?\n/)) {
    const fence = /^\s*(```|~~~)/.test(l);
    const last = out[out.length - 1] ?? "";
    const alone = (x: string) => !x.trim() || /^\s*(#|\||>|```|~~~|---|<)/.test(x);
    const starts = /^\s*([-*+]|\d+[.)])\s/.test(l);
    if (code || fence || starts || alone(l) || alone(last)) out.push(l);
    else out[out.length - 1] = last.trimEnd() + " " + l.trim();
    if (fence) code = !code;
  }
  return out.join("\n");
}

const AGENTS: Record<string, string> = {
  claude: "Claude Code",
  codex: "Codex",
  opencode: "OpenCode",
  agy: "Antigravity",
  copilot: "Copilot",
  grok: "Grok",
  cursor: "Cursor",
  pi: "Pi",
  dsh: "dsh",
  acp: "ACP agents",
  api: "the agents smithy runs itself",
};
export const named = (l: string[]) => {
  const n = l.map((a) => AGENTS[a] ?? a);
  return n.length < 2 ? (n[0] ?? "") : n.slice(0, -1).join(", ") + " and " + n[n.length - 1];
};

/** whoUses says who may use an app, in a few words. */
export function whoUses(u: AppUse): string {
  const b = u.all_bots ? "every bot" : u.bots.length ? named(u.bots) : "";
  return [b, u.sessions && "coding sessions"].filter(Boolean).join(" and ");
}
