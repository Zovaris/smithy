// The composer's `/` commands: smithy's own (they act here) and the installed skills (they go to
// the agent as the start of the message, the way you would type them in the CLI).
// fill, when set, is the text picking the row puts in the composer.
export type Cmd = { name: string; hint: string; kind: "action" | "skill"; fill?: string };

// Each command and its hint ("": its name), in the order the `/` menu lists them.
const HINTS: Record<string, string> = {
  new: "new session",
  sessions: "agents and sessions",
  agent: "default agent",
  stop: "stop the turn",
  model: "session model",
  effort: "session effort",
  goal: "session goal",
  btw: "side question",
  fork: "new session from the last message",
  cut: "continue in a new session from the summary",
  compact: "sum up the start to free space",
  skills: "skills and MCP",
  theme: "steel, frost, plum, moss, dune, dusk, rose, flexoki, tinta, light or dark",
  mode: "transcript detail",
  connect: "servers",
  servers: "add, rename, default, devices",
  inbox: "notices: decisions, sessions, CI",
  storage: "disk use, cleanup, worktrees",
  remote: "from another machine",
  agents: "",
  board: "",
  tasks: "background tasks",
  decisions: "",
  bench: "",
  workflows: "",
  bots: "what each one is doing",
  automations: "workflows and cron",
  cron: "",
  memory: "what agents remember: search, edit, approve",
  run: "<workflow> run it",
  log: "daemon log",
  welcome: "first-run steps",
  setup: "agents ready or missing",
  ask: "pin a sample question",
  answer: "answer in your words",
  help: "keys and commands",
  serve: "serve on or off",
  set: "<key> <value>",
  unset: "<key> to default",
  keys: "API keys",
  key: "rm <service>",
  doctor: "smithy doctor",
  plans: "specs and tasks",
  stats: "the forge: agents, decisions, activity",
  usage: "tokens and cost",
  context: "context window and what fills it",
  handoff: "handoff file, or migrate to an agent",
  import: "import a session from Claude Code, Codex or OpenCode",
  files: "session folder, read-only",
  pr: "branch and PR, read-only",
  commits: "git history, read-only",
  projects: "switch, add or remove a project",
  prompt: "system prompt file",
  chill: "calm full screen",
  sidebar: "side panel: changes and links",
  links: "PRs and issues",
  auto: "auto mode on or off",
  tend: "PRs kept green",
  channels: "chat channels, test-send",
  settings: "",
  config: "every setting",
};

export const ACTIONS: Cmd[] = Object.entries(HINTS).map(([name, hint]) => ({
  name,
  hint: hint || name,
  kind: "action",
}));

// skillDir is where a skill lives, from its SKILL.md path, the home folder shown as ~ like the TUI.
const skillDir = (p: string) => p.replace(/\/[^/]+\/[^/]+$/, "").replace(/^\/(?:Users|home)\/[^/]+(?=\/)/, "~");

// match keeps the rows whose name holds q (or, from three letters on, whose hint does), name-prefix
// matches first.
function match(l: Cmd[], q: string): Cmd[] {
  const hit = (c: Cmd) => c.name.includes(q) || (q.length >= 3 && c.hint.toLowerCase().includes(q));
  return l.filter((c) => c.name.startsWith(q)).concat(l.filter((c) => !c.name.startsWith(q) && hit(c)));
}

// suggest lists what a message that is only `/word` so far can be, as the TUI's / menu does: the
// commands, then the skills (marked as skills, with where each lives).
export function suggest(input: string, skills: string[], paths: Record<string, string> = {}): Cmd[] {
  const m = /^\/([\w-]*)$/.exec(input);
  if (!m) return [];
  const q = m[1].toLowerCase();
  const own = skills
    .filter((s) => !HINTS[s])
    .map((s): Cmd => ({ name: s, hint: paths[s] ? skillDir(paths[s]) : "skill", kind: "skill" }));
  return [...match(ACTIONS, q), ...match(own, q)];
}

// action is the smithy command a sent message names, if it is one and nothing else.
export function action(input: string): string {
  const m = /^\/([\w-]+)\s*$/.exec(input.trim());
  return m && ACTIONS.some((a) => a.name === m[1]) ? m[1] : "";
}

// intent is what a composer line means: `!cmd` (`!&cmd` in the background), a smithy command, or a
// message.
export type Intent =
  | { kind: "shell"; cmd: string; bg: boolean }
  | { kind: "action"; name: string; arg: string }
  | { kind: "send"; text: string };

export function intent(input: string): Intent {
  const t = input.trim();
  const bg = t.startsWith("!&"),
    cmd = t.slice(bg ? 2 : 1).trim();
  if (t[0] == "!" && cmd) return { kind: "shell", cmd, bg };
  const m = /^\/([\w-]+)(?:\s+([\s\S]*))?$/.exec(t);
  if (m && ACTIONS.some((a) => a.name === m[1])) return { kind: "action", name: m[1], arg: (m[2] ?? "").trim() };
  return { kind: "send", text: t };
}
