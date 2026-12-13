// /chill: while turns run, a calm full-screen forge, dark in either theme: embers drifting on a
// flow field, a big quiet clock, the status line low left ("tempering · 1m 12s · 3.8k tok · 40
// tok/s · 2 running"), finished sessions as toasts top right (at most three, fading), and the ask
// panel low on the screen for what waits on you. ↑ opens a composer, Esc leaves. It pauses while
// the tab is hidden and holds one still frame under reduced motion. Its own chunk, loaded on first
// use, so the first load does not grow.
import { render } from "preact";
import { useEffect, useRef, useState } from "preact/hooks";
import AskPanel from "../../components/askpanel";
import { IconButton } from "@zovaris/sephiro/icon-button";
import { Kbd } from "@zovaris/sephiro/kbd";
import { Tooltip } from "@zovaris/sephiro/tooltip";
import { chillKey, finished, IDLE_MS, status, toastFade, toggleFull } from "../../lib/chill";
import { live, sendMessage, useLive } from "../../lib/live";
import { pickTurn } from "../../lib/loader";
import { liveRate } from "../../lib/turnmeta";
import { short } from "../../lib/shellbar";
import { ago, open as waiting, type Item, type Sess } from "../../lib/store";
import "@zovaris/sephiro/css/tooltip.css";
import "./chill.css";

const BG = "#0e1116",
  A = "#f2762e",
  B = "#c2410c",
  S2 = "#52525a";

type Ember = { x: number; y: number; m: number; l: number; r: number };
const ember = (w: number, h: number, init: boolean): Ember => {
  const m = 6000 + Math.random() * 7000;
  return {
    x: Math.random() * w,
    y: init ? Math.random() * h : h + 6,
    m,
    l: init ? Math.random() * m : m,
    r: 1 + Math.random() * 1.6,
  };
};

// draw paints one frame of the ember drift at time t (ms) after dt ms.
function draw(c: CanvasRenderingContext2D, ps: Ember[], w: number, h: number, t: number, dt: number, still: boolean) {
  c.globalAlpha = still ? 1 : 0.12;
  c.fillStyle = BG;
  c.fillRect(0, 0, w, h);
  for (const e of ps) {
    const a = (Math.sin(e.x * 0.003 + t * 0.00022) + Math.cos(e.y * 0.0045 - t * 0.00017)) * Math.PI;
    e.x += (Math.cos(a) * 0.3 * dt) / 16;
    e.y += ((Math.sin(a) * 0.3 - 0.25) * dt) / 16;
    e.l -= dt;
    const f = e.l / e.m;
    c.globalAlpha = Math.min(1, f * 2) * 0.85;
    c.fillStyle = f > 0.6 ? A : f > 0.3 ? B : S2;
    c.fillRect(e.x, e.y, e.r, e.r);
    if (e.l <= 0 || e.y < -6 || e.x < -6 || e.x > w + 6) Object.assign(e, ember(w, h, false));
  }
  c.globalAlpha = 1;
}

const lastText = (items: Item[] | undefined): string => {
  for (let i = (items?.length ?? 0) - 1; i >= 0; i--) {
    const it = items![i];
    if (it.kind === "agent") {
      const t = it.parts
        .filter((p) => p.kind === "text")
        .map((p) => (p as { text: string }).text)
        .join(" ")
        .trim();
      if (t) return t;
    }
  }
  return "";
};

type Card = { id: string; title: string; text: string; at: string };

function Chill({ sid, close }: { sid?: string; close: () => void }) {
  const l = useLive();
  const cv = useRef<HTMLCanvasElement>(null);
  const [now, setNow] = useState(Date.now());
  const [cards, setCards] = useState<Card[]>([]);
  const [compose, setCompose] = useState(false);
  const [skipped, setSkipped] = useState<Set<string>>(new Set());
  const [text, setText] = useState("");
  const prev = useRef<Record<string, Sess>>(l.store.sessions);
  const root = useRef<HTMLDivElement>(null);
  const [full, setFull] = useState(false);
  const [idle, setIdle] = useState(false);

  // In full screen the pointer hides after IDLE_MS at rest, like a screensaver.
  useEffect(() => {
    let t = 0;
    const fs = () => setFull(!!document.fullscreenElement);
    const move = () => {
      setIdle(false);
      clearTimeout(t);
      if (document.fullscreenElement) t = window.setTimeout(() => setIdle(true), IDLE_MS);
    };
    document.addEventListener("fullscreenchange", fs);
    document.addEventListener("fullscreenchange", move);
    addEventListener("pointermove", move);
    return () => {
      clearTimeout(t);
      document.removeEventListener("fullscreenchange", fs);
      document.removeEventListener("fullscreenchange", move);
      removeEventListener("pointermove", move);
      if (document.fullscreenElement) void document.exitFullscreen().catch(() => {});
    };
  }, []);

  useEffect(() => {
    const done = finished(prev.current, l.store.sessions);
    prev.current = l.store.sessions;
    if (done.length)
      setCards((c) =>
        [
          ...c,
          ...done.map((id) => ({
            id,
            title: l.store.sessions[id]?.title || id,
            text: lastText(l.store.convo[id]),
            at: new Date().toISOString(),
          })),
        ].slice(-3),
      );
  }, [l.store.sessions]);

  useEffect(() => {
    const el = cv.current!;
    const c = el.getContext("2d")!;
    const reduce = matchMedia("(prefers-reduced-motion: reduce)");
    let w = 1,
      h = 1,
      raf = 0,
      t = 0,
      last = 0;
    let ps: Ember[] = [];
    const size = () => {
      const d = Math.min(devicePixelRatio || 1, 2);
      w = innerWidth;
      h = innerHeight;
      el.width = Math.round(w * d);
      el.height = Math.round(h * d);
      c.setTransform(d, 0, 0, d, 0, 0);
      ps = Array.from({ length: 140 }, () => ember(w, h, true));
    };
    const loop = (n: number) => {
      const dt = Math.min(50, n - last);
      last = n;
      t += dt;
      draw(c, ps, w, h, t, dt, false);
      raf = requestAnimationFrame(loop);
    };
    const play = () => {
      if (raf || document.hidden || reduce.matches) return;
      last = performance.now();
      raf = requestAnimationFrame(loop);
    };
    const pause = () => {
      if (raf) cancelAnimationFrame(raf);
      raf = 0;
    };
    const restart = () => {
      pause();
      size();
      if (reduce.matches) draw(c, ps, w, h, 600, 0, true);
      else play();
    };
    const vis = () => (document.hidden ? pause() : play());
    restart();
    document.addEventListener("visibilitychange", vis);
    addEventListener("resize", restart);
    reduce.addEventListener("change", restart);
    const clock = setInterval(() => !document.hidden && setNow(Date.now()), 1000);
    return () => {
      pause();
      clearInterval(clock);
      document.removeEventListener("visibilitychange", vis);
      removeEventListener("resize", restart);
      reduce.removeEventListener("change", restart);
    };
  }, []);

  const asks = waiting(l.store)
    .filter((d) => !skipped.has(d.id))
    .sort((a, b) => Number(b.session === sid) - Number(a.session === sid));
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      const typing = !!(e.target as HTMLElement)?.closest?.(".chill input, .chill textarea");
      // With a question open, Esc skips it (the panel's key); in full screen the browser takes Esc
      // first, so a second one leaves.
      if (e.key === "Escape" && !compose && asks[0]) return;
      const k = chillKey(e, typing, !!document.fullscreenElement);
      if (e.key === "Escape" && compose) {
        e.preventDefault();
        setCompose(false);
      } else if (k === "leave") {
        e.preventDefault();
        close();
      } else if (k === "full") {
        e.preventDefault();
        void toggleFull(root.current, document);
      } else if (k === "reply" && sid && !asks[0]) {
        e.preventDefault();
        setCompose(true);
      }
    };
    addEventListener("keydown", key, true);
    return () => removeEventListener("keydown", key, true);
  }, [compose, sid, asks[0]?.id]);

  const running = Object.values(l.store.sessions).filter(
    (s) => !s.archived && (s.status === "working" || s.status === "needs_you"),
  ).length;
  const s = sid ? l.store.sessions[sid] : undefined;
  const turn = s ? [...(l.store.convo[s.id] ?? [])].reverse().find((i) => i.kind === "agent" && !i.end) : undefined;
  const verb = s ? pickTurn(s.id, turn?.at ?? s.updated).verb : "working";
  const line = status(
    {
      verb,
      start: turn?.at,
      out: turn && turn.kind === "agent" ? turn.out : undefined,
      tps: liveRate(turn, now),
      running,
    },
    now,
  );
  const typed = useRef<((t: string) => void) | null>(null);
  const send = (e: Event) => {
    e.preventDefault();
    if (!text.trim()) return;
    if (asks[0] && typed.current) typed.current(text.trim());
    else if (sid) sendMessage(sid, text.trim());
    else return;
    setText("");
    setCompose(false);
  };
  const clock = new Date(now).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hour12: false });
  const [verb0, ...rest] = line.split(" · ");
  return (
    <div ref={root} class={"chill" + (idle && full ? " idle" : "")} role="dialog" aria-label="chill">
      <canvas ref={cv} aria-hidden="true" />
      <div class="chill-clock" aria-hidden="true">
        {clock}
      </div>
      <div class="chill-toasts">
        {cards.map((c, i) => (
          <a class="chill-toast" href={"#/s/" + c.id} onClick={close} style={{ opacity: toastFade(i, cards.length) }}>
            <span class="tt">
              <span class="ck">✓</span>
              <span class="ti">{c.title}</span>
              <span class="ago">{short(ago(c.at, now))}</span>
            </span>
            {c.text && <span class="m">{c.text}</span>}
          </a>
        ))}
      </div>
      {asks[0] && (
        <div class="chill-ask">
          <AskPanel
            key={asks[0].id}
            d={asks[0]}
            here={sid}
            glass
            onSkip={() => setSkipped((s) => new Set(s).add(asks[0].id))}
            onOther={() => setCompose(true)}
            typed={(f) => (typed.current = f)}
          />
        </div>
      )}
      {compose && (
        <form class="chill-compose" onSubmit={send}>
          <textarea
            autoFocus
            aria-label="Reply"
            placeholder={asks[0] ? "Type another answer, enter sends" : "Reply to the session, enter sends"}
            value={text}
            onInput={(e) => setText((e.target as HTMLTextAreaElement).value)}
            onKeyDown={(e) => e.key === "Enter" && !e.shiftKey && send(e)}
          />
        </form>
      )}
      <div class="chill-status">
        <span class="vb">{verb0}</span>
        {rest.map((r) => " · " + r).join("")}
      </div>
      <div class="chill-keys">
        {sid && !asks[0] && (
          <span>
            <Kbd keys="↑" variant="ghost" /> reply
          </span>
        )}
        <span>
          <Kbd keys="F" variant="ghost" /> full screen
        </span>
        <button type="button" onClick={close}>
          <Kbd keys="Esc" variant="ghost" /> leave
        </button>
      </div>
      <Tooltip content="Full screen (F)" side="left">
        <IconButton
          className="chill-full"
          size="sm"
          label={full ? "Leave full screen" : "Full screen"}
          aria-keyshortcuts="F"
          onClick={() => void toggleFull(root.current, document)}
          icon={
            <svg
              viewBox="0 0 24 24"
              width="16"
              height="16"
              fill="none"
              stroke="currentColor"
              stroke-width="1.5"
              aria-hidden="true"
            >
              <path d={full ? "M9 3v6H3M15 3v6h6M9 21v-6H3M15 21v-6h6" : "M3 9V3h6M21 9V3h-6M3 15v6h6M21 15v6h-6"} />
            </svg>
          }
        />
      </Tooltip>
    </div>
  );
}

let host: HTMLElement | null = null;

// open shows /chill over the page; sid is the open session ↑ replies to.
export function open(sid?: string) {
  if (host) return;
  (document.activeElement as HTMLElement | null)?.blur?.();
  host = document.createElement("div");
  document.body.append(host);
  const close = () => {
    if (!host) return;
    render(null, host);
    host.remove();
    host = null;
  };
  render(<Chill sid={sid} close={close} />, host);
}

// running reports whether any session works now: /chill plays only then.
export const running = () =>
  Object.values(live().store.sessions).some((s) => !s.archived && (s.status === "working" || s.status === "needs_you"));
