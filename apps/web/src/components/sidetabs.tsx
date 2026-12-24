import { useEffect, useMemo, useState } from "preact/hooks";
import { usd } from "../lib/stats";
import { parse, type Comment } from "../lib/diff";
import { dur, run } from "../lib/timeline";
import { cacheRow, kilo, type Report } from "../lib/context";
import type { Dec, Diff, PR, Sess, Store } from "../lib/store";
import { safeHref } from "../lib/href";
import { speed } from "../lib/turnmeta";
import { useBotsNow } from "../lib/bots";
import BotAbout from "./botabout";
import { Changes, Decisions } from "./rail";
import { SessionSide } from "./sessionside";
import { Timeline } from "./timeline";
import AgentsPanel from "./panel";
import "./ledger.css";
import "./sidetabs.css";

export type Tab = "bot" | "changes" | "timeline" | "context";

const CHECK: Record<string, [string, string]> = {
  failing: ["fail", "failed"],
  pending: ["run", "running"],
  ok: ["done", "passed"],
};

// checkWord is a PR's checks as the mark class and the word beside it.
export const checkWord = (p: PR) => CHECK[p.checks ?? ""];

function PRRow({ p }: { p: PR }) {
  const w = checkWord(p);
  return (
    <a class="lg-r" href={safeHref(p.url)} target="_blank" rel="noreferrer" title={p.title}>
      <i class={"mk " + (w?.[0] ?? "idle")} />
      <span class="t">{p.title}</span>
      {p.draft && <span class="c">draft</span>}
      {w && <span class={"lg-w " + w[0]}>{w[1]}</span>}
    </a>
  );
}

// Session is the open session's numbers as key and value rows: context, cache, spend and work.
function Session({ store, s, report }: { store: Store; s: Sess; report?: Report }) {
  const c = store.ctx?.[s.id],
    w = report?.window ?? 0,
    used = c?.used ?? 0,
    cost = s.usage?.cost_usd;
  const r = run(store, s);
  const cache = store.cache?.[s.id],
    [now, setNow] = useState(Date.now());
  const at = cache?.cache_expires_at ? Date.parse(cache.cache_expires_at) : 0;
  useEffect(() => {
    setNow(Date.now());
    if (!at || at <= Date.now()) return;
    const t = setInterval(() => {
      const n = Date.now();
      setNow(n);
      if (n >= at) clearInterval(t);
    }, 1000);
    return () => clearInterval(t);
  }, [at]);
  const hitRow = cacheRow(cache, now);
  const sp = speed(store.convo[s.id], s.updated, s.status === "working");
  return (
    <section aria-label="Session">
      <h3 class="lg-h">Session</h3>
      <div class="lg-r">
        <span class="t lg-dim">Context</span>
        {w > 0 && (
          <i
            class="dm"
            style={`--n:16;--k:${Math.max(used ? 1 : 0, Math.round((used / w) * 16))}`}
            role="meter"
            aria-label="Context used"
            aria-valuemin={0}
            aria-valuemax={w}
            aria-valuenow={used}
          />
        )}
        <span class="c lg-mono">
          {used ? (c?.est ? "~" : "") + kilo(used) + (w ? " of " + kilo(w) : " tokens") : "—"}
        </span>
      </div>
      {hitRow && (
        <div class="lg-r">
          <span class="t lg-dim">Cache</span>
          <span class="c lg-mono">{hitRow}</span>
        </div>
      )}
      <div class="lg-r">
        <span class="t lg-dim">Spent</span>
        <span class="c lg-mono">{cost != null ? usd(cost) : "—"}</span>
      </div>
      {sp && (
        <div class="lg-r">
          <span class="t lg-dim">Speed</span>
          <span class="c lg-mono">{sp}</span>
        </div>
      )}
      {!!r.count && (
        <div class="lg-r">
          <span class="t lg-dim">Worked</span>
          <span class="c lg-mono">
            {r.count} step{r.count === 1 ? "" : "s"} · {dur(r.end - r.start)}
          </span>
        </div>
      )}
    </section>
  );
}

// PullRequest is the branch's PR with its checks, then up to three of your other open PRs.
function PullRequest({ store, s }: { store: Store; s: Sess }) {
  const c = store.changes?.[s.id];
  if (!c?.pr && !c?.mine?.length) return null;
  const mine = (c.mine ?? []).filter((p) => p.number !== c.pr?.number);
  return (
    <section aria-label="Pull request">
      {c.pr && (
        <h3 class="lg-h">
          Pull request
          <span class="sp" />
          <a class="lg-mono" href={safeHref(c.pr.url)} target="_blank" rel="noreferrer">
            #{c.pr.number}
          </a>
        </h3>
      )}
      {c.pr && <PRRow p={c.pr} />}
      {!!mine.length && (
        <h3 class="lg-h">
          Your open PRs
          <span class="sp" />
          <span class="n">{mine.length}</span>
        </h3>
      )}
      {mine.slice(0, 3).map((p) => (
        <PRRow p={p} />
      ))}
    </section>
  );
}

type Props = {
  store: Store;
  s: Sess;
  report?: Report;
  diff?: Diff;
  comments: Comment[];
  host: string;
  onComment: (c: Comment) => void;
  onDrop: (c: Comment) => void;
  onContext: () => void;
  decisions: Dec[];
};

// SideTabs is the side panel of a session in three tabs, after the bot's own in a conversation with one: Changes
// (files, PR, the session's numbers), Timeline (the run and its decisions) and Context (the window, family, links, agents and Tend).
export default function SideTabs({
  store,
  s,
  report,
  diff,
  comments,
  host,
  onComment,
  onDrop,
  onContext,
  decisions,
}: Props) {
  const [pick, setPick] = useState<Tab | "">("");
  const bot = useBotsNow().find((b) => b.name === s.bot);
  const tab = pick && (pick !== "bot" || bot) ? pick : bot ? "bot" : "changes";
  const files = useMemo(() => parse(diff?.patch ?? "").length, [diff?.patch]);
  const steps = run(store, s).count;
  const tabs: [Tab, string, number][] = [
    ...(bot ? [["bot", bot.name, 0] as [Tab, string, number]] : []),
    ["changes", "Changes", files],
    ["timeline", "Timeline", steps],
    ["context", "Context", 0],
  ];
  return (
    <>
      <div class="stabs" role="tablist" aria-label="Side panel">
        {tabs.map(([id, name, n]) => (
          <button
            type="button"
            role="tab"
            id={"stab-" + id}
            aria-selected={tab === id}
            aria-controls="stab-body"
            onClick={() => setPick(id)}
          >
            {name}
            {!!n && <span class="n">{n}</span>}
          </button>
        ))}
      </div>
      <div class="stab-body" id="stab-body" role="tabpanel" aria-labelledby={"stab-" + tab}>
        {tab === "bot" && bot && <BotAbout b={bot} cur={s.id} key={bot.name} />}
        {tab === "changes" && (
          <>
            <Changes diff={diff} comments={comments} onComment={onComment} onDrop={onDrop} />
            <PullRequest store={store} s={s} />
            <Session store={store} s={s} report={report} />
          </>
        )}
        {tab === "timeline" && (
          <>
            <Timeline store={store} s={s} />
            {!steps && <p class="hint">No steps yet. Tool calls show here as the agent runs them.</p>}
            <Decisions list={decisions} cur={s.id} sessions={store.sessions} />
          </>
        )}
        {tab === "context" && (
          <>
            <SessionSide store={store} s={s} report={report} onContext={onContext} />
            <AgentsPanel store={store} project={s.dir} cur={s.id} host={host} />
          </>
        )}
      </div>
    </>
  );
}
