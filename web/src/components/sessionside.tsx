import { href } from "../lib/router";
import { usd } from "../lib/stats";
import { agentName, type Changes, type PR, type Sess, type Store } from "../lib/store";
import { hit, kilo, pct, type Report } from "../lib/context";
import { St } from "./ui";
import "./sessionside.css";

// Family is the open session's parent (↑) and sub-sessions (└); hidden when it has neither.
function Family({ store, s }: { store: Store; s: Sess }) {
  const up = s.parent ? store.sessions[s.parent] : undefined;
  const kids = Object.values(store.sessions).filter((x) => x.parent === s.id);
  if (!up && !kids.length) return null;
  const row = (x: Sess, mark: string) => (
    <a class="row2" href={href({ name: "session", id: x.id })}>
      <div class="top2"><span class="t3 mono" aria-hidden="true">{mark}</span><span class="tt1">{x.title}</span><span class="sp" /><St s={x.status} /></div>
      <span class="t3 sm">{mark === "↑" ? "parent · " : ""}{agentName(x.agent)}</span>
    </a>
  );
  return (
    <section aria-label="Sessions">
      <h2>Sessions<span class="sp" /><span class="mono t3">{kids.length} sub</span></h2>
      <div class="card">
        {up && row(up, "↑")}
        <div class="row2 here" aria-current="page"><div class="top2"><span class="t3 mono" aria-hidden="true">{up ? "└" : "▪"}</span><span class="tt1">{s.title}</span></div></div>
        {kids.map((k) => row(k, "└"))}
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
      <h2>Context<span class="sp" /><button class="lnk mono" onClick={onOpen} title="/context">details</button></h2>
      <div class="card pad ctx">
        {w > 0 && (
          <div class="meter" role="meter" aria-label="Context used" aria-valuemin={0} aria-valuemax={w} aria-valuenow={used}>
            <span style={{ width: used ? `max(4px, ${Math.min(100, (used * 100) / w)}%)` : 0 }} />
          </div>
        )}
        <div class="top2"><span class="mono">{used ? (c?.est ? "~" : "") + kilo(used) : "—"}{w ? " of " + kilo(w) : ""}</span><span class="sp" /><b class="mono">{share != null ? share + "%" : ""}</b></div>
        <div class="top2 t3"><span>cache</span><span class="sp" /><span class="mono">{h != null ? h + "%" : "—"}</span></div>
        <div class="top2 t3"><span>spent</span><span class="sp" /><span class="mono">{cost != null ? usd(cost) : "—"}</span></div>
      </div>
    </section>
  );
}

const MARK: Record<string, string> = { ok: "✓", failing: "✗", pending: "…" };

function PRRow({ p }: { p: PR }) {
  const fail = p.checks === "failing";
  const under = [p.draft && "draft", fail && "failing"].filter(Boolean).join(" · ");
  return (
    <a class="row2" href={p.url} target="_blank" rel="noreferrer">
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
    <section aria-label="Changes">
      <h2>Changes<span class="sp" /><span class="mono t3">{c.branch}</span></h2>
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

// SessionSide is the open session's blocks at the top of the side panel: family, context, changes.
export function SessionSide({ store, s, report, onContext }: { store: Store; s: Sess; report?: Report; onContext: () => void }) {
  const c = store.changes?.[s.id];
  return (
    <>
      <Family store={store} s={s} />
      <Context store={store} s={s} report={report} onOpen={onContext} />
      {c && <ChangesBlock c={c} />}
    </>
  );
}
