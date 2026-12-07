import { Button } from "@zovaris/sephiro/button";
import { ContextMeter } from "@zovaris/sephiro/context-meter";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/context-meter.css";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import "@zovaris/sephiro/css/section-header.css";
import { href } from "../lib/router";
import { usd } from "../lib/stats";
import { agentName, type Changes, type PR, type Sess, type Store } from "../lib/store";
import { hit, kilo, pct, type Report } from "../lib/context";
import { St } from "./ui";
import { Timeline } from "./timeline";
import "./sessionside.css";
import { safeHref } from "../lib/href";

// Family is the open session's parent (↑) or the session it was forked from (⑂), its sub-sessions
// (└) and its forks (⑂); hidden when it has none.
function Family({ store, s }: { store: Store; s: Sess }) {
  const up = s.parent ? store.sessions[s.parent] : undefined;
  const from = s.fork_of ? store.sessions[s.fork_of] : undefined;
  const kids = Object.values(store.sessions).filter((x) => x.parent === s.id);
  const from2 = s.cut_from ? store.sessions[s.cut_from] : undefined;
  const to = s.cut_to ? store.sessions[s.cut_to] : undefined;
  const forks = Object.values(store.sessions).filter((x) => x.fork_of === s.id);
  if (!up && !from && !from2 && !to && !kids.length && !forks.length) return null;
  const row = (x: Sess, mark: string, what = "") => (
    <a class="row2" href={href({ name: "session", id: x.id })}>
      <div class="top2"><span class="t3 mono" aria-hidden="true">{mark}</span><span class="tt1">{x.title}</span><span class="sp" /><St s={x.status} /></div>
      <span class="t3 sm">{what}{agentName(x.agent)}</span>
    </a>
  );
  return (
    <section aria-label="Sessions">
      <SectionHeader title="Sessions" meta={[kids.length && `${kids.length} sub`, forks.length && `${forks.length} fork${forks.length > 1 ? "s" : ""}`].filter(Boolean).join(" · ") || undefined} />
      <div class="card">
        {up && row(up, "↑", "parent · ")}
        {from && row(from, "⑂", "forked from · ")}
        {from2 && row(from2, "↑", "continued from · ")}
        <div class="row2 here" aria-current="page"><div class="top2"><span class="t3 mono" aria-hidden="true">{up || from || from2 ? "└" : "▪"}</span><span class="tt1">{s.title}</span></div></div>
        {kids.map((k) => row(k, "└"))}
        {forks.map((k) => row(k, "⑂", "fork · "))}
        {to && row(to, "↓", "continued in · ")}
      </div>
    </section>
  );
}

// Context is one accent meter of the window, used of window with the share, cache and spend.
function Context({ store, s, report, onOpen }: { store: Store; s: Sess; report?: Report; onOpen: () => void }) {
  const c = store.ctx?.[s.id], w = report?.window ?? 0, used = c?.used ?? 0;
  const h = hit(store.cache?.[s.id]), cost = s.usage?.cost_usd;
  const share = used && w ? pct(used, w) : undefined;
  return (
    <section aria-label="Context">
      <SectionHeader title="Context" actions={<Button variant="quiet" size="sm" onClick={onOpen} title="/context">details</Button>} />
      <div class="card pad ctx">
        {w > 0 ? (
          <ContextMeter used={used} limit={w} label="Context used" format={(n) => (c?.est && n === used ? "~" : "") + kilo(n)} cost={cost ?? undefined} costLabel="spent" />
        ) : (
          <>
            <div class="top2"><span class="mono">{used ? (c?.est ? "~" : "") + kilo(used) + " tokens" : "—"}</span><span class="sp" /><b class="mono">{share != null ? share + "%" : ""}</b></div>
            <div class="top2 t3"><span>spent</span><span class="sp" /><span class="mono">{cost != null ? usd(cost) : "—"}</span></div>
          </>
        )}
        <div class="top2 t3"><span>cache</span><span class="sp" /><span class="mono">{h != null ? h + "%" : "—"}</span></div>
      </div>
    </section>
  );
}

const MARK: Record<string, string> = { ok: "✓", failing: "✗", pending: "…" };

function PRRow({ p }: { p: PR }) {
  const fail = p.checks === "failing";
  const under = [p.draft && "draft", fail && "failing"].filter(Boolean).join(" · ");
  return (
    <a class="row2" href={safeHref(p.url)} target="_blank" rel="noreferrer">
      <div class="top2"><span class="tt1"><span class="mono">#{p.number}</span> {p.title}</span><span class="sp" />
        {p.checks && <span class={"mono " + (fail ? "fail" : "t3")} aria-label={"checks " + p.checks}>{MARK[p.checks] ?? ""}</span>}
      </div>
      {under && <span class={"sm " + (fail ? "fail" : "t3")}>{under}</span>}
    </a>
  );
}

// ChangesBlock is the folder's branch and uncommitted lines, the branch's PR and up to three of
// your other open PRs; only failing checks take colour.
function ChangesBlock({ c }: { c: Changes }) {
  const mine = (c.mine ?? []).filter((p) => p.number !== c.pr?.number);
  return (
    <section aria-label="Branch">
      <SectionHeader title="Branch" meta={c.branch} />
      <div class="card">
        <div class="row2 t3">
          {c.files ? <span class="mono"><span class="add">+{c.added}</span> <span class="del">−{c.removed}</span> · {c.files} file{c.files === 1 ? "" : "s"}</span> : <span>no uncommitted changes</span>}
        </div>
        {c.pr && <PRRow p={c.pr} />}
        {!!mine.length && <div class="sub">your open PRs</div>}
        {mine.slice(0, 3).map((p) => <PRRow p={p} />)}
        {mine.length > 3 && <div class="row2 t3 sm">+{mine.length - 3} more</div>}
      </div>
    </section>
  );
}

// SessionSide is the open session's blocks at the top of the side panel: family, context, the run
// timeline, changes.
export function SessionSide({ store, s, report, onContext }: { store: Store; s: Sess; report?: Report; onContext: () => void }) {
  const c = store.changes?.[s.id];
  return (
    <>
      <Family store={store} s={s} />
      <Context store={store} s={s} report={report} onOpen={onContext} />
      <Timeline store={store} s={s} />
      {c && <ChangesBlock c={c} />}
    </>
  );
}
