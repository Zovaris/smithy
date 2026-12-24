// Stats is what was done: the views `smithy stats` has (Overview, Agents, Incoming, Decisions, Done,
// Activity, Worktrees, Plans, System, History), read from GET /v1/stats every few seconds, and the
// totals of your own sessions.
import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { Badge, Box, Btn, Dialog, Page, Row, Search, Seg } from "../kit/kit";
import { Columns, Shares } from "../components/charts";
import { Read } from "../components/read";
import type { StatsReport, StatsRow, StatsView } from "../lib/api.gen";
import { change, loadForge, sections, usedCols } from "../lib/forge";
import { openExternal, safeHref } from "../lib/href";
import { launches, sentence, share } from "../lib/ledger";
import { moment } from "../lib/automations";
import { useLive } from "../lib/live";
import { href } from "../lib/router";
import { current, projectName, scopeAll, setScopeAll } from "../lib/scope";
import { count, stats, usd } from "../lib/stats";
import { open as waiting } from "../lib/store";
import { overview, wallUnit } from "../lib/overview";
import "./stats.css";

const Lifetime = lazy(() => import("../features/lifetime/lifetime"));

const EVERY = 5000;
const TOTALS = "Totals";
const hhmm = (t: number) => new Date(t).toTimeString().slice(0, 5);
const session = (id: string) => href({ name: "session", id });

export default function Stats() {
  const [all, setAll] = useState(scopeAll);
  const [rep, setRep] = useState<StatsReport | null>(null);
  const [err, setErr] = useState("");
  const [tab, setTab] = useState("Overview");
  const [open, setOpen] = useState<StatsRow | null>(null);
  const [busy, setBusy] = useState(false);
  const load = () =>
    loadForge(all).then(
      (r) => (setRep(r), setErr("")),
      (e) => setErr(String(e?.message ?? e)),
    );
  useEffect(() => {
    void load();
    const t = setInterval(load, EVERY);
    return () => clearInterval(t);
  }, [all]);
  const view = rep?.views.find((v) => v.name === tab);
  const tabs = [...(rep?.views.map((v) => v.name) ?? ["Overview"]), TOTALS];
  const here = current();
  const goto = (name: string) => tabs.includes(name) && setTab(name);
  return (
    <Page
      t="Stats"
      tools={
        <>
          {here && (
            <Seg
              v={all ? "Every project" : projectName(here)}
              of={[projectName(here), "Every project"]}
              set={(v) => {
                setScopeAll(v === "Every project");
                setAll(v === "Every project");
              }}
            />
          )}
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
        </>
      }
    >
      <div class="scrollx stats-tabs">
        <Seg v={tab} of={tabs} set={setTab} />
      </div>
      {err && (
        <p class="stats-err" role="alert">
          Could not read the stats: {err}
        </p>
      )}
      <div class="swap" key={tab}>
        {tab === TOTALS ? (
          <Totals all={all} />
        ) : !rep ? (
          !err && <p class="stats-nil">Reading the stats…</p>
        ) : !view ? (
          <p class="stats-nil">The daemon sent no stats views.</p>
        ) : (
          <>
            <p class="stats-sub">{view.meaning}</p>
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

// Wall is a square per worker started by itself, per 15 minutes, over the last 24 hours.
function Wall({ rep, o }: { rep: StatsReport; o: ReturnType<typeof overview> }) {
  const [at, setAt] = useState(-1);
  const rows = rep.views.find((v) => v.name === "Activity")?.rows ?? [];
  const now = Date.parse(rep.at) || Date.now();
  const c = launches(rows, now);
  const n = c.reduce((a, b) => a + b, 0);
  const unit = wallUnit(c);
  const from = (i: number) => hhmm(now - (96 - i) * 900000);
  const said = at < 0 ? "" : `${c[at] || "None"} at ${from(at)}`;
  const total = o.launched ? Number(o.launched.cells[1]) : n;
  return (
    <Box
      t="Workers started"
      r={
        <span class="t3">
          {said ||
            `${total} in the last 24 hours${o.launched?.prev ? ", " + change(total, Number(o.launched.prev)).replace("prev", "the day before") : ""}`}
        </span>
      }
      pad
    >
      <Read n={96} at={at} set={setAt} text={said} label="Workers started per 15 minutes" cls="stats-wall">
        <div class="wall" aria-hidden="true">
          {c.map((v, i) => (
            <span
              class={i === at ? "on" : ""}
              onPointerEnter={(e) => e.pointerType === "mouse" && setAt(i)}
              onClick={() => setAt(i)}
            >
              {Array.from({ length: 9 }, (_, y) => (
                <i class={9 - y <= Math.ceil(v / unit) ? (i > 91 ? "in now" : "in") : ""} />
              ))}
            </span>
          ))}
        </div>
      </Read>
      <div class="axis">
        {[96, 72, 48, 24].map((i) => (
          <span>{hhmm(now - i * 900000)}</span>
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
const Kv = ({ r }: { r: StatsRow }) => {
  const sh = share(r.cells[1] ?? "");
  const t = sentence(r.cells[0] ?? "");
  return sh ? (
    <Meter t={t} text={sh.text} v={sh.v} />
  ) : (
    <div class="stats-kv">
      <span>{t}</span>
      <b class={r.tone ? "stats-" + r.tone : ""}>
        {r.cells[1]}
        {r.prev && <small>{change(Number(r.cells[1].replace(/,/g, "")), Number(r.prev))}</small>}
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
        <Box t="From idea to merged">
          {o.lead.map((r) => (
            <Kv r={r} />
          ))}
          {o.done && <Kv r={o.done} />}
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
  if (!view.rows.some((r) => !r.head))
    return <p class="stats-none">Nothing in {view.name} yet. It fills in as work runs.</p>;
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
              <div class="tw">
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

// Totals is your sessions here: the last 24 hours, what each cost, and everything since the start.
function Totals({ all }: { all: boolean }) {
  const live = useLive();
  const cur = current();
  const st =
    all || !cur
      ? live.store
      : {
          ...live.store,
          order: live.store.order.filter((id) => (live.store.sessions[id]?.dir ?? "").startsWith(cur)),
        };
  const s = stats(st);
  const hour = new Date().getHours();
  const labels = s.hourly.map((_, i) => `${String((hour + 1 + i) % 24).padStart(2, "0")}:00`);
  const started = s.hourly.reduce((a, b) => a + b, 0);
  const failed = s.failed.reduce((a, b) => a + b, 0);
  return (
    <>
      <Box t="Your sessions, by the hour they started" r={<span class="t3">{started} in 24 hours</span>} pad>
        {!live.synced ? (
          <p class="stats-nil">Reading the sessions…</p>
        ) : started ? (
          <Columns
            label="Sessions started per hour, last 24 hours"
            labels={labels}
            ticks={labels.map((l, i) => (i % 4 ? "" : l.slice(0, 2)))}
            series={[
              { name: "went on", cls: "charts-1", values: s.hourly.map((v, i) => v - s.failed[i]) },
              ...(failed ? [{ name: "failed", cls: "charts-bad", values: s.failed }] : []),
            ]}
          />
        ) : (
          <p class="stats-nil">None in the last 24 hours.</p>
        )}
      </Box>
      <Box
        t="Tokens a second, by session"
        r={s.tps != null && <span class="t3">{s.tps.toFixed(0)} on average</span>}
        pad
      >
        {s.tpsSeries.length ? (
          <Columns
            label="Output tokens a second of the last sessions"
            labels={s.tpsSeries.map((_, i) => `Session ${i + 1} of ${s.tpsSeries.length}`)}
            ticks={s.tpsSeries.map(() => "")}
            series={[{ name: "tokens a second", cls: "charts-1", values: s.tpsSeries }]}
            fmt={(n) => n.toFixed(0)}
          />
        ) : (
          <p class="stats-nil">No session has written enough yet.</p>
        )}
      </Box>
      <div class="two2">
        <Box
          t="Cost by session"
          r={s.cost != null && <span class="t3">{usd(s.cost)} in the sessions you have</span>}
          pad
        >
          <Shares items={s.costBy} fmt={usd} empty="No cost reported yet." href={session} />
        </Box>
        <Box t="Tokens by session" r={<span class="t3">{`${count(s.input)} in, ${count(s.output)} out`}</span>} pad>
          <Shares items={s.tokensBy} fmt={count} empty="No tokens yet." href={session} />
        </Box>
      </div>
      <p class="stats-sub">Since the start, in every project</p>
      <Suspense fallback={null}>
        <Lifetime />
      </Suspense>
    </>
  );
}
