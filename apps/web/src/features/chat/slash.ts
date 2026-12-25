// The smithy commands the composer and the palette run here, loaded on first use. The ones that show a
// page only go there: PLACE says where.
import { mention, openCommits, openFiles, openPR } from "../../lib/jump";
import {
  addLink,
  removeKey,
  sampleAsk,
  setServe,
  setSessionGoal,
  setSessionModel,
  setSetting,
  unsetSetting,
} from "../../lib/actions";
import { ACTIONS } from "../../lib/commands";
import { setAuto } from "../../lib/services";
import { nextDetail, type Detail } from "../../lib/detail";
import type { Info } from "../../components/info";
import { api, getTarget } from "../../lib/auth";
import { decide, stopSession } from "../../lib/live";
import { effortLevels, effortMax, effortOptions } from "../../lib/parity";
import { go } from "../../lib/router";
import type { Dec, Sess } from "../../lib/store";
import { current, saveAccent, THEMES, toggleTheme } from "../../lib/theme";
import { fails } from "../../lib/notify";
import { keys } from "../../lib/keys";

export type Ctx = {
  s?: Sess;
  pend: Dec[];
  log: string[];
  detail: Detail;
  setPick: (o: boolean) => void;
  setNote: (n: string) => void;
  setDetail: (d: Detail) => void;
  setInfo: (i: Info) => void;
  show: (tab?: string) => void;
  shimmer: () => void;
  openContext: () => void;
};

const help = (): Info => ({
  title: "Help",
  lines: [
    "#KEYS",
    keys("mod+K") + "\tcommand palette",
    keys("alt+N") + "\tnew session",
    "/\tcommands and skills",
    "!cmd\trun a shell command in the session's folder",
    "esc\tstop the turn",
    "#COMMANDS",
    ...ACTIONS.map((a) => "/" + a.name + "\t" + a.hint),
  ],
});

// remote is /remote as the TUI shows it, for the address this page was opened on.
function remote(): Info {
  const at = new URL(getTarget().base || location.href);
  const port = at.port || "7477";
  const lines = ["#FROM ANOTHER MACHINE"];
  if (at.hostname.endsWith(".ts.net"))
    lines.push("ok " + at.origin + "\tserved on your tailnet; daemon.allow decides who gets in");
  else
    lines.push(
      "-> tailscale serve --bg " + port + "\tserves this daemon on your tailnet, nothing exposed to the internet",
      "-> smithy config set daemon.allow <login>\tthe tailnet logins let in, comma separated",
      "then open https://<this machine>.<tailnet>.ts.net\ton your phone, or smithy attach it from a laptop",
    );
  return { title: "Remote", lines };
}

// effort is /effort as the TUI runs it: a typed level sets the open session's effort, or without a
// session agent.effort, the default the next session starts with; off and default put it back.
// The top level plays the composer shimmer.
function effort(arg: string, { s, setPick, setNote, shimmer }: Ctx) {
  const typed = arg.toLowerCase();
  const lvl = typed === "off" || typed === "default" ? "" : typed;
  const top = () => lvl === effortMax() && shimmer();
  const fail = (e: unknown) => setNote("error: " + String((e as Error).message ?? e));
  if (s) {
    const opts = effortOptions(s.agent);
    if (!opts.length) setNote(s.agent + " keeps its own effort; /effort works for claude and codex");
    else if (!arg) setPick(true);
    else if (!opts.includes(lvl)) setNote("effort must be off or one of " + opts.slice(1).join(", "));
    else
      setSessionModel(s.id, s.model ?? "", lvl).then(
        () => (setNote("next turns run effort " + (lvl || "agent.effort")), top()),
        fail,
      );
    return;
  }
  const opts = effortLevels();
  if (!arg) toPlace("effort");
  else if (!opts.includes(lvl))
    setNote(
      "effort must be off or one of " + opts.slice(1).join(", ") + " (smithy caps effort at " + effortMax() + ")",
    );
  else if (!lvl)
    unsetSetting("agent.effort").then(
      () => setNote("agent.effort back to its default (" + effortMax() + "): the next session starts with it"),
      fail,
    );
  else
    setSetting("agent.effort", lvl).then(
      () => (setNote("saved agent.effort = " + lvl + ": the next session starts with it"), top()),
      fail,
    );
}

const goalLabel = (state?: string): string =>
  state === "met"
    ? " met"
    : state === "asked"
      ? " paused: the agent asks you"
      : state === "capped"
        ? " paused: turn or cost cap reached"
        : "";

// goal is /goal as the TUI runs it: no text shows the open session's goal, clear drops it, any
// other text pins it; the daemon then continues the session until it is met or a cap stops it.
function goal(arg: string, { s, setNote }: Ctx) {
  if (!s) return setNote("open a session first: /goal pins a goal on the open session");
  if (!arg)
    return setNote(
      s.goal ? "goal" + goalLabel(s.goal_state) + ": " + s.goal : "no goal on this session; /goal <text> pins one",
    );
  const g = arg === "clear" ? "" : arg;
  setSessionGoal(s.id, g).then(
    () => setNote(g ? "goal set: " + g : "goal cleared"),
    (e) => setNote("error: " + String((e as Error).message ?? e)),
  );
}

/** PLACE is the page, or the part of Settings, each of these commands opens. */
export const PLACE: Record<string, string> = {
  new: "new",
  sessions: "sessions",
  agents: "agents",
  bots: "bots",
  decisions: "decisions",
  board: "board",
  plans: "plans",
  stats: "stats",
  bench: "bench",
  memory: "memory",
  projects: "projects",
  skills: "skills",
  import: "import",
  automations: "automations",
  workflows: "automations/workflows",
  run: "automations/workflows",
  cron: "automations/cron",
  settings: "settings",
  config: "settings",
  set: "settings/advanced",
  unset: "settings/advanced",
  setup: "settings/agents",
  agent: "settings/agents",
  model: "settings/models",
  effort: "settings/sessions",
  welcome: "setup",
  theme: "settings/appearance",
  keys: "settings/keys",
  key: "settings/keys",
  serve: "settings/serve",
  auto: "settings/serve",
  prompt: "settings/sessions",
  channels: "settings/channels",
  connect: "settings/servers",
  servers: "settings/servers",
  storage: "settings/storage",
  doctor: "settings/doctor",
};
// pop opens one of the bar's menus.
const pop = (which: string) => dispatchEvent(new CustomEvent("smithy:pop", { detail: which }));
const toPlace = (a: string) => void (location.hash = "#/" + PLACE[a]);

export function run(a: string, arg: string, ctx: Ctx): void {
  const { s, pend, log, detail, setPick, setNote, setDetail, setInfo, show } = ctx;
  const say = (p: Promise<unknown>, ok: string) =>
    p.then(
      () => setNote(ok),
      (e) => setNote("error: " + String((e as Error).message ?? e)),
    );
  if (a.startsWith("theme:")) {
    arg = a.slice(6);
    a = "theme";
  }
  if (a === "stop" && s) stopSession(s.id).catch(fails("Could not stop the session"));
  else if (a === "effort") effort(arg, ctx);
  else if (a === "goal") goal(arg, ctx);
  else if (a === "btw") {
    if (!s || !arg) setNote(s ? "usage: /btw <question>" : "open a session first: /btw asks about the open session");
    else import("./btw").then((b) => b.open(s.id, arg));
  } else if (a === "chill") dispatchEvent(new CustomEvent("smithy:calm"));
  else if (a === "fork") {
    if (!s) setNote("open a session first: /fork forks the open session");
    else import("./fork").then((f) => f.fork(s.id, 0));
  } else if (a === "cut") {
    if (!s) setNote("open a session first: /cut continues the open session in a new one");
    else import("./cut").then((c) => c.cut(s.id));
  } else if (a === "handoff") {
    if (!s) setNote("open a session first: /handoff writes the open session's handoff");
    else import("./handoff").then((h) => h.run(s.id, arg, setNote));
  } else if (a === "import") location.hash = "#/import?to=" + encodeURIComponent(arg.trim());
  else if (a === "compact") {
    if (!s) setNote("open a session first: /compact sums up the start of the open session");
    else import("./window").then((w) => w.compact(s.id));
  } else if (a === "model") {
    if (s) setPick(true);
    else toPlace(a);
  } else if (a === "theme" && (arg === "light" || arg === "dark" || arg === "toggle")) {
    if (arg !== current()) toggleTheme();
    setNote(current() + " mode");
  } else if (a === "theme" && THEMES.some((t) => t.name === arg)) {
    const t = THEMES.find((t) => t.name === arg)!.name;
    say(saveAccent(api, t), "theme " + t);
  } else if (a === "mode") {
    const d = nextDetail(detail, arg);
    setDetail(d);
    setNote("transcript: " + d);
  } else if (a === "help") setInfo(help());
  else if (a === "remote") setInfo(remote());
  else if (a === "log")
    setInfo({
      title: "Log",
      lines: ["#DAEMON LOG · " + log.length + " EVENTS", ...(log.length ? log : ["nothing yet"])],
    });
  else if (a === "links" && arg && s) say(addLink(s.id, arg.trim()), "linked " + arg.trim());
  else if (a === "sidebar") show();
  else if (a === "tend" || a === "tasks" || a === "links") {
    // What is beside the chat needs one open.
    if (s) show(a === "links" ? "Links" : "Team");
    else if (a === "tasks") pop("all");
    else setNote("open a session first: /" + a + " shows beside it");
  } else if (a === "key" && /^rm\s+\S+$/.test(arg)) {
    const svc = arg.split(/\s+/)[1];
    say(removeKey(svc), "removed the " + svc + " key");
  } else if (a === "ask") say(sampleAsk(arg), "a sample question is pinned: answer it here or in Decisions");
  else if (a === "answer") {
    const d = pend.find((x) => !s || x.session === s.id || !x.session);
    if (!d || !arg) setNote(d ? "usage: /answer <text>" : "no open decision");
    else say(decide(d.id, arg), "answered: " + arg);
  } else if (a === "serve" && (arg === "on" || arg === "off")) say(setServe(arg === "on"), "serve " + arg);
  else if (a === "auto" && (arg === "on" || arg === "off")) say(setAuto(arg === "on"), "auto " + arg);
  else if (a === "set" && arg.includes(" ")) {
    const [k, ...v] = arg.split(/\s+/);
    say(setSetting(k, v.join(" ")), "saved " + k);
  } else if (a === "unset" && arg) say(unsetSetting(arg), arg + " is back to its default");
  else if (a === "commits") {
    if (s) openCommits(s.id);
    else setNote("open a session first to see its history");
  } else if (a === "files" || a === "pr") {
    if (!s)
      setNote(
        a === "pr" ? "open a session first to see its branch and PR" : "open a session first to browse its files",
      );
    else if (a === "pr") openPR(s.id);
    else {
      const m = mention(" " + arg);
      openFiles(s.id, m?.path ?? (arg || undefined), m?.line);
    }
  } else if (a === "context") {
    if (s) ctx.openContext();
    else setNote("open a session first to inspect its context");
  } else if (a === "usage")
    import("./usage")
      .then((u) => u.loadUsage(s?.id))
      .then(setInfo, (e) => setNote("error: " + String((e as Error).message ?? e)));
  else if (a === "inbox") pop("inbox");
  else if (a === "import" && arg) location.hash = "#/import?to=" + encodeURIComponent(arg.trim());
  else if (PLACE[a]) toPlace(a);
}
