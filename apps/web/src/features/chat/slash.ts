// The smithy commands the composer and the palette run here, loaded on first use: the TUI's
// /model, /effort, /goal, /btw, /chill, /fork, /cut, /handoff, /theme, /mode, /ask, /answer, /serve, /set, /unset, /key rm, the panels (/help,
// /log, /remote, /tend, /links, /sidebar, /context, /files, /pr, /commits) and the ones that open Settings.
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
import { AUTOMATIONS, go } from "../../lib/router";
import type { Dec, Sess } from "../../lib/store";
import { current, saveAccent, THEMES, toggleTheme, type ThemeName } from "../../lib/theme";
import { fails } from "../../lib/notify";
import { keys } from "../../lib/keys";

type Ctx = {
  s?: Sess;
  pend: Dec[];
  log: string[];
  detail: Detail;
  setPick: (o: boolean) => void;
  setNote: (n: string) => void;
  setAccent: (t: ThemeName) => void;
  setDetail: (d: Detail) => void;
  setInfo: (i: Info) => void;
  showTend: () => void;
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
  if (!arg) toSettings("agents");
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

// The settings section of a command: Settings reads the address (lib/settingsnav knows the aliases).
const toSettings = (part: string) => void (location.hash = "#/setup/" + part);

export function run(a: string, arg: string, ctx: Ctx): void {
  const { s, pend, log, detail, setPick, setNote, setAccent, setDetail, setInfo, showTend } = ctx;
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
  } else if (a === "chill")
    import("./chill").then((c) => (c.running() ? c.open(s?.id) : setNote("/chill plays while a turn runs")));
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
  else if (a === "model") {
    if (s) setPick(true);
    else toSettings("agents");
  } else if (a === "theme" && (arg === "light" || arg === "dark" || arg === "toggle")) {
    if (arg !== current()) toggleTheme();
    setNote(current() + " mode");
  } else if (a === "theme" && THEMES.some((t) => t.name === arg)) {
    const t = arg as ThemeName;
    setAccent(t);
    say(saveAccent(api, t), "theme " + t);
  } else if (a === "theme") toSettings("theme");
  else if (a === "mode") {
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
  else if (a === "sidebar") {
    if (document.querySelector<HTMLElement>(".rail:not(.sheet)")?.offsetParent)
      setNote("the side panel is beside the chat");
    else showTend();
  } else if (a === "tend" || a === "links") {
    const side = document.querySelector<HTMLElement>(".rail:not(.sheet) #" + a);
    if (side?.offsetParent) side.scrollIntoView({ block: "start" });
    else {
      showTend();
      setTimeout(() => document.querySelector(".rail.sheet #" + a)?.scrollIntoView({ block: "start" }), 300);
    }
  } else if (a === "key" && /^rm\s+\S+$/.test(arg)) {
    const svc = arg.split(/\s+/)[1];
    say(removeKey(svc), "removed the " + svc + " key");
  } else if (a === "key") toSettings("keys");
  else if (a === "ask") say(sampleAsk(arg), "a sample question is pinned: answer it here or in Decisions");
  else if (a === "answer") {
    const d = pend.find((x) => !s || x.session === s.id || !x.session);
    if (!d || !arg) setNote(d ? "usage: /answer <text>" : "no open decision");
    else say(decide(d.id, arg), "answered: " + arg);
  } else if (a === "serve" && (arg === "on" || arg === "off")) say(setServe(arg === "on"), "serve " + arg);
  else if (a === "auto" && (arg === "on" || arg === "off")) say(setAuto(arg === "on"), "auto " + arg);
  else if (a === "auto") toSettings("serve");
  else if (a === "set" && arg.includes(" ")) {
    const [k, ...v] = arg.split(/\s+/);
    say(setSetting(k, v.join(" ")), "saved " + k);
  } else if (a === "unset" && arg) say(unsetSetting(arg), arg + " is back to its default");
  else if (a === "set" || a === "unset") toSettings("settings");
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
  else if (a === "skills" || a === "keys" || a === "doctor" || a === "serve" || a === "prompt" || a === "channels")
    toSettings(a);
  else if (a === "connect" || a === "servers") toSettings("servers");
  else if (a === "agent" || a === "setup") toSettings("agents");
  else if (a === "welcome") go({ name: "setup" });
  else if (a === "sessions") go({ name: "new" });
  else if (a === "agents") go({ name: "usage" });
  else if (a === "automations") go({ name: AUTOMATIONS });
  else if (a === "settings" || a === "config") go({ name: "setup" });
  else if (
    a === "board" ||
    a === "decisions" ||
    a === "bench" ||
    a === "memory" ||
    a === "stats" ||
    a === "plans" ||
    a === "projects"
  )
    go({ name: a });
  else if (a === "workflows" || a === "cron" || a === "run")
    location.hash = "#/automations/" + (a === "cron" ? a : "workflows");
  else if (a === "storage") location.hash = "#/settings/storage";
  else if (a === "inbox") document.querySelector<HTMLElement>(".inbox .sph-popover__trigger")?.click();
  else if (a === "tasks") {
    const t = document.getElementById("tasks");
    if (t) {
      t.scrollIntoView({ block: "nearest" });
      t.focus();
    } else setNote("no background tasks yet: !&cmd starts one");
  }
}
