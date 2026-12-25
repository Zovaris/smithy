// Stats is what was done: the views `smithy stats` has (Overview, Agents, Incoming, Decisions, Done,
// Activity, Worktrees, Plans, System, History), read from GET /v1/stats every few seconds, and the
// totals of your own sessions. What it counts, it counts over the period chosen at the top.
import { lazy, Suspense } from "preact/compat";
import { useEffect, useRef, useState } from "preact/hooks";
import { Badge, Box, Btn, Dialog, Page, Row, Search, Seg } from "../kit/kit";
import { Columns, Shares } from "../components/charts";
import { Loading } from "../components/loading";
import { ProjScope, useScope } from "../components/projscope";
import { Read } from "../components/read";
import type { Slot, StatsReport, StatsRow, StatsView } from "../lib/api.gen";
import { change, loadForge, sections, usedCols } from "../lib/forge";
import { openExternal, safeHref } from "../lib/href";
import { sentence, share } from "../lib/ledger";
import { moment } from "../lib/automations";
import { useLive } from "../lib/live";
import { asPeriod, before, from, mark, pairs, type Period, period, PERIODS, setPeriod, total } from "../lib/period";
import { href } from "../lib/router";
import { current } from "../lib/scope";
import { count, speeds, usd } from "../lib/stats";
import { open as waiting } from "../lib/store";
import { overview, wallUnit } from "../lib/overview";
import { useWide } from "../lib/wide";
import { Failed } from "./failed";
import "./stats.css";

const Lifetime = lazy(() => import("../features/lifetime/lifetime"));

const EVERY = 5000;
const TOTALS = "Totals";
const FAST = 24; // how many sessions the chart of tokens a second has room for
const session = (id: string) => href({ name: "session", id });

export default function Stats() {
  const [all, setAll] = useScope();
  const [per, setPer] = useState(period);
  const [rep, setRep] = useState<StatsReport | null>(null);
  const [err, setErr] = useState("");
  const [tab, setTab] = useState("Overview");
  const [open, setOpen] = useState<StatsRow | null>(null);
  const [busy, setBusy] = useState(false);
  // An answer that comes after the choice changed is about the old one.
  const want = useRef("");
  const load = () => {
    const k = (want.current = per + all);
    return loadForge(all, per).then(
      (r) => k === want.current && (setRep(r), setErr("")),
      (e) => k === want.current && setErr(String(e?.message ?? e)),
    );
  };
  useEffect(() => {
    void load();
    const t = setInterval(load, EVERY);
    return () => clearInterval(t);
  }, [all, per]);
  const view = rep?.views.find((v) => v.name === tab);
  const tabs = [...(rep?.views.map((v) => v.name) ?? ["Overview"]), TOTALS];
  const goto = (name: string) => tabs.includes(name) && setTab(name);
  return (
    <Page
      t="Stats"
      tools={
        <>
          <ProjScope all={all} set={setAll} />
          {/* An older daemon does not count by period. */}
          {(!rep || rep.period) && (
            <Seg
              v={PERIODS[per]}
              of={Object.values(PERIODS)}
              set={(v) => {
                const p = (Object.keys(PERIODS) as Period[]).find((k) => PERIODS[k] === v)!;
                setPeriod(p);
                setPer(p);
              }}
            />
          )}
          <span class="stats-again">
            <Btn
              k="g"
              i="turn"
              label="Reload"
              load={busy}
              on={() => {
                setBusy(true);
                void load().finally(() => setBusy(false));
              }}
            />
          </span>
        </>
      }
    >
      <div class="scrollx stats-tabs">
        <Seg v={tab} of={tabs} set={setTab} />
      </div>
      {err &&
        (rep ? (
          <p class="stats-err" role="alert">
            Could not read the stats again: {err}
          </p>
        ) : (
          <Failed what="the stats" err={err} again={() => void load()} />
        ))}
      <div class="swap" key={tab}>
        {tab === TOTALS && rep ? (
          <Totals rep={rep} all={all} />
        ) : !rep ? (
          !err && <Loading page={false} label="Reading the stats" />
        ) : !view ? (
          <p class="stats-nil">The daemon sent no stats views.</p>
        ) : (
          <>
            <p class="stats-sub">
              {view.meaning}
              {rep.note && <b>{rep.note}</b>}
            </p>
            {view.name === "Overview" ? (
              <Overview rep={rep} view={view} goto={goto} />
            ) : (
              <View view={view} onOpen={setOpen} />
            )}
          </>
        )}
      </div>
      {open && (
        <Dialog
          open
          close={() => setOpen(null)}
          t={open.cells.slice(0, 2).filter(Boolean).join(", ")}
          w={560}
          foot={
            <>
              <Btn k="g" on={() => setOpen(null)}>
                Close
              </Btn>
              {open.url && (
                <Btn k="p" i="out" on={() => openExternal(open.url)}>
                  Open link
                </Btn>
              )}
            </>
          }
        >
          <dl class="stats-detail">
            {(open.detail ?? [])
              .filter((d) => d[1] !== "-")
              .map(([k, v]) => (
                <div>
                  <dt>{sentence(String(k))}</dt>
                  <dd>{k === "time" ? moment(String(v)) : String(v)}</dd>
                </div>
              ))}
          </dl>
        </Dialog>
      )}
    </Page>
  );
}

const last = (p: Period) => "last " + PERIODS[p];
const inLast = (p: Period) => "in the " + last(p);

// Wall is a square per worker started, a column per stretch of the period: 15 minutes of a day, 2 hours
// of a week, 8 of a month. A phone has room for half the columns, so each holds two.
function Wall({ rep, o }: { rep: StatsReport; o: ReturnType<typeof overview> }) {
  const [at, setAt] = useState(-1);
  const wide = useWide();
  const p = asPeriod(rep.period);
  const l: Slot[] = wide ? rep.launched : pairs(rep.launched);
  if (!l.length) return null; // an older daemon
  const unit = wallUnit(l.map((s) => s.n));
  const chosen = l[at];
  const said = chosen ? `${chosen.n || "None"} from ${from(chosen.at, p)}` : "";
  const n = total(l);
  return (
    <Box
      t="Workers started"
      r={
        <span class="t3">
          {said ||
            [`${n} ${inLast(p)}`, o.launched?.prev && change(n, Number(o.launched.prev), before(p))]
              .filter(Boolean)
              .join(", ")}
        </span>
      }
      pad
    >
      <Read n={l.length} at={at} set={setAt} text={said} label={"Workers started " + inLast(p)} cls="stats-wall">
        <div class="wall" aria-hidden="true" style={{ gridTemplateColumns: `repeat(${l.length}, 1fr)` }}>
          {l.map((s, i) => (
            <span
              class={i === at ? "on" : ""}
              onPointerEnter={(e) => e.pointerType === "mouse" && setAt(i)}
              onClick={() => setAt(i)}
            >
              {Array.from({ length: 9 }, (_, y) => (
                <i class={9 - y <= Math.ceil(s.n / unit) ? (i === l.length - 1 ? "in now" : "in") : ""} />
              ))}
            </span>
          ))}
        </div>
      </Read>
      <div class="axis">
        {[0, 1, 2, 3].map((q) => (
          <span>{(wide ? from : mark)(l[Math.floor((q * l.length) / 4)].at, p)}</span>
        ))}
        <span>now</span>
      </div>
      {unit > 1 && <p class="stats-unit">A square is {unit} workers.</p>}
    </Box>
  );
}

const Meter = ({ t, text, v }: { t: string; text: string; v: number }) => (
  <div class="meter">
    <span>
      {t}
      <b>{text}</b>
    </span>
    <div aria-hidden="true">
      {Array.from({ length: 32 }, (_, i) => (
        <i class={i < Math.ceil(v * 32) ? "in" : ""} />
      ))}
    </div>
  </div>
);

// Kv is one label and value of the daemon's, a part of a whole with its meter.
const Kv = ({ r, p }: { r: StatsRow; p?: Period }) => {
  const sh = share(r.cells[1] ?? "");
  const t = sentence(r.cells[0] ?? "");
  return sh ? (
    <Meter t={t} text={sh.text} v={sh.v} />
  ) : (
    <div class="stats-kv">
      <span>{t}</span>
      <b class={r.tone ? "stats-" + r.tone : ""}>
        {r.cells[1]}
        {r.prev && p && <small>{change(Number(r.cells[1].replace(/,/g, "")), Number(r.prev), before(p))}</small>}
      </b>
    </div>
  );
};

function Overview({ rep, view, goto }: { rep: StatsReport; view: StatsView; goto: (tab: string) => void }) {
  const o = overview(view);
  const asks = waiting(useLive().store).length;
  const tiles: [string, number, string, () => void][] = [
    ["Working", o.n.working, "work", () => goto("Agents")],
    ["Waiting on you", asks, "wait", () => (location.hash = "#/decisions")],
    ["Stuck", o.n.stuck, "fail", () => goto("Agents")],
    ["Ready to merge", o.n.ready, "ok", () => goto("Agents")],
    ["Checks running", o.n.ci, "", () => goto("Agents")],
  ];
  const state = o.watcher.find((r) => r.cells[0] === "state");
  return (
    <>
      <div class="now5 stats-now">
        {tiles.map(([t, v, k, on]) => (
          <button type="button" class={v ? k : "zero"} onClick={on}>
            <b>{v}</b>
            <span>
              <i />
              {t}
            </span>
          </button>
        ))}
      </div>
      <Wall rep={rep} o={o} />
      <div class="two2">
        <Box
          t="Work that starts by itself"
          r={state && <Badge k={state.tone === "ok" ? "ok" : ""}>{state.cells[1]}</Badge>}
        >
          {o.watcher
            .filter((r) => r !== state)
            .map((r) => (
              <Kv r={r} />
            ))}
        </Box>
        <Box t="From idea to merged" r={rep.period && <span class="t3">{sentence(last(asPeriod(rep.period)))}</span>}>
          {o.lead.map((r) => (
            <Kv r={r} />
          ))}
          {o.done && <Kv r={o.done} p={asPeriod(rep.period)} />}
          {!o.lead.length && !o.done && <p class="stats-nil">Nothing merged yet.</p>}
        </Box>
      </div>
      {o.rest.map((s) => (
        <Box t={s.title || "More"}>
          {s.rows.map((r) => (
            <Kv r={r} />
          ))}
        </Box>
      ))}
    </>
  );
}

const PAGE = 60;
const STATUS = ["", "stage", "result", "outcome", "state", "kind", "CI"];

// View is one view as a card per section: a table, or label and value when it has no headings.
function View({ view, onOpen }: { view: StatsView; onOpen: (r: StatsRow) => void }) {
  const [q, setQ] = useState("");
  const [more, setMore] = useState(PAGE);
  const { sessions } = useLive().store;
  const s = q.trim().toLowerCase();
  const rows = s ? view.rows.filter((r) => r.head || r.cells.join(" ").toLowerCase().includes(s)) : view.rows;
  const all = sections(rows);
  if (!view.rows.some((r) => !r.head)) return <p class="stats-none">Nothing here. It fills in as work runs.</p>;
  if (view.cols.every((c) => c === ""))
    return (
      <div class="stats-kvs">
        {all.map((p) => (
          <Box t={p.title || view.name}>
            {p.rows.map((r) => (
              <Kv r={r} />
            ))}
          </Box>
        ))}
      </div>
    );
  const keep = usedCols(
    view.cols,
    view.rows.filter((r) => !r.head),
  );
  const cell = (r: StatsRow, i: number, n: number) => {
    const v = r.cells[i] === "-" ? "" : (r.cells[i] ?? "");
    const tone = r.tone && STATUS.includes(view.cols[i]) ? "stats-" + r.tone : "";
    if (n === 0 && r.detail?.length)
      return (
        <button type="button" class={"stats-open " + tone} onClick={() => onOpen(r)}>
          {v}
        </button>
      );
    // A row that names its session by id says its title and goes there.
    const s = sessions[/^session (\S+)$/.exec(v)?.[1] ?? ""];
    if (s)
      return (
        <a class="lk stats-link" href={session(s.id)}>
          {s.title}
        </a>
      );
    if (r.url && /^#\d+$/.test(v))
      return (
        <a class="lk stats-link" href={safeHref(r.url)} target="_blank" rel="noreferrer">
          {v}
        </a>
      );
    return (
      <span class={tone}>
        {tone && v && n > 0 && <i />}
        {v}
      </span>
    );
  };
  let left = more;
  const total = all.reduce((a, p) => a + p.rows.length, 0);
  return (
    <>
      {view.rows.length > 12 && (
        <div class="bar2">
          <Search v={q} set={setQ} label={"Search " + view.name.toLowerCase()} />
          <span class="sp" />
          <span class="t3 s13" role="status">
            {total} {total === 1 ? "row" : "rows"}
          </span>
        </div>
      )}
      {all.map((p) => {
        const shown = p.rows.slice(0, Math.max(0, left));
        left -= shown.length;
        return (
          !!shown.length && (
            <Box t={p.title || view.name} r={<span class="t3">{p.rows.length}</span>}>
              <div class="tw" tabIndex={0} role="region" aria-label={p.title || view.name}>
                <table class="tl2 stats-table">
                  <thead>
                    <tr>
                      {keep.map((i) => (
                        <th scope="col">{sentence(view.cols[i])}</th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {shown.map((r) => (
                      <tr>
                        {keep.map((i, n) => (
                          <td>{cell(r, i, n)}</td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </Box>
          )
        );
      })}
      {!total && <p class="stats-none">Nothing matches "{q.trim()}".</p>}
      {total > more && (
        <div class="stats-more">
          <Btn on={() => setMore(more + PAGE * 4)}>Show more</Btn>
        </div>
      )}
    </>
  );
}

// Totals is what your sessions did in the period: how many started, how fast they wrote and what their
// turns cost, then everything since the start.
function Totals({ rep, all }: { rep: StatsReport; all: boolean }) {
  const live = useLive();
  const p = asPeriod(rep.period);
  const s = rep.sessions;
  if (!s) return <p class="stats-nil">This server runs an older smithy, which does not count its sessions.</p>;
  const day = p === "24h";
  const started = total(s.started);
  const failed = s.started.map((x) => x.failed ?? 0);
  const name = (at: string) =>
    day
      ? "From " + from(at, p)
      : new Date(at).toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long" });
  const step = day ? 4 : p === "7d" ? 1 : 5;
  const tps = speeds(live.store, Date.parse(rep.from), all ? "" : current());
  const of = (l: { id: string; title: string; value: number }[]) => l.map((x) => ({ ...x, label: x.title }));
  return (
    <>
      {rep.note && (
        <p class="stats-sub">
          <b>{rep.note}</b>
        </p>
      )}
      <Box
        t={`Your sessions, by the ${day ? "hour" : "day"} they started`}
        r={
          <span class="t3">
            {started} {inLast(p)}
          </span>
        }
        pad
      >
        {started ? (
          <Columns
            label={"Sessions started " + inLast(p)}
            labels={s.started.map((x) => name(x.at))}
            ticks={s.started.map((x, i) => (i % step ? "" : mark(x.at, p)))}
            series={[
              { name: "went on", cls: "charts-1", values: s.started.map((x, i) => x.n - failed[i]) },
              ...(failed.some(Boolean) ? [{ name: "failed", cls: "charts-bad", values: failed }] : []),
            ]}
          />
        ) : (
          <p class="stats-nil">None {inLast(p)}.</p>
        )}
      </Box>
      <Box
        t="Tokens a second, by session"
        r={
          !!tps.length && (
            <span class="t3">
              {(tps.reduce((a, b) => a + b, 0) / tps.length).toFixed(0)} on average {inLast(p)}
            </span>
          )
        }
        pad
      >
        {tps.length ? (
          <Columns
            label={`Output tokens a second of the sessions started ${inLast(p)}`}
            labels={tps.slice(-FAST).map((_, i, l) => `Session ${i + 1} of ${l.length}`)}
            ticks={tps.slice(-FAST).map(() => "")}
            series={[{ name: "tokens a second", cls: "charts-1", values: tps.slice(-FAST) }]}
            fmt={(n) => n.toFixed(0)}
          />
        ) : (
          <p class="stats-nil">
            {live.synced ? `No session started ${inLast(p)} has written enough yet.` : "Reading the sessions…"}
          </p>
        )}
        {tps.length > FAST && (
          <p class="stats-unit">
            The newest {FAST} of {tps.length} sessions.
          </p>
        )}
      </Box>
      <div class="two2">
        <Box
          t="Cost by session"
          r={
            s.cost != null && (
              <span class="t3">
                {usd(s.cost)} {inLast(p)}
              </span>
            )
          }
          pad
        >
          <Shares items={of(s.by_cost)} fmt={usd} empty={`No cost reported ${inLast(p)}.`} href={session} />
        </Box>
        <Box t="Tokens by session" r={<span class="t3">{`${count(s.input)} in, ${count(s.output)} out`}</span>} pad>
          <Shares items={of(s.by_tokens)} fmt={count} empty={`No tokens ${inLast(p)}.`} href={session} />
        </Box>
      </div>
      <p class="stats-sub">Since the start, in every project</p>
      <Suspense fallback={null}>
        <Lifetime />
      </Suspense>
    </>
  );
}
