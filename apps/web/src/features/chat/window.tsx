// What fills the context window: a bar by what takes the room, and what to do when it is filling up.
import { useEffect, useState } from "preact/hooks";
import { Btn, I, Pop } from "../../kit/kit";
import { kilo, pct, type Report } from "../../lib/context";
import { rows } from "../../lib/ctxparts";
import { getJSON, postJSON } from "../../lib/client";
import { notifyError } from "../../lib/notify";
import { usd } from "../../lib/stats";
import type { Sess, Store } from "../../lib/store";

/** useReport is what the machine says fills s's window; null when it does not say. */
export function useReport(s: Sess | undefined, used: number | undefined): Report | null | undefined {
  const [r, setR] = useState<{ id: string; r: Report | null }>();
  const id = s?.id ?? "";
  useEffect(() => {
    if (!id) return;
    let old = false;
    const put = (r: Report | null) => old || setR({ id, r });
    getJSON<Report>(`/v1/sessions/${encodeURIComponent(id)}/context`).then(put, () => put(null));
    return () => void (old = true);
  }, [id, s?.model, used]);
  return r?.id === id ? r.r : undefined;
}

/** compact sums up the start of the chat to free space. */
export const compact = (id: string) =>
  postJSON(`/v1/sessions/${encodeURIComponent(id)}/compact`, {}).then(
    () => {},
    (e) => void notifyError("Could not sum it up", e),
  );

const TONES = ["w1", "w2", "w3", "w4", "w5", "w6"];
/** use is how much of the window is in use, and its share when the window is known. */
export function use(store: Store, s: Sess, r?: Report | null) {
  const c = store.ctx?.[s.id];
  const used = c?.used ?? r?.used ?? 0;
  const est = c ? !!c.est : !!r?.estimated;
  return { used, est, share: r?.window && used ? Math.min(100, pct(used, r.window)) : undefined };
}

export function Window({ store, s, r }: { store: Store; s: Sess; r?: Report | null }) {
  const { used, est, share } = use(store, s, r);
  const w = r?.window ?? 0;
  const list = r ? rows(r, used, w, est) : [];
  const free = list.find((x) => x.kind === "free");
  const parts = list.filter((x) => x !== free);
  const about = est || r?.estimated ? "about " : "";
  if (!used) return <p class="nil">It shows here after the first answer.</p>;
  return (
    <div class="winx">
      {!!w && (
        <div role="img" aria-label={parts.map((p) => `${p.name} ${p.pct}`).join(", ") || `${share}% in use`}>
          {parts.length ? (
            parts.map((p, i) => (
              <i class={p.kind ? "" : TONES[i % 6]} style={{ flexGrow: p.tokens }} title={`${p.name} ${p.pct}`} />
            ))
          ) : (
            <i class="w1" style={{ flexGrow: used }} />
          )}
          <i style={{ flexGrow: free?.tokens ?? Math.max(0, w - used) }} title="Free" />
        </div>
      )}
      {parts.map((p, i) => (
        <span>
          <i class={`dotc ${p.kind ? "win-r" : TONES[i % 6]}`} />
          {p.kind ? "Kept to sum up" : p.name}
          <b>{kilo(p.tokens)}</b>
        </span>
      ))}
      <span class="t3">
        {about}
        {kilo(used)}
        {w ? ` of ${kilo(w)}` : ""} tokens
        {share != null && <b>{share}%</b>}
      </span>
      {r?.limit_from && w > 0 && (
        <span class="t3">
          Limited to {kilo(w)} by your settings, for{" "}
          {r.limit_from === "global" ? "every model" : `this ${r.limit_from}`}
        </span>
      )}
      {!s.archived && (
        <Btn s i="archive" load={!!store.compacting?.[s.id]} off={s.status === "working"} on={() => compact(s.id)}>
          {store.compacting?.[s.id] ? "Summing up" : "Sum up now"}
        </Btn>
      )}
    </div>
  );
}

const Ring = ({ v, z = 16 }: { v: number; z?: number }) => (
  <svg
    class={`ring ${v >= 90 ? "bad" : v >= 75 ? "warn" : ""}`}
    viewBox="0 0 20 20"
    width={z}
    height={z}
    aria-hidden="true"
  >
    <circle cx="10" cy="10" r="8" />
    <circle cx="10" cy="10" r="8" pathLength="100" stroke-dasharray={`${v} 100`} transform="rotate(-90 10 10)" />
  </svg>
);

/** ContextChip is how full the window is, by send; without a known size, the tokens in use. */
export function ContextChip({
  store,
  s,
  r,
  open,
  setOpen,
}: {
  store: Store;
  s: Sess;
  r?: Report | null;
  open: boolean;
  setOpen: (o: boolean) => void;
}) {
  const { used, est, share } = use(store, s, r);
  if (!used) return null;
  const text = share != null ? share + "%" : (est ? "~" : "") + kilo(used);
  const cost = s.usage?.cost_usd;
  return (
    <span class="an">
      <button
        type="button"
        class="ch ctx"
        aria-label={`Context, ${text}`}
        title={cost != null ? `Context. This session has spent ${usd(cost)}` : "Context"}
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        {share != null ? <Ring v={share} /> : <I n="gauge" z={15} />}
        {text}
      </button>
      <Pop open={open} close={() => setOpen(false)} at="end" w={310} cls="up">
        <h3>What fills the window</h3>
        <Window store={store} s={s} r={r} />
      </Pop>
    </span>
  );
}
