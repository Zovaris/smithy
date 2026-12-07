// The usage bar above the composer (statusline.ts lays out its parts); loaded with the session view,
// not the first paint, and absent when the daemon has no number for any part.
import { useEffect, useState } from "preact/hooks";
import { Meter } from "@zovaris/sephiro/meter";
import "@zovaris/sephiro/css/meter.css";
import "./statusbar.css";
import { hit } from "../../lib/context";
import type { Sess, Store } from "../../lib/store";
import { parts } from "./statusline";
import { sessionRate } from "../../lib/turnmeta";

export default function StatusBar({ store, s, window }: { store: Store; s: Sess; window?: number }) {
  const [now, setNow] = useState(() => Date.now() / 1000);
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now() / 1000), 30000);
    return () => clearInterval(t);
  }, []);
  const ps = parts({ used: store.ctx?.[s.id]?.used, window, working: s.status === "working", active: s.active, hit: hit(store.cache?.[s.id]), limits: store.limits?.[s.id], tps: sessionRate(store.convo[s.id], s.updated, s.status === "working") }, now);
  if (!ps.length) return null;
  return (
    <div class="usage-bar" role="group" aria-label="Session usage">
      {ps.map((p) => (
        <span class="ub" title={p.title}>
          <span class="t3">{p.label}</span>
          {p.value != null && <Meter size="sm" value={p.value} label={p.label} tone={p.tone} className="ub-m" />}
          <span class="mono">{p.text}</span>
          {p.pace && p.pace !== "on pace" && <span class={"t3 ub-p " + p.pace}>{p.pace}</span>}
        </span>
      ))}
    </div>
  );
}
