// One session's turns: your messages on the right, the agent's words, the tools it used folded in one
// line, what was decided, and a line that says what goes on while a turn runs.
import type { ComponentChildren, RefObject } from "preact";
import { lazy, memo, Suspense } from "preact/compat";
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "preact/hooks";
import { Known, Md } from "../../components/md";
import { label, split } from "../../components/ui";
import { Btn, Empty, Harness, I, Who } from "../../kit/kit";
import { Stay } from "../../kit/settle";
import { enter, still } from "../../kit/move";
import { answers, option } from "../../lib/askview";
import { asked, itself, ownWork, said } from "../../lib/bots";
import type { Detail } from "../../lib/detail";
import { fallbacks } from "../../lib/fallback";
import { hits } from "../../lib/find";
import { imageRefs, splitAttached, toolImages } from "../../lib/images";
import { knownPath, mention, openFiles, sessionPaths } from "../../lib/jump";
import { useLive } from "../../lib/live";
import { verbOf } from "../../lib/loader";
import { notify } from "../../lib/notify";
import {
  agentName,
  type Dec,
  type Item,
  prose,
  type Sess,
  sessionModel,
  type Store,
  taken,
  type Tool,
} from "../../lib/store";
import { dur } from "../../lib/timeline";
import { doing, open, toolArg, toolName } from "../../lib/toolname";
import { failure, liveRate, running, turnMeta, turnText } from "../../lib/turnmeta";
import { at, atBottom, useRows } from "../../lib/virtual";
import { MsgBar } from "./msgbar";
import { Shots } from "./shot";
import ShellBlock from "./shellblock";
import "./conversation.css";

const Refined = lazy(() => import("./refined"));

type You = Extract<Item, { kind: "you" }>;
const lastYou = (l: Item[]) => l.filter((x) => x.kind === "you").at(-1);

// codeAt is the inline `path:line` under the pointer, jumpAt a plain-text one Md made a link.
function codeAt(e: Event) {
  const c = (e.target as HTMLElement).closest?.("code");
  const m = c && !c.closest("pre") ? mention(" " + c.textContent) : null;
  return m && c ? { c, m } : null;
}
function jumpAt(e: Event) {
  const j = (e.target as HTMLElement).closest?.<HTMLElement>(".md-jump");
  return j?.dataset.path ? { path: j.dataset.path, line: +(j.dataset.line ?? 0) || undefined } : null;
}

const Did = ({ d }: { d: Dec }) =>
  d.answer == null ? null : (
    <>
      {answers(d).map(({ q, a }) => (
        <div class="did">
          <I n="check" z={15} />
          <span class="cv-q">
            {split(q).title.split("\n")[0]} <b>{d.options.includes(a) ? option(label(a)).label : option(a).label}</b>
          </span>
        </div>
      ))}
    </>
  );

function ToolRow({ t, open, live }: { t: Tool; open: boolean; live: boolean }) {
  const runs = t.running && live;
  return (
    <details class="cv-t" open={open}>
      <summary>
        <b title={t.name}>{toolName(t.name)}</b>
        <code class="cut">{toolArg(t)}</code>
        <span class="sp" />
        {t.is_error && <span class="bad">failed</span>}
        {runs ? (
          <i class="spin" role="img" aria-label="Running" />
        ) : (
          <span class="t3">{t.running ? "stopped" : t.took === "0.0s" ? "" : t.took}</span>
        )}
        <I n="chev" z={13} />
      </summary>
      <pre>
        {t.output || (runs ? "It still runs" : t.running ? "It was stopped before it ended" : "It returned nothing")}
      </pre>
    </details>
  );
}

// A run of tools is one line; it opens by itself while it runs, or always in the verbose detail.
function Tools({
  tools,
  detail,
  live,
  busy,
  sid,
  dir,
}: {
  tools: Tool[];
  detail: Detail;
  live: boolean;
  busy: boolean;
  sid: string;
  dir: string;
}) {
  const [set, setSet] = useState<boolean>();
  const bad = tools.filter((t) => t.is_error).length;
  const names = [...new Set(tools.map((t) => toolName(t.name)))].join(", ");
  const open = set ?? (detail === "verbose" || (detail === "expandable" && live));
  return (
    <>
      <details class="tools" open={open}>
        <summary onClick={(e) => (e.preventDefault(), setSet(!open))}>
          <I n="chev" z={14} />
          {tools.length === 1 ? "1 step" : `${tools.length} steps`}
          <span class="t3 cut">{names}</span>
          {!!bad && <span class="cv-bad">{bad} failed</span>}
        </summary>
        {open && tools.map((t) => <ToolRow key={t.id} t={t} open={detail === "verbose"} live={busy} />)}
      </details>
      <Shots sid={sid} images={[...new Set(tools.flatMap((t) => toolImages(t, dir)))]} quiet />
    </>
  );
}

const GOAL = /^\s*goal (.+)$/s;
const goalText = (g: string) =>
  g === "cleared" ? "The goal was removed" : g.startsWith("set: ") ? "Goal: " + g.slice(5) : `Goal ${g}`;

type RowProps = {
  it: Item;
  last: boolean;
  took: string;
  tps: string;
  s: Sess;
  detail: Detail;
  decisions: Record<string, Dec>;
  from: string;
};

// Your message, and why it has no answer yet when it was sent while a turn ran.
function Mine({ it, sid, box, why }: { it: You; sid: string; box?: RefObject<HTMLDivElement | null>; why?: string }) {
  const a = splitAttached(it.text);
  return (
    <>
      <div class={why ? "me wait" : "me"} ref={box}>
        <Shots sid={sid} images={a.images} />
        {a.text}
      </div>
      {why && <p class="cv-wait">{why}</p>}
    </>
  );
}
const LOST = "It did not read this. The session was stopped first";

// Memoised on its own props: a streamed token changes the last item only, and renders only that one.
const Turn = memo(function Turn({ it, last, took, tps, s, detail, decisions, from }: RowProps) {
  const ref = useRef<HTMLDivElement>(null);
  // Only what has just been said comes in moving: your message out of the composer, the rest from below.
  useLayoutEffect(() => {
    if (!last || Date.now() - Date.parse(it.at) > 4000) return;
    enter(ref.current, it.kind === "you" ? -20 : 0, it.kind === "you" ? 60 : 8, 0, it.kind === "you" ? 420 : 260);
  }, []);
  if (it.kind === "you") {
    if (from)
      return (
        <details class="when cv-w">
          <summary>
            <I n="clock" z={15} />
            {from}
            {it.by === "wake" ? (/^- (.+)$/m.exec(it.text)?.[1] ?? "").replace(/^(?=.)/, ": ") : ""}
            <I n="chev" z={13} />
          </summary>
          <pre>{asked(it.by, it.text)}</pre>
        </details>
      );
    return <Mine it={it} sid={s.id} box={ref} why={it.wait === "lost" ? LOST : ""} />;
  }
  if (it.kind === "note")
    return (
      <div class="did" ref={ref} role="note">
        <I n="info" z={15} />
        {it.text}
      </div>
    );
  if (it.kind === "shell") return <ShellBlock x={it.x} />;
  const busy = last && s.status === "working";
  const text = turnText(it);
  const seq = it.seq;
  return (
    <div class="cv-turn" ref={ref}>
      {it.parts.map((p, i) => {
        if (p.kind === "tools")
          return (
            <Tools
              tools={p.tools}
              detail={detail}
              live={busy && i === it.parts.length - 1}
              busy={busy}
              sid={s.id}
              dir={s.dir}
            />
          );
        if (p.kind !== "text") return decisions[p.id] ? <Did d={decisions[p.id]} /> : null;
        const goal = GOAL.exec(p.text);
        if (goal && p.text.startsWith("\n\ngoal "))
          return (
            <div class="did">
              <I n="flag" z={15} />
              {goalText(goal[1].trim())}
            </div>
          );
        const raw = prose(s.bot ? said(p.text) : p.text);
        return raw.trim() ? (
          <div class={it.parts[i - 1]?.kind === "text" ? "say more" : "say"}>
            <Md text={raw.trim()} sid={s.id} />
            <Shots sid={s.id} images={imageRefs(raw, s.dir)} quiet />
          </div>
        ) : null;
      })}
      {!busy && text && (
        <MsgBar
          id={s.id + "@" + it.at}
          text={text}
          who={sessionModel(s.agent, s.model) || agentName(s.agent)}
          took={took}
          tps={tps}
          at={it.at}
          onFork={seq ? () => void import("./fork").then((f) => f.fork(s.id, seq)) : undefined}
        />
      )}
    </div>
  );
});

// A call that ends at once is followed by the next one: its name stays a moment, so the line does not blink.
const HOLD = 700;
function useHeld(text: string): string {
  const [was, setWas] = useState(text);
  useEffect(() => {
    if (text) return setWas(text);
    const t = setTimeout(() => setWas(""), HOLD);
    return () => clearTimeout(t);
  }, [text]);
  return text || was;
}

// What goes on now: the call that runs and for how long, else the turn's word and its speed, or why
// nothing moves yet.
function Busy({ s, store, items }: { s: Sess; store: Store; items: Item[] }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, []);
  const sum = !!store.compacting?.[s.id];
  const wait = s.status === "working" && /^queued:/.test(s.detail ?? "");
  const turn = running(items, true);
  const call = useHeld(doing(items));
  const since = Date.parse(open(items).at(-1)?.at ?? "");
  const long = now - since >= 3000 ? dur(Math.floor((now - since) / 1000) * 1000).replace(".0s", "s") : "";
  const rate = sum || wait ? "" : call ? long : liveRate(turn, now).replace(" tok/s", " tokens a second");
  const verb = verbOf(s.id, lastYou(items)?.at ?? s.updated);
  const text = sum
    ? "Summing up the start of this chat to free space"
    : wait
      ? "Waiting for a free place. It starts when another session ends"
      : call || verb.replace(/^./, (c) => c.toUpperCase());
  return (
    <div class="busyline" role="status" data-busy={sum ? "sum" : wait ? "wait" : "turn"}>
      {s.bot ? (
        <span data-fly="work">
          <Who bot={s.bot} z={30} state="work" />
        </span>
      ) : (
        <span data-fly="work">
          <Harness a={s.agent} z={30} state="work" />
        </span>
      )}
      <span class="shim cut">{text}</span>
      {rate && <span class="t3">{rate}</span>}
    </div>
  );
}

const spots = new Map<string, { row: number; top: number }>();
/** mark keeps which row is at the top of the view, and how far into it you are. */
function mark(b: HTMLElement, id: string) {
  const y = b.getBoundingClientRect().top;
  for (const e of b.querySelectorAll<HTMLElement>(".cv-r[data-index]")) {
    const r = e.getBoundingClientRect();
    if (r.bottom > y) return spots.set(id, { row: Number(e.dataset.index), top: r.top - y });
  }
}

// The line folds when the turn ends, so what you read comes down with it and does not jump.
const FOLD = [
  { height: "32px", minHeight: "0", marginTop: "20px", opacity: 1, overflow: "clip" },
  { height: "0px", minHeight: "0", marginTop: "0px", opacity: 0, overflow: "clip" },
];

type P = {
  s: Sess;
  store: Store;
  items: Item[];
  detail?: Detail;
  // hello is what an empty chat shows.
  hello: ComponentChildren;
  retry: (text: string) => void;
  // sent counts the messages that left from here.
  sent?: number;
  find?: { q: string; n: number; found: (n: number) => void };
};

export function Conversation({ s, store, items: all, detail = "expandable", hello, retry, find, sent = 0 }: P) {
  const n = taken(all);
  const items = useMemo(() => (n < all.length ? all.slice(0, n) : all), [all]);
  const waits = all.slice(n) as You[];
  const [since] = useState(Date.now);
  const synced = !!useLive().synced;
  const decisions = useMemo(() => Object.fromEntries(store.decisions.map((d) => [d.id, d])), [store.decisions]);
  const shown = useRef(0);
  useEffect(() => {
    const f = fallbacks(items, since);
    f.slice(shown.current).forEach((t) => void notify(t));
    shown.current = f.length;
  }, [items]);

  const box = useRef<HTMLDivElement>(null);
  const stick = useRef(true);
  const [away, setAway] = useState(false);
  const top = useRef(0);
  // Where you were reading is kept while you look at another chat.
  const spot = useRef(spots.get(s.id));
  const down = () => {
    const b = box.current;
    if (!b) return;
    b.scrollTop = b.scrollHeight;
    top.current = b.scrollTop;
  };
  // The way back to the newest shows once it is out of sight, also when it went there by itself.
  const see = () => {
    const b = box.current;
    if (b) setAway(!stick.current && b.scrollHeight - b.scrollTop - b.clientHeight > 260);
  };
  // What you send is what you look at next.
  const was = useRef(sent);
  if (was.current !== sent) {
    was.current = sent;
    stick.current = true;
  }
  useLayoutEffect(() => void (stick.current && down()));
  // What grows without a render here (a card or an image loading, a measured row) keeps the end in view,
  // and so does the composer when it takes room.
  useEffect(() => {
    const b = box.current!;
    const o = new ResizeObserver(() => (stick.current ? down() : see()));
    o.observe(b);
    o.observe(b.firstElementChild!);
    return () => o.disconnect();
  }, []);

  // A long chat renders the turns in view; a turn's measured height replaces the guess.
  const list = useRef<HTMLDivElement>(null);
  const rows = useRows({
    count: items.length,
    scroller: box,
    list,
    estimate: (i) => (items[i]?.kind === "agent" ? 120 : 60),
    end: true,
  });
  const paths = useMemo(() => sessionPaths(items), [items]);
  // It keeps its identity while the paths are the same, so a token renders none of the rows for it.
  const known = useMemo(() => (p: string) => knownPath(paths, p), [[...paths].sort().join("\n")]);

  // Rows take their real height as they come in, so the place is looked for until it stays.
  useLayoutEffect(() => {
    const to = spot.current;
    if (!to || !items.length) return;
    spot.current = undefined;
    stick.current = false;
    if (rows.on) rows.v.scrollToIndex(to.row, { align: "start" });
    // Until then, or until you move it.
    const until = performance.now() + 500;
    let frame = 0;
    const put = () => {
      const b = box.current;
      const e = b?.querySelector(`[data-index="${to.row}"]`);
      const off = b && e ? e.getBoundingClientRect().top - b.getBoundingClientRect().top - to.top : 0;
      if (b && Math.abs(off) > 1) b.scrollTop += off;
      if (performance.now() < until) frame = requestAnimationFrame(put);
    };
    put();
    const free = () => cancelAnimationFrame(frame);
    const by = ["wheel", "touchstart", "pointerdown", "keydown"];
    by.forEach((k) => addEventListener(k, free, { once: true, passive: true }));
    return () => (free(), by.forEach((k) => removeEventListener(k, free)));
  }, [!items.length]);

  const got = useMemo(() => (find ? hits(items, find.q) : []), [items, find?.q]);
  const target = got.length ? got[(((find?.n ?? 0) % got.length) + got.length) % got.length] : -1;
  useEffect(() => find?.found(got.length), [got.length]);
  useEffect(() => {
    if (target < 0) return;
    stick.current = false;
    if (rows.on) rows.v.scrollToIndex(target, { align: "center" });
    const t = setTimeout(() => {
      const e = box.current?.querySelector<HTMLElement>(`[data-index="${target}"]`);
      e?.scrollIntoView({ block: "center", behavior: rows.on || still() ? "auto" : "smooth" });
    }, 60);
    return () => clearTimeout(t);
  }, [target, find?.q]);

  const row = (it: Item, k: number) => {
    const last = k === items.length - 1;
    const m = it.kind === "agent" ? turnMeta(items, k, s.updated, s.status === "working") : { took: "", tps: "" };
    const by = it.kind === "you" && ownWork(it.by) ? it.by : undefined;
    return (
      <Turn
        it={it}
        last={last}
        took={m.took}
        tps={m.tps}
        s={s}
        detail={detail}
        decisions={decisions}
        from={by ? itself(by, store.sessions) : ""}
      />
    );
  };
  // A long chat has only some rows on the page, so what a row looks like cannot depend on the one over it.
  const cls = (k: number) =>
    "cv-r" +
    (k === target ? " hit" : "") +
    (items[k - 1]?.kind === "agent" && items[k].kind !== "agent" ? " clear" : "");
  const failed = s.status === "failed" && !!s.detail;
  const why = failure(s.detail);
  const end = items.at(-1);
  // The answer over it may have said the reason already.
  const told = failed && !!end && turnText(end).includes(why.text);
  const mine = lastYou(items);
  return (
    <div class="cv">
      <div
        class="scroll talk"
        data-scroll={"t" + s.id}
        ref={box}
        onScroll={(e) => {
          // Only going up lets go of the end: a question that opens below moves it too, and is not you.
          const y = e.currentTarget.scrollTop;
          if (atBottom(e.currentTarget)) stick.current = true;
          else if (y < top.current) stick.current = false;
          top.current = y;
          if (stick.current) spots.delete(s.id);
          else mark(e.currentTarget, s.id);
          see();
        }}
        onMouseOver={(e) => {
          const h = codeAt(e);
          if (!h || h.c.dataset.jump) return;
          h.c.dataset.jump = "1";
          h.c.title = "Open the file";
        }}
        onClick={(e) => {
          const h = codeAt(e),
            j = jumpAt(e);
          if (h) openFiles(s.id, h.m.path, h.m.line);
          else if (j) openFiles(s.id, j.path, j.line);
        }}
        onKeyDown={(e) => {
          const j = e.key === "Enter" ? jumpAt(e) : null;
          if (j) openFiles(s.id, j.path, j.line);
        }}
        role="log"
        aria-label="Conversation"
        aria-live="polite"
        tabIndex={0}
      >
        <Known.Provider value={known}>
          <div class="col" data-in="1">
            {!items.length && (synced ? hello : <Loading />)}
            {rows.on ? (
              <div ref={list} style={`position:relative;height:${rows.size}px;flex:none`}>
                {rows.items.map((r) => (
                  <div
                    key={r.key}
                    class={cls(r.index)}
                    data-index={r.index}
                    ref={rows.v.measureElement}
                    style={at(r, rows.v.options.scrollMargin)}
                  >
                    {row(items[r.index], r.index)}
                  </div>
                ))}
              </div>
            ) : (
              items.map((it, k) => (
                <div key={k} class={cls(k)} data-index={k}>
                  {row(it, k)}
                </div>
              ))
            )}
            {!!items.length && (
              <Suspense fallback={null}>
                <Refined s={s} items={items} />
              </Suspense>
            )}
            <Stay on={s.status === "working" || !!store.compacting?.[s.id]} ms={200} out={FOLD}>
              <Busy s={s} store={store} items={items} />
            </Stay>
            {waits.map((it) => (
              <Mine
                key={it.seq}
                it={it}
                sid={s.id}
                why={s.status === "working" || s.status === "needs_you" ? "It reads this when it finishes" : LOST}
              />
            ))}
            {s.status === "done" && s.detail === "stopped" && end?.kind === "you" && !end.wait && !waits.length && (
              <div class="did">
                <I n="stop" z={15} />
                It was stopped before it answered
              </div>
            )}
            {failed && (
              <div class="did bad" role="alert">
                <I n="warn" z={15} />
                <span class="cv-q">
                  {why.more ? why.text : told ? "The turn failed" : `The turn failed: ${why.text}`}
                  {why.more && (
                    <details class="cv-why">
                      <summary>
                        What it said
                        <I n="chev" z={13} />
                      </summary>
                      {why.more}
                    </details>
                  )}
                </span>
                {mine?.kind === "you" && (
                  <Btn s i="turn" on={() => retry(mine.text)}>
                    Try again
                  </Btn>
                )}
              </div>
            )}
          </div>
        </Known.Provider>
      </div>
      {away && (
        <button
          type="button"
          class="cv-down"
          aria-label="Go to the newest message"
          title="Go to the newest message"
          onClick={() => {
            stick.current = true;
            box.current?.scrollTo({ top: box.current.scrollHeight, behavior: rows.on || still() ? "auto" : "smooth" });
          }}
        >
          <I n="dn" z={17} />
        </button>
      )}
    </div>
  );
}

const Loading = () => (
  <div class="cv-load" role="status" aria-label="Reading the conversation">
    <i />
    <i />
    <i />
  </div>
);

/** Gone is a link to a session that is not here. */
export const Gone = ({ loaded }: { loaded: boolean }) =>
  loaded ? (
    <div class="cv-gone">
      <Empty i="chat" t="This session is not here" d="It was removed, or it is on another machine.">
        <a class="btn p" href="#/new">
          <I n="plus" z={16} />
          New session
        </a>
      </Empty>
    </div>
  ) : (
    <div class="col">
      <Loading />
    </div>
  );
