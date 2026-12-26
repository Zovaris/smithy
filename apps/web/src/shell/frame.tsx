// The frame: the bar with its two capsules and the row of bots and sessions, the view in the middle,
// and what opens over it (docs/design/web.md, Layout).
import type { ComponentType } from "preact";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { useHashLocation } from "wouter-preact/use-hash-location";
import { Boundary, Pending } from "../components/boundary";
import type { Info } from "../components/info";
import { Cold } from "./cold";
import { Bar, Tabs } from "./bar";
import { Backdrop } from "./backdrop";
import { Burn, CalmView } from "./burn";
import { SideList } from "./list";
import { host } from "./host";
import { act, INFO, pane } from "../lib/act";
import { api } from "../lib/auth";
import { beside, closeBeside, toggleBeside, useChatState } from "../lib/chatstate";
import { get } from "../lib/client";
import type { Tool } from "../lib/jump";
import { start, useLive } from "../lib/live";
import { pref, setPref } from "../lib/prefs";
import { go, NAV, type Page, useView } from "../lib/router";
import { open, sessions as list } from "../lib/store";
import { loadAccent } from "../lib/theme";
import { keepTime } from "../kit/beat";
import { magnet } from "../kit/magnet";
import { depart } from "../kit/move";
import { settle, Stay } from "../kit/settle";
import { Toasts } from "../kit/toasts";
import "../kit/pages.css";

type P = ComponentType<{ onAction: (a: string) => void }>;
const LOAD: Record<Page, () => Promise<{ default: P }>> = {
  sessions: () => import("../screens/sessions"),
  decisions: () => import("../screens/decisions"),
  stats: () => import("../screens/stats"),
  plans: () => import("../screens/plans"),
  usage: () => import("../screens/usage"),
  agents: () => import("../screens/agents"),
  board: () => import("../screens/board"),
  bench: () => import("../screens/bench"),
  bots: () => import("../screens/bots"),
  automations: () => import("../screens/automations"),
  memory: () => import("../screens/memory"),
  skills: () => import("../screens/skills"),
  tools: () => import("../screens/tools"),
  apps: () => import("../screens/apps"),
  components: () => import("../screens/components"),
  newbot: () => import("../screens/newbot"),
  import: () => import("../screens/import"),
  setup: () => import("../screens/setup"),
  projects: () => import("../screens/projects"),
};
const PAGE = Object.fromEntries(Object.entries(LOAD).map(([k, f]) => [k, lazy(f)])) as Record<Page, P>;
const CloseGuard = lazy(() => import("../components/closeguard"));
const loadSearch = () => import("../components/palette");
const Palette = lazy(loadSearch);
const InfoPanel = lazy(() => import("../components/info"));
const SessionTool = lazy(() => import("../features/review/tool"));
const Talk = lazy(() => import("../features/chat/talk"));
const Rail = lazy(() => import("../features/beside/beside").then((m) => ({ default: m.Rail })));
const Side = lazy(() => import("../features/beside/beside").then((m) => ({ default: m.Side })));
const NewSession = lazy(() => import("../features/chat/newsession").then((m) => ({ default: m.NewSession })));

const FADE = [{ opacity: 1 }, { opacity: 0 }];

export default function Frame() {
  const v = useView();
  const [loc] = useHashLocation();
  const l = useLive();
  const [w, setW] = useState(innerWidth);
  const [pop, setPop] = useState("");
  const [pal, setPal] = useState(false);
  const [pin, setPin] = useState(() => pref("side", "") === "open");
  useEffect(() => setPref("side", pin ? "open" : "closed"), [pin]);
  useEffect(() => {
    let stop: (() => void) | undefined;
    let gone = false;
    void import("../lib/sound").then((m) => !gone && (stop = m.startSounds()));
    return () => ((gone = true), stop?.());
  }, []);
  // A file let go beside the message box would open in place of the app.
  useEffect(() => {
    const keep = (e: DragEvent) => {
      if (e.defaultPrevented || !e.dataTransfer?.types.includes("Files")) return;
      e.preventDefault();
      e.dataTransfer.dropEffect = "none";
    };
    addEventListener("dragover", keep);
    addEventListener("drop", keep);
    return () => (removeEventListener("dragover", keep), removeEventListener("drop", keep));
  }, []);
  const [shim, setShim] = useState(0);
  const [info, setInfo] = useState<Info>();
  const [tool, setTool] = useState<Tool | null>(null);
  useChatState();
  useEffect(() => {
    const on: [string, (e: Event) => void][] = [
      ["smithy:tool", (e) => setTool((e as CustomEvent<Tool>).detail)],
      [INFO, (e) => setInfo((e as CustomEvent<Info>).detail)],
      ["smithy:pop", (e) => setPop((e as CustomEvent<string>).detail)],
      ["resize", () => setW(innerWidth)],
    ];
    on.forEach(([k, f]) => addEventListener(k, f));
    return () => on.forEach(([k, f]) => removeEventListener(k, f));
  }, []);

  // How much of the window the on-screen keyboard covers, for what has to end above it (the search).
  useEffect(() => {
    const v = window.visualViewport;
    if (!v) return;
    const size = () => {
      const kb = v.scale > 1.05 ? 0 : Math.max(0, innerHeight - v.height);
      document.documentElement.style.setProperty("--kb", `${Math.round(kb)}px`);
    };
    v.addEventListener("resize", size);
    return () => v.removeEventListener("resize", size);
  }, []);

  const ss = list(l.store);
  const [f, setF] = useState(0);
  const ids = v.name === "session" ? v.id.split("+") : [];
  const sid = ids[f] ?? ids[0] ?? "";
  const s = sid ? l.store.sessions[sid] : undefined;
  const pend = open(l.store);

  useEffect(() => {
    start();
    magnet();
    keepTime();
    settle();
    loadAccent(api).catch(() => {});
    if (!location.hash.replace(/^#\/?/, ""))
      get("/v1/setup")
        .then((x) => !x.chosen && go({ name: "setup" }))
        .catch(() => {});
    // Every page is ready before it is asked for, once the first one is on screen.
    // The search too: the first letters typed into it would be lost while it loads.
    const t = setTimeout(
      () => [loadSearch, ...Object.values(LOAD)].forEach((load) => void load().catch(() => {})),
      2500,
    );
    return () => clearTimeout(t);
  }, []);
  useEffect(() => (setPop(""), setPal(false)), [v]);

  const two = ids.length > 1;
  const onAction = (a: string, arg = "") => {
    if (a === "new") go({ name: "new" });
    else if (a === "panel:left") setPin((p) => !p);
    else if (a === "panel:right") toggleBeside(two);
    else if (pane.run) pane.run(a, arg);
    else act(a, arg, { shimmer: () => setShim((n) => n + 1) });
  };

  useEffect(() => {
    const on = (e: KeyboardEvent) => {
      // A window or the full screen covers all this: what opened would be behind it.
      if (document.querySelector("dialog[open],.calm")) return;
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") setPal((p) => !p);
      else if (e.altKey && !e.ctrlKey && !e.metaKey) {
        const page = e.shiftKey && NAV.find((x) => (x.key === "-" ? "Minus" : "Digit" + x.key) === e.code);
        const tile = !e.shiftKey && !two && /^Digit[1-9]$/.test(e.code);
        if (e.code === "KeyN") go({ name: "new" });
        else if (e.code === "BracketLeft") setPin((p) => !p);
        else if (e.code === "BracketRight") toggleBeside(two);
        else if (page) go(page.view);
        else if (tile) document.querySelectorAll<HTMLElement>(".dock [data-tile]")[Number(e.code[5]) - 1]?.click();
        else return;
      } else return;
      e.preventDefault();
    };
    addEventListener("keydown", on);
    return () => removeEventListener("keydown", on);
  });

  // The view about to go is still on the page while the next one renders: what travels is measured
  // here, and a copy of the old one fades over the new.
  const host_ = useRef<HTMLElement>(null);
  const view = useRef<HTMLDivElement>(null);
  const key =
    v.name === "session"
      ? "s/" + (ids.length > 1 ? "two" : sid)
      : v.name === "setup"
        ? "setup"
        : v.name === "new"
          ? "new"
          : loc;
  const was = useRef(key);
  if (was.current !== key) {
    depart(view.current, host_.current);
    was.current = key;
  }
  useLayoutEffect(() => {
    document.title = (pend.length ? `(${pend.length}) ` : "") + (s?.bot || s?.title || "smithy");
  }, [pend.length, s?.bot, s?.title]);

  const cold = l.conn === "reconnecting";
  const rail = !!s && (two ? beside.over : beside.open);
  // The chat moves aside for the panel only as much as it has to.
  const shift = rail && !two && w >= 1000 ? Math.min(168, Math.max(0, 336 - (w - 752) / 2)) : 0;
  const side = pin && w >= 1240 && (v.name === "new" || v.name === "session") && !shift && !two;

  let center;
  if (v.name === "new")
    center = <NewSession setup={l.setup} recent={ss} host={host()} shimmer={shim} onAction={onAction} />;
  else if (v.name === "session") center = <Talk ids={ids} f={f} setF={setF} onAction={onAction} />;
  else {
    const Now = PAGE[v.name];
    center = (
      <div class="scroll" data-scroll="p">
        <div class="col page-w">
          <Now onAction={onAction} />
        </div>
      </div>
    );
  }

  return (
    <div
      class={["app", v.name === "new" && "is-home", v.name === "session" && "is-chat", cold && "cold"]
        .filter(Boolean)
        .join(" ")}
    >
      <a class="skip" href="#main" onClick={(e) => (e.preventDefault(), document.getElementById("main")?.focus())}>
        Skip to content
      </a>
      <Backdrop on={v.name === "new"} w={w} />
      {s && w >= 1100 && !two && <Burn s={s} w={w} show={!rail} live={l} />}
      <Toasts />
      <Suspense fallback={null}>
        <CloseGuard />
      </Suspense>
      <Bar
        v={v}
        loc={loc}
        w={w}
        s={s}
        live={l}
        cold={cold}
        pop={pop}
        setPop={setPop}
        pin={side || (pin && w >= 1240)}
        setPin={setPin}
        search={() => setPal(true)}
      />
      {cold && v.name !== "session" && v.name !== "new" && (
        <div class="lostb">
          <Cold />
        </div>
      )}
      {side && <SideList cur={sid} unpin={() => setPin(false)} />}
      <main
        id="main"
        tabIndex={-1}
        ref={host_}
        style={{ "--room": shift ? `${w - 336}px` : "100vw", "--shift": `${-shift}px` }}
      >
        <div class="view" ref={view} key={key}>
          <Boundary key={v.name} what="This view">
            <Suspense fallback={null}>{center}</Suspense>
          </Boundary>
        </div>
      </main>
      <Suspense fallback={null}>
        {s && !rail && !two && w >= 1000 && <Rail s={s} />}
        <Side s={s} on={rail} over={two} />
      </Suspense>
      <Tabs v={v} pending={pend.length} />
      {tool && (
        <Boundary key={tool.kind + ":" + tool.id} what="This view">
          <Suspense
            fallback={
              <Pending what={tool.kind === "files" ? "Files" : tool.kind === "pr" ? "The change" : "Commits"} />
            }
          >
            <SessionTool tool={tool} dir={l.store.sessions[tool.id]?.dir} onClose={() => setTool(tool.back ?? null)} />
          </Suspense>
        </Boundary>
      )}
      {info && (
        <Suspense fallback={null}>
          <InfoPanel info={info} onClose={() => setInfo(undefined)} />
        </Suspense>
      )}
      <CalmView live={l} w={w} />
      <Stay on={pal} ms={130} out={FADE}>
        <Suspense fallback={null}>
          <Palette
            onOpenChange={setPal}
            onAction={onAction}
            theme={document.documentElement.dataset.accent ?? "steel"}
          />
        </Suspense>
      </Stay>
    </div>
  );
}
