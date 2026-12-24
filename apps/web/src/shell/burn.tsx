// The forge at both sides of a chat: it burns in the colours of who is working, throws sparks at
// each step they take, and dies down to embers when nobody is. It can be put out, or fill the screen.
import { useEffect, useRef, useState } from "preact/hooks";
import { forge, type Heat, rgb } from "../kit/bg";
import { DecisionRow } from "../kit/decision";
import { colorsOf, type Parts, pick } from "../kit/faces";
import { Btn, I, useFaces, Who } from "../kit/kit";
import { enter, still } from "../kit/move";
import { Stay } from "../kit/settle";
import { useFire } from "../lib/homebg";
import type { useLive } from "../lib/live";
import { setPref } from "../lib/prefs";
import { open, place, type Sess, sessions, type Store } from "../lib/store";
import { Dots, useMode } from "./backdrop";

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

function useHeat(st: Store, first?: Sess): Heat {
  const faces = useFaces();
  const w = working(st, first?.id);
  const h = useRef<Heat>({ left: tint(first, faces), right: tint(first, faces), level: 0, steps: 0 });
  Object.assign(h.current, {
    left: tint(w[0] ?? first, faces),
    right: tint(w[1] ?? w[0] ?? first, faces),
    level: first?.status === "working" ? 1 : w.length ? 0.55 : 0.08,
    steps: blows(st, w),
  });
  return h.current;
}

export function Burn({ s, w, show, live }: { s: Sess; w: number; show: boolean; live: Live }) {
  const on = useFire();
  const mode = useMode();
  const h = useHeat(live.store, s);
  const [calm, setCalm] = useState(false);
  useEffect(() => {
    const open = () => setCalm(true);
    addEventListener("smithy:calm", open);
    return () => removeEventListener("smithy:calm", open);
  }, []);
  const w0 = working(live.store).filter((x) => x.id !== s.id);
  return (
    <>
      <div class={`forge ${on ? "on" : ""}`}>{on && <Dots key={mode + w} make={(cv) => forge(cv, h, still())} />}</div>
      {w >= 1240 && show && (
        <div class="shop">
          {on &&
            w0.slice(0, 4).map((c) => (
              <a class="wk" key={c.id} href={"#/s/" + encodeURIComponent(c.id)}>
                <Who bot={c.bot} agent={c.agent} z={30} state="work" />
                <span class="tx">
                  <b class="cut">{c.bot || c.title}</b>
                  <span class="d cut">{c.bot ? c.title : place(c)}</span>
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
                onClick={() => setCalm(true)}
              >
                <I n="full" z={16} />
              </button>
            )}
          </div>
        </div>
      )}
      <Stay on={calm} ms={260} out={[{ opacity: 1 }, { opacity: 0 }]}>
        <Calm live={live} w={w} close={() => setCalm(false)} />
      </Stay>
    </>
  );
}

function Calm({ live, w, close }: { live: Live; w: number; close: () => void }) {
  const h = useHeat(live.store);
  const mode = useMode();
  const l = working(live.store);
  const all = open(live.store);
  const [n, setN] = useState(0);
  const [t, setT] = useState(() => new Date());
  const r = useRef<HTMLDivElement>(null);
  useEffect(() => {
    enter(r.current, 0, 0, 0, 500);
    r.current?.querySelector<HTMLElement>("button")?.focus({ preventScroll: true });
    const i = setInterval(() => setT(new Date()), 1000);
    const k = (e: KeyboardEvent) => e.key === "Escape" && close();
    addEventListener("keydown", k);
    return () => (clearInterval(i), removeEventListener("keydown", k));
  }, []);
  const d = all[n % (all.length || 1)];
  return (
    <div class="calm" ref={r} role="dialog" aria-modal="true" aria-label="Calm view">
      <Dots key={mode + w} make={(cv) => forge(cv, h, still(), true)} />
      <button type="button" class="ib" aria-label="Close" onClick={close}>
        <I n="x" />
      </button>
      <time>{t.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hour12: false })}</time>
      <p>{l.length ? `${l.length} working` : "Nobody is working"}</p>
      <div class="crew">
        {l.slice(0, 8).map((c) => (
          <a key={c.id} href={"#/s/" + encodeURIComponent(c.id)} onClick={close}>
            <Who bot={c.bot} agent={c.agent} z={92} state="work" />
            <b>{c.bot || c.title}</b>
            <span>{c.bot ? c.title : place(c)}</span>
          </a>
        ))}
      </div>
      {d && (
        <div onClick={(e) => (e.target as HTMLElement).closest("a") && close()}>
          <DecisionRow key={d.id} d={d} sessions={live.store.sessions} />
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
