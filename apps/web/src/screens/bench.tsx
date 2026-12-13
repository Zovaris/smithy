import { PageHead } from "../components/pagehead";
import { useEffect, useState } from "preact/hooks";
import { Button } from "@zovaris/sephiro/button";
import { CodeBlock } from "@zovaris/sephiro/code-block";
import { Dialog } from "@zovaris/sephiro/dialog";
import { Notice } from "@zovaris/sephiro/notice";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import { Select } from "@zovaris/sephiro/select";
import { Table } from "@zovaris/sephiro/table";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/code-block.css";
import "@zovaris/sephiro/css/dialog.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/section-header.css";
import "@zovaris/sephiro/css/select.css";
import "@zovaris/sephiro/css/table.css";
import "../components/table.css";
import { SegmentedControl } from "@zovaris/sephiro/segmented-control";
import "@zovaris/sephiro/css/segmented-control.css";
import { getJSON, postJSON } from "../lib/client";
import { useLive, watch } from "../lib/live";
import { agentName } from "../lib/store";
import { St } from "../components/ui";
import { plural, tail } from "../lib/text";
import { Loading } from "../components/loading";
import { benchEstimate } from "../lib/stats";

type Usage = { cost_usd?: number };
type Run = {
  id: string;
  agent: string;
  model?: string;
  skills?: string;
  started: string;
  seconds: number;
  passed: number;
  total: number;
  pass_rate: number;
  usage: Usage;
};
type Task = { pass: boolean; seconds: number } | null;
type Cmp = {
  pass_rate_delta: number;
  seconds_delta: number;
  tokens_delta: number;
  cost_delta: number | null;
  regressed: string[];
  fixed: string[];
  rows: { id: string; kind: string; a: Task; b: Task }[];
};

const cost = (u: Usage) => (u.cost_usd == null ? "?" : "$" + u.cost_usd.toFixed(2));
const mark = (t: Task) => (t == null ? "-" : t.pass ? "pass" : "FAIL");
const sign = (n: number, d = 1) => (n >= 0 ? "+" : "") + n.toFixed(d);

type Status = { running: boolean; agent?: string; model?: string; started?: string; error?: string; log?: string };

// Bench lists saved `smithy bench run` results, starts a new run on an agent, and compares two
// runs the way `smithy bench compare` does.
export default function Bench() {
  const l = useLive();
  const [runs, setRuns] = useState<Run[] | null>(null);
  const [a, setA] = useState("");
  const [b, setB] = useState("");
  const [cmp, setCmp] = useState<Cmp | null>(null);
  const [st, setSt] = useState<Status>({ running: false });
  const [agent, setAgent] = useState("");
  const [err, setErr] = useState("");
  const [sure, setSure] = useState(false);
  const ready = (l.setup?.agents ?? []).filter((r) => r.ready && r.kind === "cli");
  const pick0 = agent || l.setup?.default.agent || ready[0]?.name || "";

  const load = () =>
    getJSON<Run[]>("/v1/bench")
      .catch((): Run[] => [])
      .then((rs) => {
        setRuns(rs);
        if (rs.length > 1) {
          setA(rs[1].id);
          setB(rs[0].id);
        }
      });
  const poll = () =>
    getJSON<Status>("/v1/bench/status")
      .catch((): Status => ({ running: false }))
      .then(setSt);
  useEffect(() => {
    load();
    poll();
  }, []);
  useEffect(() => watch("bench", () => poll().then(() => load())), []);
  const run = async () => {
    setSure(false);
    setErr("");
    await postJSON("/v1/bench/run", { agent: pick0 }).catch((e: Error) => setErr(e.message));
    poll();
  };
  const runner = (
    <div class="card pad bench-run">
      <div class="top2" style="flex-wrap:wrap;gap:12px">
        {ready.length > 1 ? (
          <SegmentedControl
            ariaLabel="Agent"
            size="sm"
            value={pick0}
            onValueChange={setAgent}
            options={ready.map((r) => ({ value: r.name, label: agentName(r.name) }))}
          />
        ) : (
          <span>{pick0 ? agentName(pick0) : "No CLI agent is ready. Set one up in Settings."}</span>
        )}
        <span class="sp" />
        {st.running ? (
          <St s="working" word={`running on ${agentName(st.agent ?? "")}`} />
        ) : (
          <Button variant="primary" size="sm" disabled={!pick0} onClick={() => setSure(true)}>
            Run the bench…
          </Button>
        )}
      </div>
      <p class="t3 small">
        Runs every task in a fresh temp repo, one headless run each; takes a few minutes and spends tokens. Same as{" "}
        <code>smithy bench run --agent {pick0 || "<cli>"}</code>.
      </p>
      {(err || st.error) && <Notice variant="danger">{err || "Last run: " + st.error}</Notice>}
      {st.log && (st.running || st.error) && <CodeBlock code={tail(st.log, 8)} wrap />}
      {sure && <Confirm agent={pick0} runs={runs ?? []} onRun={run} onClose={() => setSure(false)} />}
    </div>
  );
  useEffect(() => {
    if (!a || !b) return;
    getJSON<Cmp>(`/v1/bench/compare?a=${encodeURIComponent(a)}&b=${encodeURIComponent(b)}`)
      .catch(() => null)
      .then(setCmp);
  }, [a, b]);
  if (!runs) return <Loading label="Reading the runs" />;
  const pick = (v: string, set: (s: string) => void) => (
    <Select
      size="sm"
      ariaLabel="Run"
      value={v}
      onValueChange={set}
      options={runs.map((r) => ({ value: r.id, label: r.id }))}
    />
  );
  return (
    <section class="page" aria-label="Bench">
      <PageHead
        title="Bench"
        sub={
          <>
            {runs.length
              ? plural(runs.length, "saved run", "saved runs")
              : "No runs yet. Start one below; its result shows here when it ends."}{" "}
            Bench runs use smithy's own tasks, not a project.
          </>
        }
      />
      {runner}
      {!!runs.length && (
        <div class="card">
          {runs.map((r) => (
            <div class="row2">
              <div class="top2">
                <span class="mono" style="font-weight:500">
                  {r.id}
                </span>
                <span class="sp" />
                <span class="mono">
                  {r.passed}/{r.total} · {Math.round(r.pass_rate * 100)}%
                </span>
              </div>
              <span class="t3 small">
                {[r.agent, r.model, r.skills && "skills " + r.skills].filter(Boolean).join(" · ")} ·{" "}
                {Math.round(r.seconds)}s · {cost(r.usage)}
              </span>
            </div>
          ))}
        </div>
      )}
      {runs.length > 1 && (
        <>
          <SectionHeader as="h3" title="Compare" />
          <p class="btns" style="align-items:center">
            a {pick(a, setA)} b {pick(b, setB)}
          </p>
          {cmp && (
            <>
              <p>
                pass rate {sign(cmp.pass_rate_delta * 100)}pt · time {sign(cmp.seconds_delta)}s · tokens{" "}
                {sign(cmp.tokens_delta, 0)} · cost {cmp.cost_delta == null ? "unknown" : sign(cmp.cost_delta, 2) + "$"}
              </p>
              {!!cmp.regressed.length && <p>regressed: {cmp.regressed.join(", ")}</p>}
              {!!cmp.fixed.length && <p>fixed: {cmp.fixed.join(", ")}</p>}
              <div class="card scrollx">
                <Table
                  density="compact"
                  rowKey="id"
                  rows={cmp.rows}
                  columns={[
                    { key: "id", label: "task" },
                    { key: "kind", label: "kind", render: (r) => <span class="t3">{r.kind}</span> },
                    { key: "a", label: "a", render: (r) => mark(r.a) },
                    { key: "b", label: "b", render: (r) => mark(r.b) },
                  ]}
                />
              </div>
            </>
          )}
        </>
      )}
    </section>
  );
}

// Confirm is the step before a bench run: what past runs on this agent took and cost.
function Confirm({
  agent,
  runs,
  onRun,
  onClose,
}: {
  agent: string;
  runs: Run[];
  onRun: () => void;
  onClose: () => void;
}) {
  const e = benchEstimate(runs, agent);
  const tasks = runs.find((r) => r.agent === agent)?.total ?? runs[0]?.total;
  return (
    <Dialog
      open
      onClose={onClose}
      title={"Run the bench on " + agentName(agent) + "?"}
      escHint
      footer={
        <span class="btns">
          <Button variant="primary" size="sm" onClick={onRun}>
            Run the bench
          </Button>
          <Button size="sm" onClick={onClose}>
            Cancel
          </Button>
        </span>
      }
    >
      <p>
        {e.runs ? (
          <>
            About {Math.max(1, Math.round(e.seconds / 60))} min
            {e.cost == null ? "; past runs reported no cost" : <> and {"$" + e.cost.toFixed(2)}</>}, the average of{" "}
            {plural(e.runs, "past run", "past runs")} on {agentName(agent)}.
          </>
        ) : (
          <>No past run on {agentName(agent)} to estimate from: a run usually takes a few minutes.</>
        )}{" "}
        It runs {tasks ? plural(tasks, "task", "tasks") : "every task"} headless, one fresh temp repo each, and spends
        tokens on your account.
      </p>
    </Dialog>
  );
}
