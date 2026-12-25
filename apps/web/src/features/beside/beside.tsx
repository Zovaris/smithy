// What stands beside a chat: a rail with its parts, and the panel one of them opens. The parts of a
// bot are about who it is; those of a session are about the change it makes.
import { useLayoutEffect, useMemo, useRef } from "preact/hooks";
import BotAbout from "../../components/botabout";
import { Glide, I, type Icon } from "../../kit/kit";
import { enter } from "../../kit/move";
import { Stay } from "../../kit/settle";
import { useBotsNow } from "../../lib/bots";
import { beside, closeBeside, showBeside, useChatState } from "../../lib/chatstate";
import { parse } from "../../lib/diff";
import { keys } from "../../lib/keys";
import { useLive } from "../../lib/live";
import type { Sess } from "../../lib/store";
import { run } from "../../lib/timeline";
import { useJobs } from "../tasks/tasks";
import { Talks } from "./about";
import { Changes } from "./changes";
import { Context } from "./context";
import { Links } from "./links";
import { Steps } from "./steps";
import { family, Team } from "./team";
import "./beside.css";

type Tab = [string, Icon, number?];
function useTabs(s: Sess): Tab[] {
  const { store } = useLive();
  const bot = useBotsNow().find((b) => b.name === s.bot);
  const jobs = useJobs().filter((j) => j.state === "running" && (!j.session || j.session === s.id)).length;
  const patch = store.diffs[s.id]?.patch;
  const files = useMemo(() => parse(patch ?? "").length, [patch]);
  const steps = run(store, s).count;
  const l = store.links?.[s.id];
  const links = (l?.prs?.length ?? 0) + (l?.issues?.length ?? 0);
  const team = family(store, s.id).filter((x) => x.status === "working").length + jobs;
  const work: Tab[] = [
    ["Changes", "file", files],
    ["Steps", "list", steps],
    ["Team", "users", team],
    ["Links", "link", links],
    ["Context", "gauge"],
  ];
  if (!s.bot) return work;
  // A bot has the parts of a session only when there is something in them, or one was asked for.
  const has: Record<string, boolean> = {
    Changes: files > 0,
    Team: team > 0,
    Links: links > 0,
    Steps: true,
    Context: true,
  };
  return [["About", "bot"], ["Talks", "chat", bot?.talks.length], ...work.filter(([t]) => has[t] || beside.tab === t)];
}

const N = ({ n }: { n?: number }) => (n ? <em>{n > 99 ? "99+" : n}</em> : null);

/** Rail is the parts of the open chat at its right, while the panel is closed. */
export function Rail({ s }: { s: Sess }) {
  useChatState();
  const tabs = useTabs(s);
  const r = useRef<HTMLElement>(null);
  useLayoutEffect(() => enter(r.current, 14, 0, 60, 220), [!s.bot]);
  return (
    <nav class="rail" ref={r} aria-label="Beside the chat">
      {tabs.map(([t, i, n]) => (
        <button type="button" key={t} onClick={() => showBeside(t)}>
          <span>
            <I n={i} z={19} />
            <N n={n} />
          </span>
          {t}
        </button>
      ))}
    </nav>
  );
}

/** Side is the panel. over is while two chats are open: it stands on top of them. */
export function Side({ s, on, over }: { s?: Sess; on: boolean; over: boolean }) {
  useChatState();
  const last = useRef(s);
  if (s) last.current = s;
  const x = last.current;
  return (
    <Stay on={on && !!x} ms={140} out={[{ opacity: 1 }, { opacity: 0, translate: "18px" }]}>
      {x && <Panel s={x} over={over} />}
    </Stay>
  );
}

function Panel({ s, over }: { s: Sess; over: boolean }) {
  const { store } = useLive();
  const tabs = useTabs(s);
  const bot = useBotsNow().find((b) => b.name === s.bot);
  const t = tabs.some((y) => y[0] === beside.tab) ? beside.tab : tabs[0][0];
  const n = tabs.findIndex((y) => y[0] === t);
  const r = useRef<HTMLElement>(null);
  const box = useRef<HTMLDivElement>(null);
  const was = useRef(n);
  useLayoutEffect(() => {
    const a = r.current!;
    enter(a, 22, 0, 0, 280);
    // On top of the chat it takes the focus, so that Escape closes it; beside it you go on writing.
    if (!over && !matchMedia("(max-width: 999px)").matches) return;
    const from = document.activeElement as HTMLElement | null;
    a.focus({ preventScroll: true });
    return () => {
      const now = document.activeElement;
      if (!now || now === document.body || a.contains(now)) from?.isConnected && from.focus({ preventScroll: true });
    };
  }, []);
  // The next part comes in from the side its tab is on.
  useLayoutEffect(() => {
    const d = Math.sign(n - was.current);
    was.current = n;
    if (!box.current) return;
    box.current.scrollTop = 0;
    if (d) enter(box.current, d * 26, 0, 0, 260);
  }, [s.id + t]);
  return (
    <aside
      class={"float right" + (over ? " over" : "")}
      ref={r}
      tabIndex={-1}
      aria-label="Beside the chat"
      onKeyDown={(e) => {
        if (e.key !== "Escape" || e.defaultPrevented) return;
        e.stopPropagation();
        closeBeside(over);
      }}
    >
      <div class="ph tabsh">
        <Glide cls="ptabs" label="Beside the chat">
          {tabs.map(([k, i, m]) => (
            <button type="button" key={k} aria-pressed={k === t} onClick={() => showBeside(k)}>
              <span>
                <I n={i} z={18} />
                <N n={m} />
              </span>
              {k}
            </button>
          ))}
        </Glide>
        <button
          type="button"
          class="ib s"
          aria-label="Close"
          title={`Close (${keys("alt+]")})`}
          onClick={() => closeBeside(over)}
        >
          <I n="x" z={16} />
        </button>
      </div>
      <div class="ls" ref={box}>
        {t === "About" && (bot ? <BotAbout b={bot} cur={s.id} /> : <p class="nil">This bot is not here any more.</p>)}
        {t === "Talks" && bot && <Talks b={bot} cur={s.id} />}
        {t === "Changes" && <Changes key={s.id} store={store} s={s} />}
        {t === "Steps" && <Steps key={s.id} store={store} s={s} />}
        {t === "Team" && <Team store={store} s={s} />}
        {t === "Links" && <Links key={s.id} store={store} s={s} />}
        {t === "Context" && <Context store={store} s={s} />}
      </div>
    </aside>
  );
}
