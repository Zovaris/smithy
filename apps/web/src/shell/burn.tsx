// The forge at both sides of a chat: it burns in the colours of who is working, throws sparks at
// each step they take, and burns low when nobody is. It can be put out, or fill the screen.
import { lazy, Suspense } from "preact/compat";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { forge, type Heat, rgb } from "../kit/bg";
import { colorsOf, type Parts, pick } from "../kit/faces";
import { Btn, I, useFaces, Who } from "../kit/kit";
import { enter, still } from "../kit/move";
import { Stay } from "../kit/settle";
import { useFire } from "../lib/homebg";
import { calmKey, finished, toggleFull } from "../lib/calm";
import { sendMessage, type useLive } from "../lib/live";
import { fails } from "../lib/notify";
import { setPref } from "../lib/prefs";
import { open, place, type Sess, sessions, type Store } from "../lib/store";
import { doing } from "../lib/toolname";
import { Dots, useMode } from "./backdrop";
import "./burn.css";

const Ask = lazy(() => import("../features/chat/ask"));

type Live = ReturnType<typeof useLive>;
const EMBER = ["#FFB56B", "#F2762E", "#C2410C", "#FFD9A8"];
/** working is every session with a turn running, the one asked for first. */
export const working = (s: Store, first?: string) =>
  sessions(s)
    .filter((x) => x.status === "working" && !x.archived)
    .sort((a, b) => Number(b.id === first) - Number(a.id === first));
const tint = (s: Sess | undefined, faces: Record<string, Parts>) =>
  (s?.bot ? colorsOf(faces[s.bot] ?? pick(s.bot)) : EMBER)
    .map(rgb)
    .concat([[255, 226, 190]])
    .slice(0, 4);
// Every tool a working session ran is a blow of the hammer.
const blows = (st: Store, w: Sess[]) =>
  w.reduce((n, s) => {
    const last = st.convo[s.id]?.at(-1);
    return n + (st.convo[s.id]?.length ?? 0) + (last?.kind === "agent" ? last.parts.length : 0);
  }, 0);

// What a working session does now, else what it is about.
const now = (st: Store, s: Sess) =>
  /^queued:/.test(s.detail ?? "")
    ? "Waiting for a free place"
    : doing(st.convo[s.id]) || s.detail || (s.bot ? s.title : place(s));

// rest is how strong the fire is when nobody works.
function useHeat(st: Store, first?: Sess, rest = 0.45): Heat {
  const faces = useFaces();
  const w = working(st, first?.id);
  const h = useRef<Heat>({ left: tint(first, faces), right: tint(first, faces), level: 0, steps: 0 });
  Object.assign(h.current, {
    left: tint(w[0] ?? first, faces),
    right: tint(w[1] ?? w[0] ?? first, faces),
    level: first?.status === "working" ? 1 : Math.min(1, rest + (w.length ? 0.15 + w.length * 0.1 : 0)),
    steps: blows(st, w),
  });
  return h.current;
}

export function Burn({ s, w, show, live }: { s: Sess; w: number; show: boolean; live: Live }) {
  const on = useFire();
  const mode = useMode();
  const h = useHeat(live.store, s, live.conn === "reconnecting" ? 0.08 : undefined);
  h.covered = () => covered;
  const w0 = working(live.store).filter((x) => x.id !== s.id);
  return (
    <>
      <div class={`forge ${on ? "on" : ""}`}>{on && <Dots key={mode} make={(cv) => forge(cv, h, still())} />}</div>
      {w >= 1240 && show && (
        <div class="shop">
          {on &&
            w0.slice(0, 4).map((c) => (
              <a class="wk" key={c.id} href={"#/s/" + encodeURIComponent(c.id)}>
                <Who bot={c.bot} agent={c.agent} z={30} state="work" />
                <span class="tx">
                  <b class="cut">{c.bot || c.title}</b>
                  <span class="d cut">{now(live.store, c)}</span>
                </span>
              </a>
            ))}
          <div>
            <button
              type="button"
              class="ib"
              aria-pressed={on}
              aria-label={on ? "Put out the forge" : "Light the forge"}
              title={on ? "Put out the forge" : "Light the forge"}
              onClick={() => setPref("forge", on ? "off" : "on")}
            >
              <I n="flame" />
            </button>
            {on && (
              <button
                type="button"
                class="ib"
                aria-label="Full screen"
                title="Full screen"
                onClick={() => dispatchEvent(new CustomEvent("smithy:calm"))}
              >
                <I n="full" z={16} />
              </button>
            )}
          </div>
        </div>
      )}
    </>
  );
}

// The calm view covers the page, and burns its own fire.
let covered = false;

/** CalmView waits for smithy:calm, which the forge's button and /chill send from any page. */
export function CalmView({ live, w }: { live: Live; w: number }) {
  const [on, set] = useState(false);
  useEffect(() => {
    const open = () => set(true);
    addEventListener("smithy:calm", open);
    return () => removeEventListener("smithy:calm", open);
  }, []);
  // It covers the page, so the page takes no key meanwhile and gets the focus back after.
  useLayoutEffect(() => {
    if (!on) return;
    const from = document.activeElement as HTMLElement | null;
    const rest = [...(document.querySelector(".app")?.children ?? [])].filter((c) => !c.querySelector(".calm"));
    rest.forEach((c) => ((c as HTMLElement).inert = true));
    document.querySelector<HTMLElement>(".calm")?.focus({ preventScroll: true });
    return () => {
      rest.forEach((c) => ((c as HTMLElement).inert = false));
      from?.isConnected && from.focus({ preventScroll: true });
    };
  }, [on]);
  return (
    <Stay on={on} ms={260} out={[{ opacity: 1 }, { opacity: 0 }]}>
      <Calm live={live} w={w} close={() => set(false)} />
    </Stay>
  );
}

function Calm({ live, w, close }: { live: Live; w: number; close: () => void }) {
  const cold = live.conn === "reconnecting";
  const h = useHeat(live.store, undefined, cold ? 0.08 : 0.65);
  const mode = useMode();
  const l = working(live.store);
  const [later, setLater] = useState<string[]>([]);
  const all = open(live.store).filter((x) => !later.includes(x.id));
  const [n, setN] = useState(0);
  const [t, setT] = useState(() => new Date());
  const r = useRef<HTMLDivElement>(null);
  const ss = live.store.sessions;
  const was = useRef(ss);
  const [done, setDone] = useState<string[]>([]);
  useEffect(() => {
    const now = finished(was.current, ss).filter((id) => !ss[id].parent);
    was.current = ss;
    if (now.length) setDone((l) => [...now, ...l.filter((id) => !now.includes(id))].slice(0, 3));
  }, [ss]);
  const full = () => void toggleFull(document.documentElement, document);
  useEffect(() => {
    enter(r.current, 0, 0, 0, 500);
    const cover = setTimeout(() => (covered = true), 500);
    const i = setInterval(() => setT(new Date()), 1000);
    const k = (e: KeyboardEvent) => {
      const typing = !!(e.target as HTMLElement).closest?.("input, textarea");
      const a = calmKey(e, typing, !!document.fullscreenElement);
      if (a === "leave") close();
      else if (a === "full") full();
      else if (a === "reply") r.current?.querySelector<HTMLInputElement>(".calm-done input")?.focus();
      else return;
      e.preventDefault();
    };
    addEventListener("keydown", k);
    return () => {
      clearInterval(i);
      clearTimeout(cover);
      covered = false;
      removeEventListener("keydown", k);
      if (document.fullscreenElement) void document.exitFullscreen();
    };
  }, []);
  const d = all[n % (all.length || 1)];
  return (
    <div class="calm" ref={r} tabIndex={-1} role="dialog" aria-modal="true" aria-label="Calm view">
      <Dots key={mode} make={(cv) => forge(cv, h, still(), true)} />
      <button type="button" class="ib" aria-label="Close" onClick={close}>
        <I n="x" />
      </button>
      <button
        type="button"
        class="ib calm-full"
        aria-label="Fill the screen"
        title="Fill the screen (F)"
        onClick={full}
      >
        <I n="full" z={17} />
      </button>
      <time>{t.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hour12: false })}</time>
      <p>{cold ? "Not connected. Trying again" : l.length ? `${l.length} working` : "Nobody is working"}</p>
      <div class="crew">
        {l.slice(0, 8).map((c) => (
          <a key={c.id} href={"#/s/" + encodeURIComponent(c.id)} onClick={close}>
            <Who bot={c.bot} agent={c.agent} z={d ? (w <= 720 ? 44 : 64) : 92} state="work" />
            <b>{c.bot || c.title}</b>
            <span>{now(live.store, c)}</span>
          </a>
        ))}
      </div>
      {!!done.length && (
        <div class="calm-done">{done.map((id) => ss[id] && <Done key={id} s={ss[id]} close={close} />)}</div>
      )}
      {d && (
        <div class="calm-ask" onClick={(e) => (e.target as HTMLElement).closest("a, .facts button") && close()}>
          <Suspense fallback={null}>
            <Ask key={d.id} d={d} own later={() => setLater([...later, d.id])} />
          </Suspense>
          {all.length > 1 && (
            <div class="pager">
              <Btn s k="g" i="back" label="The one before" on={() => setN(n + all.length - 1)} />
              <span>
                {(n % all.length) + 1} of {all.length}
              </span>
              <Btn s k="g" i="fwd" label="The next one" on={() => setN(n + 1)} />
            </div>
          )}
        </div>
      )}
    </div>
  );
}

// Who finished while you were here, with room for the next thing to say to them.
function Done({ s, close }: { s: Sess; close: () => void }) {
  const [t, setT] = useState("");
  const name = s.bot || s.title;
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        if (!t.trim()) return;
        sendMessage(s.id, t.trim()).then(() => setT(""), fails("Could not send it"));
      }}
    >
      <Who bot={s.bot} agent={s.agent} z={30} />
      <a class="cut" href={"#/s/" + encodeURIComponent(s.id)} onClick={close}>
        {name}
        <span>{s.status === "failed" ? "failed" : "finished"}</span>
      </a>
      <input
        placeholder="Reply"
        aria-label={"Reply to " + name}
        value={t}
        onInput={(e) => setT(e.currentTarget.value)}
      />
      <Btn
        s
        i="up"
        label="Send"
        off={!t.trim()}
        on={(e) => (e.currentTarget as HTMLElement).closest("form")!.requestSubmit()}
      />
    </form>
  );
}
