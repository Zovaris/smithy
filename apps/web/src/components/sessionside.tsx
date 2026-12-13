import { Button } from "@zovaris/sephiro/button";
import { ContextMeter } from "@zovaris/sephiro/context-meter";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/context-meter.css";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import "@zovaris/sephiro/css/section-header.css";
import { href } from "../lib/router";
import { usd } from "../lib/stats";
import { agentName, type Sess, type Store } from "../lib/store";
import { hit, kilo, pct, type Report } from "../lib/context";
import { agentRows, resultLine } from "../lib/agenttree";
import { St } from "./ui";
import "./sessionside.css";

function descendants(store: Store, id: string): Sess[] {
  const all = Object.values(store.sessions),
    keep = new Set([id]);
  for (let grew = true; grew;) {
    grew = false;
    for (const x of all)
      if (x.parent && keep.has(x.parent) && !keep.has(x.id)) {
        keep.add(x.id);
        grew = true;
      }
  }
  return all.filter((x) => x.id !== id && keep.has(x.id));
}

// Family is the open session's parent (↑) or the session it was forked from (⑂), its sub-sessions
// (└) and its forks (⑂); hidden when it has none.
function Family({ store, s }: { store: Store; s: Sess }) {
  const up = s.parent ? store.sessions[s.parent] : undefined;
  const from = s.fork_of ? store.sessions[s.fork_of] : undefined;
  const below = descendants(store, s.id),
    kids = below.filter((x) => x.parent === s.id);
  const tree = agentRows(
    below.map((x) => (x.parent === s.id ? { ...x, parent: undefined } : x)),
    new Set(),
  ).flatMap((r) => (r.kind === "agent" ? [r] : []));
  const from2 = s.cut_from ? store.sessions[s.cut_from] : undefined;
  const to = s.cut_to ? store.sessions[s.cut_to] : undefined;
  const forks = Object.values(store.sessions).filter((x) => x.fork_of === s.id);
  if (!up && !from && !from2 && !to && !kids.length && !forks.length) return null;
  const row = (x: Sess, mark: string, what = "", depth = 0) => {
    const res = x.parent && x.status !== "working" && x.status !== "needs_you" ? resultLine(store, x.id) : "";
    return (
      <a
        class="row2"
        style={depth ? { paddingLeft: 12 + depth * 14 + "px" } : undefined}
        href={href({ name: "session", id: x.id })}
      >
        <div class="top2">
          <span class="t3 mono" aria-hidden="true">
            {mark}
          </span>
          <span class="tt1">{x.title}</span>
          <span class="sp" />
          <St s={x.status} />
        </div>
        <span class="t3 sm">
          {what}
          {x.role ? x.role + " · " : ""}
          {agentName(x.agent)}
          {x.model ? " · " + x.model : ""}
        </span>
        {res && (
          <span class="t3 sm agent-res" title={res}>
            {res}
          </span>
        )}
      </a>
    );
  };
  return (
    <section aria-label="Sessions">
      <SectionHeader
        title="Sessions"
        meta={
          [
            below.length && `${kids.length === below.length ? kids.length : below.length} sub`,
            forks.length && `${forks.length} fork${forks.length > 1 ? "s" : ""}`,
          ]
            .filter(Boolean)
            .join(" · ") || undefined
        }
      />
      <div class="card">
        {up && row(up, "↑", "parent · ")}
        {from && row(from, "⑂", "forked from · ")}
        {from2 && row(from2, "↑", "continued from · ")}
        <div class="row2 here" aria-current="page">
          <div class="top2">
            <span class="t3 mono" aria-hidden="true">
              {up || from || from2 ? "└" : "▪"}
            </span>
            <span class="tt1">{s.title}</span>
          </div>
        </div>
        {tree.map((r) => row(store.sessions[r.s.id], "└", "", r.depth))}
        {forks.map((k) => row(k, "⑂", "fork · "))}
        {to && row(to, "↓", "continued in · ")}
      </div>
    </section>
  );
}

// Context is one accent meter of the window, used of window with the share, cache and spend.
function Context({ store, s, report, onOpen }: { store: Store; s: Sess; report?: Report; onOpen: () => void }) {
  const c = store.ctx?.[s.id],
    w = report?.window ?? 0,
    used = c?.used ?? 0;
  const h = hit(store.cache?.[s.id]),
    cost = s.usage?.cost_usd;
  const share = used && w ? pct(used, w) : undefined;
  return (
    <section aria-label="Context">
      <SectionHeader
        title="Context"
        actions={
          <Button variant="quiet" size="sm" onClick={onOpen} title="/context">
            details
          </Button>
        }
      />
      <div class="card pad ctx">
        {w > 0 ? (
          <ContextMeter
            used={used}
            limit={w}
            label="Context used"
            format={(n) => (c?.est && n === used ? "~" : "") + kilo(n)}
            cost={cost ?? undefined}
            costLabel="spent"
          />
        ) : (
          <>
            <div class="top2">
              <span class="mono">{used ? (c?.est ? "~" : "") + kilo(used) + " tokens" : "—"}</span>
              <span class="sp" />
              <b class="mono">{share != null ? share + "%" : ""}</b>
            </div>
            <div class="top2 t3">
              <span>spent</span>
              <span class="sp" />
              <span class="mono">{cost != null ? usd(cost) : "—"}</span>
            </div>
          </>
        )}
        <div class="top2 t3">
          <span>cache</span>
          <span class="sp" />
          <span class="mono">{h != null ? h + "%" : "—"}</span>
        </div>
      </div>
    </section>
  );
}

// SessionSide is the open session's family and context window, the Context tab's first blocks.
export function SessionSide({
  store,
  s,
  report,
  onContext,
}: {
  store: Store;
  s: Sess;
  report?: Report;
  onContext: () => void;
}) {
  return (
    <>
      <Family store={store} s={s} />
      <Context store={store} s={s} report={report} onOpen={onContext} />
    </>
  );
}
