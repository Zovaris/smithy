import { GlyphSparkline } from "@zovaris/sephiro/glyph-chart";
import "@zovaris/sephiro/css/glyph-chart.css";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import "@zovaris/sephiro/css/section-header.css";
import { href } from "../lib/router";
import { count, stats, usd } from "../lib/stats";
import { agentName, kindOf, open, sessions, type Sess, type Store } from "../lib/store";
import { agentRows, maxOf, resultLine, running, withKids, type Row as TreeRow } from "../lib/agenttree";
import { loadSettings } from "../lib/actions";
import { split, St } from "./ui";
import { useEffect, useState } from "preact/hooks";
import { watch } from "../lib/live";
import { loadTend, MODES, tendRows, type TendList } from "../lib/tend";
import { TendButton } from "./services";
import { SessionLinks } from "./links";
import { capText, useCap } from "./charts";
import { safeHref } from "../lib/href";
import "./agenttree.css";

// Tend is /tend beside a session, with one line on what the chosen mode does: tend.daemon's mode and each session's or batch item's PR.
function Tend({ store }: { store: Store }) {
  const [l, set] = useState<TendList | null>(null);
  const [err, setErr] = useState("");
  useEffect(() => {
    const get = () =>
      loadTend().then(
        (x) => (set(x), setErr("")),
        (e) => setErr(String((e as Error).message ?? e)),
      );
    get();
    return watch("tend", get);
  }, []);
  const rows = l ? tendRows(l) : [];
  return (
    <section aria-label="Tend" id="tend">
      <SectionHeader title="Tend" actions={<TendButton />} />
      {l && <p class="hint tend-mode">{MODES.find((m) => m.id === l.mode)?.title}</p>}
      <div class="card">
        {err && <p class="hint err">{err}</p>}
        {l && !rows.length && <p class="hint">No open PRs to tend.</p>}
        {rows.map((r) => {
          const s = r.session ? store.sessions[r.session] : undefined;
          return (
            <div class="row2">
              <div class="top2">
                <a class="tt1 mono" href={safeHref(r.url)} target="_blank" rel="noreferrer">
                  {r.label}
                </a>
                <span class="t3">{s ? <a href={href({ name: "session", id: s.id })}>{s.title}</a> : r.from}</span>
                <span class="sp" />
                <span class={"st " + r.tone}>{r.status}</span>
              </div>
              <span class="t3 small">{r.hint}</span>
            </div>
          );
        })}
      </div>
    </section>
  );
}

const live = (s: Sess) => s.status === "working" || s.status === "needs_you";

function useMax(): number {
  const [n, set] = useState(20);
  useEffect(
    () =>
      void loadSettings().then(
        (s) => set(maxOf(s.settings)),
        () => {},
      ),
    [],
  );
  return n;
}

const pad = (depth: number) => ({ paddingLeft: 12 + depth * 14 + "px" });

function Row({ store, s, depth, here }: { store: Store; s: Sess; depth: number; here: boolean }) {
  const res = s.parent && !live(s) ? resultLine(store, s.id) : "";
  return (
    <a
      class="row2 agent-row"
      style={pad(depth)}
      href={href({ name: "session", id: s.id })}
      aria-current={here ? "page" : undefined}
    >
      <div class="top2">
        <span class="tt1">
          {depth ? "└ " : ""}
          {s.title}
        </span>
        <span class="sp" />
        <St s={s.status} />
      </div>
      <span class="t3 top2 small">
        {s.role ? s.role + " · " : ""}
        {agentName(s.agent)}
        {s.model ? " · " + s.model : ""}
        <span class="sp" />
        {s.usage?.cost_usd != null && <span class="mono">{usd(s.usage.cost_usd)}</span>}
      </span>
      {res && (
        <span class="t3 small agent-res" title={res}>
          {res}
        </span>
      )}
    </a>
  );
}

function Tree({ store, list, cur }: { store: Store; list: Sess[]; cur: string }) {
  const [shut, setShut] = useState<Set<string>>(new Set());
  const toggle = (k: string) =>
    setShut((p) => {
      const n = new Set(p);
      if (!n.delete(k)) n.add(k);
      return n;
    });
  const row = (r: TreeRow) =>
    r.kind === "agent" ? (
      <Row store={store} s={r.s} depth={r.depth} here={r.s.id === cur} />
    ) : (
      <button
        type="button"
        class="row2 agent-group"
        style={pad(r.depth)}
        aria-expanded={r.open}
        onClick={() => toggle(r.key)}
      >
        <div class="top2">
          <span class="t3 mono" aria-hidden="true">
            {r.open ? "▾" : "▸"}
          </span>
          <span class="tt1">
            {r.members.length}× {r.role}
          </span>
          <span class="sp" />
          <span class="t3 small mono">
            {r.done}/{r.members.length} done
          </span>
        </div>
        <span class="t3 small">{r.model}</span>
      </button>
    );
  return <>{agentRows(list, shut).map(row)}</>;
}

// AgentsPanel is the TUI's tab panel beside a session: the running agents of this project first,
// then elsewhere, what waits on you, and the cost so far; in a session, its links come first.
export default function AgentsPanel({
  store,
  project,
  cur,
  host,
}: {
  store: Store;
  project: string;
  cur: string;
  host: string;
}) {
  const all = sessions(store);
  const busy = all.filter(live);
  const mine = withKids(
    all,
    busy.filter((s) => project && s.dir === project),
  );
  const other = withKids(
    all,
    busy.filter((s) => !(project && s.dir === project)),
  );
  const max = useMax();
  const waiting = open(store);
  const cap = useCap();
  const st = stats(store);
  const pname = project.split("/").pop() || "this project";
  return (
    <>
      {cur && <SessionLinks id={cur} links={store.links?.[cur]} hide={store.changes?.[cur]?.pr?.number} />}
      <section aria-label="Agents">
        <SectionHeader title="Agents" meta={`${running(all)}/${max} running · ${host}`} />
        <div class="card">
          {!busy.length && (
            <p class="hint">
              No agent is working right now. <a href="#/new">Start one</a>.
            </p>
          )}
          {!!mine.length && <div class="sub">{pname}</div>}
          <Tree store={store} list={mine} cur={cur} />
          {!!other.length && !!mine.length && <div class="sub">Elsewhere</div>}
          <Tree store={store} list={other} cur={cur} />
        </div>
      </section>
      {!!waiting.length && (
        <section aria-label="Waiting on you">
          <SectionHeader title="Waiting on you" meta={<span class="need-n">{waiting.length}</span>} />
          <div class="card">
            {waiting.map((d) => {
              const q = split(d.question);
              const s = store.sessions[d.session];
              return (
                <a class="row2" href={s ? href({ name: "session", id: s.id }) : "#/decisions"}>
                  <span>{q.code ? <code>{q.code}</code> : q.title}</span>
                  <span class="t3 small">
                    {kindOf(d)}
                    {s ? " · " + s.title : ""}
                  </span>
                </a>
              );
            })}
          </div>
        </section>
      )}
      <Tend store={store} />
      <section aria-label="Cost">
        <SectionHeader title="Cost" meta={usd(st.cost) + capText(cap)} />
        <div class="card pad">
          <div class="top2 t3 small">
            <span>{count(st.input + st.output)} tokens</span>
            <span class="sp" />
            <span>{st.tps == null ? "" : st.tps.toFixed(0) + " tok/s"}</span>
          </div>
          <GlyphSparkline label="Runs per hour, last 24 h" values={st.hourly} />
        </div>
      </section>
    </>
  );
}
