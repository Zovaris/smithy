import { said } from "../../lib/bots";
import type { ComponentChildren } from "preact";
import { lazy, memo, Suspense } from "preact/compat";
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "preact/hooks";
import { fallbacks } from "../../lib/fallback";
import { notify } from "../../lib/notify";
import { Icon } from "@zovaris/sephiro/icon";
import { Notice } from "@zovaris/sephiro/notice";
import "@zovaris/sephiro/css/icon.css";
import "@zovaris/sephiro/css/notice.css";
import { toolIcon } from "../../components/icons";
import {
  prose,
  agentName,
  sessionModel,
  argLine,
  initials,
  type Dec,
  type Item,
  type Sess,
  type Tool,
} from "../../lib/store";
import { Known, Md } from "../../components/md";
import type { Detail } from "../../lib/detail";
import { at, atBottom, useRows } from "../../lib/virtual";
import { knownPath, mention, openFiles, sessionPaths } from "../../lib/jump";
import { useLive } from "../../lib/live";
import { Loading } from "../../components/loading";
import { running, turnMeta, turnText } from "../../lib/turnmeta";
import { MsgBar } from "./msgbar";
import { Working } from "./loader";
import { imageRefs, splitAttached, toolImages } from "../../lib/images";

// codeAt is the inline `path:line` code under the pointer, and what it names: a click opens the
// file at that line in /files.
function codeAt(e: Event) {
  const c = (e.target as HTMLElement).closest?.("code");
  const m = c && !c.closest("pre") ? mention(" " + c.textContent) : null;
  return m && c ? { c, m } : null;
}

// jumpAt is the plain-text path:line link under the pointer (Md marks only the session's paths).
function jumpAt(e: Event) {
  const j = (e.target as HTMLElement).closest?.<HTMLElement>(".md-jump");
  return j?.dataset.path ? { path: j.dataset.path, line: +(j.dataset.line ?? 0) || undefined } : null;
}

// A question waits in the ask panel on the composer; once answered it stays here as one line.
const Decision = ({ d }: { d: Dec }) =>
  d.answer == null ? null : (
    <p class="done-line">
      <span class="ck">✓</span>
      <span class="q">{d.question}</span>
      <span class="t3">·</span>
      <span>{d.answer}</span>
    </p>
  );
const ShellBlock = lazy(() => import("./shellblock"));
// Thumbnails load with the first message that has an image, off the first-load budget.
const Thumbs = lazy(() => import("./images"));
const Pics = ({ sid, images, quiet }: { sid: string; images: string[]; quiet?: boolean }) =>
  images.length ? (
    <Suspense fallback={null}>
      <Thumbs sid={sid} images={images} quiet={quiet} />
    </Suspense>
  ) : null;
const Mark = lazy(() => import("../../components/marks"));
const ByItself = lazy(() => import("./byitself"));
const BotFace = lazy(() => import("../../components/botface"));
const Av = ({ s }: { s: Sess }) => (
  <div class={"av" + (s.bot ? " bot" : "")} aria-hidden="true">
    <Suspense fallback={s.bot ? null : initials(s.agent)}>
      {s.bot ? <BotFace name={s.bot} size={26} /> : <Mark agent={s.agent} />}
    </Suspense>
  </div>
);

const cost = (s: Sess) => (s.usage?.cost_usd != null ? " · $" + s.usage.cost_usd.toFixed(2) : "");

// Tools is a run of tool calls in the /mode detail: minimal folds the run into one line, expandable
// shows a header per tool, verbose opens every one.
function Tools({ tools, detail, sid = "", dir = "" }: { tools: Tool[]; detail: Detail; sid?: string; dir?: string }) {
  const pics = sid ? [...new Set(tools.flatMap((t) => toolImages(t, dir)))] : [];
  return (
    <>
      {pics.length > 0 && <Pics sid={sid} images={pics} quiet />}
      <ToolList tools={tools} detail={detail} />
    </>
  );
}

function ToolList({ tools, detail }: { tools: Tool[]; detail: Detail }) {
  if (detail === "minimal")
    return (
      <details class="tool">
        <summary>
          <Icon name="term" />
          <span class="k">{tools.length} tools</span>
          <span class="a">{tools.map((t) => t.name).join(", ")}</span>
        </summary>
        <ToolList tools={tools} detail="expandable" />
      </details>
    );
  return (
    <div class="tools">
      {tools.map((t) => (
        <details class={"tool" + (t.is_error ? " err" : "")} open={detail === "verbose"}>
          <summary>
            <Icon name={toolIcon(t.name)} />
            <span class="k">{t.name}</span>
            <span class="a">{argLine(t)}</span>
            {t.is_error && <span class="st fail">failed</span>}
            {t.took && <span>{t.took}</span>}
          </summary>
          {t.output ? <pre>{t.output}</pre> : <pre class="t3">no output</pre>}
        </details>
      ))}
    </div>
  );
}

// textPart is one text part of an answer: its prose as Markdown, and the images it names.
function textPart(text: string, sid: string, dir: string) {
  const raw = prose(text),
    t = raw.trim();
  return t ? (
    <>
      <Md text={t} sid={sid} />
      <Pics sid={sid} images={imageRefs(raw, dir)} quiet />
    </>
  ) : null;
}

type RowProps = {
  it: Item;
  first: boolean;
  bar: boolean;
  took: string;
  tps: string;
  s: Sess;
  detail: Detail;
  decisions: Record<string, Dec>;
};

// TurnRow is one item of the conversation. It is memoised on its own props, so a streamed token,
// which changes only the last item, re-renders that row and none of the others in view.
const TurnRow = memo(function TurnRow({ it, first, bar, took, tps, s, detail, decisions }: RowProps) {
  if (it.kind === "you" && s.bot && it.by && /^(wake$|routine:|session:)/.test(it.by))
    return (
      <Suspense fallback={null}>
        <ByItself by={it.by} text={it.text} />
      </Suspense>
    );
  if (it.kind === "you") {
    const a = splitAttached(it.text);
    return a.images.length ? (
      <>
        <div class="you">{a.text}</div>
        <Pics sid={s.id} images={a.images} />
      </>
    ) : (
      <div class="you">{it.text}</div>
    );
  }
  if (it.kind === "note")
    return (
      <p class="note-line t3" role="note">
        {it.text}
      </p>
    );
  if (it.kind === "shell")
    return (
      <Suspense fallback={null}>
        <ShellBlock x={it.x} />
      </Suspense>
    );
  const seq = it.seq;
  return (
    <div class="agent">
      <Av s={s} />
      <div class="body">
        {first && (
          <div class="who">
            {s.bot || agentName(s.agent)}{" "}
            <span class="mono">{(sessionModel(s.agent, s.model) || "default model") + cost(s)}</span>
          </div>
        )}
        {it.parts.map((p) =>
          p.kind === "text" ? (
            textPart(s.bot ? said(p.text) : p.text, s.id, s.dir)
          ) : p.kind === "tools" ? (
            <Tools tools={p.tools} detail={detail} sid={s.id} dir={s.dir} />
          ) : decisions[p.id] ? (
            <Decision d={decisions[p.id]} />
          ) : null,
        )}
        {bar && (
          <MsgBar
            id={s.id + "@" + it.at}
            text={turnText(it)}
            who={(s.bot || agentName(s.agent)) + " · " + (sessionModel(s.agent, s.model) || "default model")}
            took={took}
            tps={tps}
            at={it.at}
            onFork={seq ? () => void import("./fork").then((f) => f.fork(s.id, seq)) : undefined}
          />
        )}
      </div>
    </div>
  );
});

// Conversation is one session's turns: your messages on the right, the agent's text, tool calls
// (folded, open on click) and decisions inline, and a live "working" line while a turn runs.
export function Conversation({
  s,
  items,
  decisions,
  extra,
  detail = "expandable",
}: {
  s: Sess;
  items: Item[];
  decisions: Record<string, Dec>;
  extra?: ComponentChildren;
  detail?: Detail;
}) {
  const [since] = useState(Date.now);
  const synced = !!useLive().synced;
  const shown = useRef(0);
  useEffect(() => {
    const f = fallbacks(items, since);
    f.slice(shown.current).forEach((t) => void notify(t));
    shown.current = f.length;
  }, [items]);
  const box = useRef<HTMLDivElement>(null);
  const stick = useRef(true);
  useLayoutEffect(() => {
    const b = box.current;
    if (b && stick.current) b.scrollTop = b.scrollHeight;
  });
  // Content that grows without a render here (a question card or code block loading, a measured
  // row) keeps the bottom in view too.
  useEffect(() => {
    const b = box.current,
      c = b?.firstElementChild;
    if (!b || !c) return;
    const o = new ResizeObserver(() => {
      if (stick.current) b.scrollTop = b.scrollHeight;
    });
    o.observe(c);
    return () => o.disconnect();
  }, []);
  const onScroll = () => {
    stick.current = atBottom(box.current!);
  };
  // A long session renders the turns in view; each turn's measured height replaces the estimate,
  // and a reply that grows while it streams re-measures, so the bottom stays in place.
  const list = useRef<HTMLDivElement>(null);
  const rows = useRows({
    count: items.length,
    scroller: box,
    list,
    estimate: (i) => (items[i]?.kind === "agent" ? 96 : 48),
    gap: 24,
    end: true,
  });
  const first = items.findIndex((i) => i.kind === "agent");
  const paths = useMemo(() => sessionPaths(items), [items]);
  // known keeps its identity while the set of paths is unchanged, so a streamed token does not
  // re-render the rows in view for it.
  const pathKey = [...paths].sort().join("\n");
  const known = useMemo(() => (p: string) => knownPath(paths, p), [pathKey]);
  // row is one item's TurnRow; the footer's meta is read here, where the whole list is.
  const row = (it: Item, k: number) => {
    const bar = !(k === items.length - 1 && s.status === "working");
    const m =
      it.kind === "agent" && bar ? turnMeta(items, k, s.updated, s.status === "working") : { took: "", tps: "" };
    return (
      <TurnRow
        it={it}
        first={k === first}
        bar={bar}
        took={m.took}
        tps={m.tps}
        s={s}
        detail={detail}
        decisions={decisions}
      />
    );
  };
  return (
    <div
      class="scroll convo-scroll"
      ref={box}
      onScroll={onScroll}
      onMouseOver={(e) => {
        const h = codeAt(e);
        if (h && !h.c.dataset.jump) {
          h.c.dataset.jump = "1";
          h.c.title = "Open in Files";
          h.c.style.cursor = "pointer";
          h.c.style.textDecoration = "underline dotted";
        }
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
        <div class="conv">
          {!items.length &&
            (synced ? (
              <p class="t3">The session is ready. Send the first message below.</p>
            ) : (
              <Loading page={false} label="Reading the conversation" />
            ))}
          {rows.on ? (
            <div ref={list} style={`position:relative;height:${rows.size}px`}>
              {rows.items.map((r) => (
                <div
                  key={r.key}
                  data-index={r.index}
                  ref={rows.v.measureElement}
                  style={at(r, rows.v.options.scrollMargin)}
                >
                  {row(items[r.index], r.index)}
                </div>
              ))}
            </div>
          ) : (
            items.map(row)
          )}
          {extra}
          {s.status === "working" && (
            <div class="agent">
              <Av s={s} />
              <div class="body">
                <span class="thinking">
                  <Working
                    id={s.id}
                    start={[...items].reverse().find((x) => x.kind === "you")?.at ?? s.updated}
                    turn={running(items, true)}
                  />
                </span>
              </div>
            </div>
          )}
          {s.status === "failed" && s.detail && <Notice variant="danger">The turn failed: {s.detail}</Notice>}
        </div>
      </Known.Provider>
    </div>
  );
}
