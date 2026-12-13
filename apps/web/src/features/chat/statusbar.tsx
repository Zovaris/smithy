// What sits around a session's composer, loaded with the session view, not the first paint: the
// one-line notices above it (decisions from outside the session, the tend offer) and the context
// meter in its row. Plan limits are the status bar's.
import { lazy, Suspense } from "preact/compat";
import "./statusbar.css";
import "../../components/ledger.css";
import { kilo } from "../../lib/context";
import type { Sess, Store } from "../../lib/store";
import { usd } from "../../lib/stats";
import { strays } from "../../lib/strays";
import { Button } from "@zovaris/sephiro/button";
import "@zovaris/sephiro/css/button.css";

const TendOffer = lazy(() => import("../../components/services").then((m) => ({ default: m.TendOffer })));
const N = 12;

// Notices are the lines over the composer: open decisions no session asked (the command guard, a
// batch), which never sit in this transcript, and the one-time offer to let tend fix this PR.
export default function Notices({ store, s }: { store: Store; s: Sess }) {
  const n = strays(store.decisions).length;
  const pr = store.changes?.[s.id]?.pr?.number;
  return (
    <>
      {!!n && (
        <div class="note" role="status">
          <span class="t">
            {n} decision{n > 1 ? "s" : ""} wait{n > 1 ? "" : "s"} outside this session
          </span>
          <Button variant="secondary" size="sm" onClick={() => void (location.hash = "#/decisions")}>
            Review
          </Button>
        </div>
      )}
      {pr != null && (
        <Suspense fallback={null}>
          <TendOffer pr={pr} />
        </Suspense>
      )}
    </>
  );
}

// ContextPill is the context window as a dot meter and a share in the composer row; without a
// known window, the tokens used.
export function ContextPill({ store, s, window: w = 0 }: { store: Store; s: Sess; window?: number }) {
  const c = store.ctx?.[s.id],
    used = c?.used ?? 0,
    cost = s.usage?.cost_usd;
  if (!used) return null;
  const share = w ? Math.round((used * 100) / w) : undefined;
  const tone = share == null ? "" : share >= 90 ? " fail" : share >= 75 ? " need" : "";
  const tip = `${(c?.est ? "about " : "") + used.toLocaleString()}${w ? " of " + w.toLocaleString() : ""} tokens${cost != null ? ", " + usd(cost) : ""}`;
  return (
    <span class="ctx-pill" title={tip}>
      <span class="cl">context</span>
      {share != null && (
        <i
          class={"dm" + tone}
          style={`--n:${N};--k:${Math.max(1, Math.round((used / w) * N))}`}
          role="meter"
          aria-label="Context used"
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={share}
        />
      )}
      <span class="lg-mono">{share != null ? share + "%" : (c?.est ? "~" : "") + kilo(used)}</span>
    </span>
  );
}
