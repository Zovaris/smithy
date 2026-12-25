// An open session or a conversation with a bot, or two of them side by side: its name and what goes
// with it on one line, the conversation, and the composer. Each one keeps its own state.
import { lazy, Suspense } from "preact/compat";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { Btn, Dialog, I, type Icon, Menu, Pop, Row, Who } from "../../kit/kit";
import { arrive } from "../../kit/move";
import { setSessionGoal } from "../../lib/actions";
import { act, pane } from "../../lib/act";
import { crumbs } from "../../lib/agenttree";
import { currentServer } from "../../lib/auth";
import { newTopic, ownWork, talkPlace, talkTitle, useBotsNow } from "../../lib/bots";
import {
  beside,
  clearNotes,
  draftOf,
  notesOf,
  setDraft,
  showBeside,
  toggleBeside,
  useChatState,
} from "../../lib/chatstate";
import { copyText } from "../../lib/copy";
import type { Detail } from "../../lib/detail";
import { splitAttached } from "../../lib/images";
import { openPR } from "../../lib/jump";
import { keys } from "../../lib/keys";
import { archiveSession, sendMessage, stopSession, useLive } from "../../lib/live";
import { fails, notifyUndo } from "../../lib/notify";
import { pref, setPref, usePref } from "../../lib/prefs";
import { go, href } from "../../lib/router";
import { clampSize, dropped, focus, other, show, without } from "../../lib/split";
import { agentName, alone, place, type Sess, taken } from "../../lib/store";
import { strays } from "../../lib/strays";
import { VIRTUAL_FROM } from "../../lib/virtual";
import { setSchedule } from "../../lib/workflows";
import { codes, look } from "../../shell/list";
import { Composer } from "./composer";
import { Conversation, Gone } from "./conversation";
import { ModelChip } from "./modelmenu";
import { ContextChip, useReport } from "./window";
import "./talk.css";

const Hello = lazy(() => import("./hello"));
const Offer = lazy(() => import("./offer"));

type Props = { ids: string[]; f: number; setF: (i: number) => void; onAction: (a: string, arg?: string) => void };

export default function Talk({ ids, f, setF, onAction }: Props) {
  const { store } = useLive();
  const two = ids.length > 1;
  const at = Math.min(f, ids.length - 1);
  focus.i = at;
  const box = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState(() => clampSize(pref("split", "50")));
  const [over, setOver] = useState(-1);
  useEffect(() => {
    if (two) beside.over = false;
  }, [two]);
  useEffect(() => {
    if (!two) return;
    const on = (e: KeyboardEvent) => {
      if (e.shiftKey || !e.altKey || e.ctrlKey || e.metaKey || !/^Digit[12]$/.test(e.code)) return;
      e.preventDefault();
      e.stopImmediatePropagation();
      const i = e.code === "Digit1" ? 0 : 1;
      setF(i);
      box.current
        ?.querySelectorAll(":scope > section")
        [i]?.querySelector<HTMLTextAreaElement>(".comp textarea")
        ?.focus();
    };
    addEventListener("keydown", on, true);
    return () => removeEventListener("keydown", on, true);
  }, [two]);

  // A session dragged in from a tile or a list opens in the half it falls on.
  const half = (e: DragEvent) => {
    const r = box.current!.getBoundingClientRect();
    return two && e.clientX - r.left < (r.width * size) / 100 ? 0 : 1;
  };
  const drag = {
    onDragOver: (e: DragEvent) => {
      if (innerWidth < 1000 || !e.dataTransfer?.types.includes("text/uri-list")) return;
      e.preventDefault();
      setOver(half(e));
    },
    onDragLeave: (e: DragEvent) => !box.current?.contains(e.relatedTarget as Node) && setOver(-1),
    onDrop: (e: DragEvent) => {
      if (over < 0) return;
      setOver(-1);
      const id = dropped(e.dataTransfer?.getData("text/uri-list") ?? "");
      if (!id) return;
      e.preventDefault();
      const n = two ? [...ids] : [ids[0], id];
      n[half(e)] = id;
      show(n[0] === n[1] ? [id] : n);
    },
  };
  const one = (id: string, i: number) => {
    const s = store.sessions[id];
    return s ? (
      <Pane
        key={s.id}
        s={s}
        on={i === at}
        ids={ids}
        i={i}
        onAction={onAction}
        shut={two ? () => (setF(0), show(without(ids, i))) : undefined}
      />
    ) : (
      <Missing key={id} loaded={!!store.last} />
    );
  };
  const drop = over >= 0 && (
    <div
      class="tk-drop"
      style={{ left: over && two ? size + "%" : over ? "50%" : 0, right: over ? 0 : 100 - size + "%" }}
    >
      {two ? "Open it here" : "Open it beside"}
    </div>
  );
  if (!two)
    return (
      <div class="tk-one" ref={box} {...drag}>
        {one(ids[0], 0)}
        {drop}
      </div>
    );
  const put = (n: number) => {
    const v = Math.min(70, Math.max(30, n));
    setSize(v);
    setPref("split", String(Math.round(v)));
  };
  return (
    <div class="panes" ref={box} style={{ gridTemplateColumns: `${size}fr ${100 - size}fr` }} {...drag}>
      {ids.map((id, i) => (
        <section
          key={id}
          class={i === at ? "act" : ""}
          aria-label={store.sessions[id]?.title ?? "Session"}
          style={{ "--room": `calc(${i ? 100 - size : size}vw - 16px)` }}
          onPointerDown={() => setF(i)}
          onFocusIn={() => setF(i)}
        >
          {one(id, i)}
        </section>
      ))}
      <div
        class="tk-grip"
        role="separator"
        tabIndex={0}
        aria-orientation="vertical"
        aria-label="Width of the two chats"
        aria-valuemin={30}
        aria-valuemax={70}
        aria-valuenow={Math.round(size)}
        style={{ left: size + "%" }}
        onDblClick={() => put(50)}
        onKeyDown={(e) => {
          const d = e.key === "ArrowLeft" ? -2 : e.key === "ArrowRight" ? 2 : 0;
          if (d) (e.preventDefault(), put(size + d));
        }}
        onPointerDown={(e) => {
          e.preventDefault();
          e.currentTarget.setPointerCapture(e.pointerId);
        }}
        onPointerMove={(e) => {
          if (!e.currentTarget.hasPointerCapture(e.pointerId)) return;
          const r = box.current!.getBoundingClientRect();
          put(((e.clientX - r.left) / r.width) * 100);
        }}
      />
      {drop}
    </div>
  );
}

// A session just started may take a moment to arrive, so it is not called missing at once.
function Missing({ loaded }: { loaded: boolean }) {
  const [late, setLate] = useState(false);
  useEffect(() => {
    const t = setTimeout(() => setLate(true), 1500);
    return () => clearTimeout(t);
  }, []);
  return <Gone loaded={loaded && late} />;
}

type PaneP = {
  s: Sess;
  on: boolean;
  ids: string[];
  i: number;
  onAction: Props["onAction"];
  shut?: () => void;
};
function Pane({ s, on, ids, i, onAction, shut }: PaneP) {
  useChatState();
  const { store, setup } = useLive();
  const root = useRef<HTMLDivElement>(null);
  const items = store.convo[s.id] ?? [];
  const [pop, setPop] = useState("");
  const [shim, setShim] = useState(0);
  const [find, setFind] = useState<{ q: string; n: number }>();
  const [found, setFound] = useState(0);
  const report = useReport(s, store.ctx?.[s.id]?.used);
  const detail = usePref("detail", "expandable") as Detail;
  const notes = notesOf(s.id);
  const [back, setBack] = useState<string>();
  const [sent, setSent] = useState(0);
  const two = ids.length > 1;
  const asks = store.decisions.filter((d) => d.answer == null && d.session === s.id);
  const toggle = (n: string) => (o: boolean) => setPop(o ? n : "");
  useLayoutEffect(() => arrive(root.current), []);

  const run = (a: string, arg = "") =>
    a === "new" || a.startsWith("panel:")
      ? onAction(a, arg)
      : act(a, arg, {
          s,
          setPick: (o) => setPop(o ? "model" : ""),
          shimmer: () => setShim((n) => n + 1),
          openContext: () => (two ? setPop("ctx") : showBeside("Context")),
        });
  useEffect(() => {
    if (!on) return;
    pane.run = run;
    return () => {
      if (pane.run === run) pane.run = undefined;
    };
  });
  useEffect(() => {
    if (!on) return;
    // A long chat keeps only the turns in view, so the browser's own search would miss the rest.
    const key = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey) || e.shiftKey || e.altKey || e.key.toLowerCase() !== "f") return;
      if (items.length < VIRTUAL_FROM && !find) return;
      e.preventDefault();
      setFind(find ?? { q: "", n: 0 });
      root.current?.querySelector<HTMLInputElement>(".tk-find input")?.select();
    };
    addEventListener("keydown", key);
    return () => removeEventListener("keydown", key);
  });

  const send = async (text: string) => {
    const mine = notesOf(s.id);
    setBack(undefined);
    setSent((n) => n + 1);
    await sendMessage(s.id, mine.length ? (await import("../../lib/diff")).withComments(text, mine) : text);
    if (mine.length) clearNotes(s.id);
    return "";
  };
  // What waited for its turn goes back to the box: the stop drops it.
  const stop = async () => {
    const left = items.slice(taken(items)).flatMap((x) => (x.kind === "you" && !ownWork(x.by) ? [x.text] : []));
    try {
      await stopSession(s.id);
    } catch (e) {
      return fails("Could not stop it")(e);
    }
    if (!left.length) return;
    const all = left.map(splitAttached);
    const now = draftOf(s.id);
    setDraft(s.id, { imgs: [...all.flatMap((x) => x.images), ...now.imgs] });
    setBack([...all.map((x) => x.text), now.text].filter(Boolean).join("\n\n"));
  };
  const say = (t: string) => void send(t).catch(fails("Could not send it"));
  const goal = s.goal_state;
  return (
    <div class="tk" ref={root}>
      {find ? (
        <Find
          q={find.q}
          at={found ? (((find.n % found) + found) % found) + 1 : 0}
          of={found}
          set={(q) => setFind({ q, n: -1 })}
          step={(d) => setFind({ ...find, n: find.n + d })}
          close={() => setFind(undefined)}
        />
      ) : (
        <Sub s={s} ids={ids} i={i} shut={shut} run={run} find={() => setFind({ q: "", n: -1 })} />
      )}
      <Conversation
        s={s}
        store={store}
        items={items}
        detail={detail}
        retry={say}
        sent={sent}
        find={find && { ...find, found: setFound }}
        hello={
          <Suspense fallback={null}>
            <Hello s={s} send={say} />
          </Suspense>
        }
      />
      <div class="slot dockd">
        <Composer
          id={s.id}
          focus={on}
          placeholder={`Reply to ${s.bot || agentName(s.agent)}`}
          skills={setup?.skills ?? []}
          paths={setup?.paths}
          descs={setup?.descs}
          agent={s.agent}
          shimmer={shim}
          working={s.status === "working" || s.status === "needs_you"}
          asks={asks}
          elsewhere={strays(store.decisions).length}
          draft={back}
          past={() => items.flatMap((x) => (x.kind === "you" && !ownWork(x.by) ? [splitAttached(x.text).text] : []))}
          onStop={() => void stop()}
          onAction={run}
          // A machine you are only connected to runs no commands typed here.
          onShell={
            currentServer()
              ? undefined
              : async (cmd, bg) => void (await (await import("../../lib/actions")).runShell(s.id, cmd, bg))
          }
          onImage={async (f) => (await import("../../lib/actions")).uploadImage(f, s.id)}
          onFind={async (q) => (await import("../../lib/files")).find(s.id, q)}
          onSend={send}
          notice={
            <Suspense fallback={null}>
              <Offer pr={store.changes?.[s.id]?.pr?.number} />
            </Suspense>
          }
          above={
            !!notes.length && (
              <div class="cm-notes">
                <I n="chat" z={14} />
                {notes.length === 1 ? "1 note" : `${notes.length} notes`} on the change will go with this message
                <button type="button" onClick={() => showBeside("Changes")}>
                  See
                </button>
              </div>
            )
          }
          pills={
            <>
              {!s.bot && place(s) && (
                <span class="ch pj" title={s.dir}>
                  <I n="folder" z={15} />
                  <span class="cut">{place(s)}</span>
                </span>
              )}
              <ModelChip
                s={s}
                ran={report?.model}
                open={pop === "model"}
                setOpen={toggle("model")}
                onTop={() => setShim((n) => n + 1)}
              />
              {s.goal && (
                <span class="an">
                  <button
                    type="button"
                    class={goal === "met" ? "ch goal" : "ch"}
                    title={s.goal}
                    aria-expanded={pop === "goal"}
                    onClick={() => setPop(pop === "goal" ? "" : "goal")}
                  >
                    <I n="flag" z={14} />
                    {goal === "met" ? "Goal met" : goal === "asked" || goal === "capped" ? "Goal paused" : "Goal"}
                  </button>
                  <Pop open={pop === "goal"} close={() => setPop("")} at="start" w={300} cls="up">
                    <h3>Works until this is true</h3>
                    <p class="tk-goal">{s.goal}</p>
                    {(goal === "asked" || goal === "capped") && (
                      <p class="tk-goal t3">
                        {goal === "asked"
                          ? "Paused. It asks you something"
                          : "Paused. It reached its limit of turns or cost"}
                      </p>
                    )}
                    <div class="foot">
                      <Btn
                        s
                        i="x"
                        on={() => {
                          setPop("");
                          setSessionGoal(s.id, "").catch(fails("Could not remove the goal"));
                        }}
                      >
                        Remove the goal
                      </Btn>
                    </div>
                  </Pop>
                </span>
              )}
            </>
          }
          tools={<ContextChip store={store} s={s} r={report} open={pop === "ctx"} setOpen={toggle("ctx")} />}
        />
      </div>
    </div>
  );
}

type SubP = {
  s: Sess;
  ids: string[];
  i: number;
  run: (a: string, arg?: string) => void;
  find: () => void;
  shut?: () => void;
};
function Sub({ s, ids, i, run, find, shut }: SubP) {
  const { store, setup } = useLive();
  const bots = useBotsNow();
  const bot = bots.find((b) => b.name === s.bot);
  const [pick, setPick] = useState(false);
  const [pass, setPass] = useState(false);
  const c = store.changes?.[s.id];
  const up = crumbs(store, s.id);
  const name = s.bot || s.title || "New session";
  const under = s.bot
    ? s.parent || (bot && bot.talks[0]?.id !== s.id)
      ? `${talkTitle(s)}, ${talkPlace(s, bot)}`
      : bot?.about
    : [place(s), c?.branch].filter(Boolean).join(" · ");
  const items = store.convo[s.id] ?? [];

  const archive = async () => {
    try {
      await archiveSession(s.id, !s.archived);
      if (s.archived) return;
      if (shut) shut();
      else go({ name: "new" });
      void notifyUndo(`${s.bot ? talkTitle(s) : name} archived`, () =>
        archiveSession(s.id, false).then(() => go({ name: "session", id: s.id }), fails("Could not bring it back")),
      );
    } catch (e) {
      fails("Could not archive it")(e);
    }
  };
  const live = bot?.routines.filter((r) => r.enabled) ?? [];
  const pause = async (on: boolean) => {
    try {
      for (const r of live) await setSchedule(r.name, on);
      if (!on)
        void notifyUndo(live.length === 1 ? `${live[0].name} is paused` : `${live.length} routines are paused`, () =>
          pause(true),
        );
    } catch (e) {
      fails("Could not change its routines")(e);
    }
  };
  type M = [Icon, string, () => void, boolean?];
  const same: M[] = [
    ["search", "Find in this chat", find],
    ["copy", "Copy as text", () => void import("../../lib/find").then((m) => copyText(m.transcript(items, name)))],
  ];
  const away: M = [s.archived ? "undo" : "archive", s.archived ? "Bring it back" : "Archive", () => void archive()];
  const menu: M[] = s.bot
    ? [
        ["plus", "New topic", () => void (location.hash = "#" + newTopic(s.bot!))],
        ["edit", "About and edit", () => showBeside("About")],
        ...(live.length ? [["pause", "Pause its routines", () => void pause(false)] as M] : []),
        ...same,
        away,
      ]
    : [
        ["fork", "Continue in a copy", () => run("fork")],
        ["archive", "Continue from a summary", () => run("cut")],
        ["users", "Pass to another agent", () => setPass(true)],
        ...same,
        away,
      ];
  const beside_ = codes(store).filter((x) => !ids.includes(x.id));
  const talks = bots.flatMap((b) => b.talks.slice(0, 1)).filter((x) => !ids.includes(x.id));
  const agents = (setup?.agents ?? []).filter((a) => a.ready && a.kind !== "api" && a.name !== s.agent);
  return (
    <div class="sub" data-in="0">
      {shut && <Who bot={s.bot} agent={s.agent} z={24} />}
      {up.length > 0 && (
        <nav class="tk-up" aria-label="Who called it">
          {up.map((x) => (
            <a class="cut" href={href({ name: "session", id: x.id })} title={x.title}>
              {x.bot || x.title}
            </a>
          ))}
        </nav>
      )}
      <b class="cut" title={name}>
        {name}
      </b>
      <span class="cut t3" title={s.bot ? under : s.dir}>
        {s.parent && s.role ? `${s.role} · ` : ""}
        {under}
      </span>
      <span class="sp" />
      {s.archived && <span class="t3 tk-arch">Archived</span>}
      {c?.pr && (
        <button type="button" class="chip" title={c.pr.title} onClick={() => openPR(s.id)}>
          <I n="merge" z={14} />
          PR {c.pr.number}
        </button>
      )}
      {!!(c?.added || c?.removed) && alone(store, s) && (
        <button type="button" class="chip" title="See the changes" onClick={() => showBeside("Changes")}>
          <em>+{c.added ?? 0}</em>
          <s>−{c.removed ?? 0}</s>
        </button>
      )}
      {!shut && (
        <span class="an wonly">
          <button
            type="button"
            class="ib s"
            aria-label="Open another beside"
            title="Open another beside"
            aria-expanded={pick}
            onClick={() => setPick(!pick)}
          >
            <I n="split" z={17} />
          </button>
          <Pop open={pick} close={() => setPick(false)} at="end" w={330}>
            <h3>Beside this one</h3>
            <div class="tk-ls">
              {[...talks, ...beside_].slice(0, 40).map((x) => (
                <Row
                  key={x.id}
                  lead={<Who bot={x.bot} agent={x.agent} z={30} state={look(x)} />}
                  t={x.bot || x.title || "New session"}
                  d={x.bot ? talkTitle(x) : place(x)}
                  on={() => (setPick(false), show(other(ids, i, x.id)))}
                />
              ))}
            </div>
            {!talks.length && !beside_.length && <p class="nil">There is no other session yet.</p>}
          </Pop>
        </span>
      )}
      <button
        type="button"
        class={shut ? "ib s" : "ib s narrow"}
        aria-label="Side panel"
        title={`Side panel (${keys("alt+]")})`}
        aria-pressed={shut ? beside.over : beside.open}
        onClick={() => toggleBeside(!!shut)}
      >
        <I n="panel" z={17} />
      </button>
      <Menu of={menu} />
      {shut && (
        <button type="button" class="ib s" aria-label={"Close " + name} title="Close" onClick={shut}>
          <I n="x" z={16} />
        </button>
      )}
      <Dialog open={pass} close={() => setPass(false)} t="Pass to another agent" w={440}>
        <p>It writes down where this session is, and the other agent starts from there in a new one.</p>
        <div class="tk-ls">
          {agents.map((a) => (
            <Row
              key={a.name}
              lead={<Who agent={a.name} z={32} />}
              t={agentName(a.name)}
              on={() => (setPass(false), run("handoff", "to " + a.name))}
            />
          ))}
          <Row
            lead={
              <span class="ic">
                <I n="file" z={17} />
              </span>
            }
            t="Only write it down"
            d="A file in the project, to read or pass on"
            on={() => (setPass(false), run("handoff"))}
          />
        </div>
      </Dialog>
    </div>
  );
}

type FindP = {
  q: string;
  at: number;
  of: number;
  set: (q: string) => void;
  step: (d: number) => void;
  close: () => void;
};
const Find = ({ q, at, of, set, step, close }: FindP) => (
  <div class="sub tk-find" role="search">
    <label class="srch">
      <I n="search" z={15} />
      <input
        autofocus
        ref={(e) => void (e && !e.dataset.on && ((e.dataset.on = "1"), e.focus()))}
        placeholder="Find in this chat"
        aria-label="Find in this chat"
        value={q}
        onInput={(e) => set(e.currentTarget.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter") (e.preventDefault(), step(e.shiftKey ? -1 : 1));
          else if (e.key === "Escape") (e.preventDefault(), close());
        }}
      />
      {q.trim() && <span role="status">{of ? `${at} of ${of}` : "Nothing"}</span>}
    </label>
    <Btn s k="g" i="up" label="The one before" off={!of} on={() => step(-1)} />
    <Btn s k="g" i="dn" label="The next one" off={!of} on={() => step(1)} />
    <Btn s k="g" i="x" label="Close" on={close} />
  </div>
);
