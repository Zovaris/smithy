// Bench runs smithy's own tasks on an agent, one headless run each in a fresh repo, and puts two
// saved runs side by side, the way `smithy bench compare` does.
import { useEffect, useState } from "preact/hooks";
import { Badge, Box, Btn, Empty, Harness, I, Page, Row } from "../kit/kit";
import { Confirm, Pick, type Choice } from "../components/pick";
import { Read } from "../components/read";
import {
  apart,
  cost,
  deltas,
  headline,
  loadCompare,
  loadRuns,
  loadStatus,
  pair,
  startBench,
  taskName,
  took,
  when,
  type Compare,
  type Result,
  type Run,
  type Status,
} from "../lib/bench";
import { useLive, watch } from "../lib/live";
import { benchEstimate } from "../lib/stats";
import { agentName } from "../lib/store";
import { plural, tail } from "../lib/text";
import "./bench.css";

const who = (r: Run) => [agentName(r.agent), r.model, r.skills && "skills " + r.skills].filter(Boolean).join(", ");
const said = (r: Result) => (!r ? "not run" : (r.pass ? "passed" : "failed") + " in " + Math.round(r.seconds) + "s");

export default function Bench() {
  const live = useLive();
  const [runs, setRuns] = useState<Run[] | null>(null);
  const [a, setA] = useState("");
  const [b, setB] = useState("");
  const [cmp, setCmp] = useState<Compare | null>(null);
  const [st, setSt] = useState<Status>({ running: false });
  const [agent, setAgent] = useState("");
  const [err, setErr] = useState("");
  const [sure, setSure] = useState(false);
  const [at, setAt] = useState(-1);
  const ready = (live.setup?.agents ?? []).filter((r) => r.ready && r.kind === "cli");
  const pick = agent || live.setup?.default.agent || ready[0]?.name || "";

  const load = () =>
    loadRuns().then(
      (rs) => {
        setRuns(rs);
        const [x, y] = pair(rs);
        setA(x);
        setB(y);
      },
      (e) => setErr(e.message),
    );
  const poll = () => loadStatus().then(setSt, () => {});
  useEffect(() => {
    void load();
    void poll();
    return watch("bench", () => void poll().then(load));
  }, []);
  useEffect(() => {
    if (a && b) loadCompare(a, b).then(setCmp, () => setCmp(null));
  }, [a, b]);
  const run = () => {
    setErr("");
    void startBench(pick).then(poll, (e) => setErr(e.message));
  };

  const A = runs?.find((r) => r.id === a);
  const B = runs?.find((r) => r.id === b);
  const two = !!A && !!B && A.id !== B.id;
  const names = two ? apart(A, B) : (["", ""] as [string, string]);
  const rows = cmp?.rows ?? [];
  const tasks = runs?.[0]?.total;
  const starter = (
    <>
      {ready.length > 1 && (
        <Pick v={pick} label="Agent" set={setAgent} of={ready.map((r): Choice => [r.name, agentName(r.name)])} />
      )}
      <Btn k="p" i="play" load={st.running} off={!pick} on={() => setSure(true)}>
        {st.running ? "Running" : "Run the bench"}
      </Btn>
    </>
  );
  const chosen = rows[at];
  const hint = chosen
    ? `${taskName(chosen.id)} (${chosen.kind}): ` +
      (two ? `${names[0]} ${said(chosen.a)}, ${names[1]} ${said(chosen.b)}` : said(chosen.b))
    : "Each square is a task. Choose one to see which.";
  const line = (r: Run, side: "a" | "b") => (
    <div class="bench-line">
      <span class="tx">
        <b>{two ? names[side === "a" ? 0 : 1] : agentName(r.agent)}</b>
        <span class="d">{[who(r), cost(r.usage), took(r.seconds)].join(", ")}</span>
      </span>
      <div class="bench-marks" aria-hidden="true">
        {rows.map((t, i) => {
          const x = t[side];
          return (
            <i
              class={`${!x ? "" : x.pass ? "bench-ok" : "bench-bad"} ${at === i ? "bench-on" : ""}`}
              onPointerEnter={(e) => e.pointerType === "mouse" && setAt(i)}
              onClick={() => setAt(i)}
            >
              {x && <I n={x.pass ? "check" : "x"} z={12} />}
            </i>
          );
        })}
      </div>
      <strong>
        {r.passed}
        <small>of {r.total}</small>
      </strong>
    </div>
  );
  const only = (ids: string[]) =>
    ids.map((id) => <Row t={taskName(id)} right={<Badge>{rows.find((r) => r.id === id)?.kind}</Badge>} />);
  const estimate = benchEstimate(runs ?? [], pick);

  return (
    <Page t="Bench" tools={runs && !runs.length ? undefined : starter}>
      {err && !runs && (
        <Empty i="warn" t="Could not read the runs" d={err}>
          <Btn i="turn" on={() => (setErr(""), void load())}>
            Try again
          </Btn>
        </Empty>
      )}
      {((err && runs) || st.error) && (
        <p class="bench-bad-note" role="alert">
          {err || "The last run failed: " + st.error}
        </p>
      )}
      {(st.running || st.error) && (
        <Box t={st.running ? "Running on " + agentName(st.agent ?? "") : "Its log"} pad>
          <pre class="bench-log" aria-live="polite">
            {st.log ? tail(st.log, 8) : "Starting…"}
          </pre>
        </Box>
      )}
      {runs && !runs.length && !st.running && (
        <Empty
          i="chart"
          t={pick ? "Do your skills help?" : "No CLI agent is ready"}
          d={
            pick ? (
              <>
                The bench gives an agent smithy's own tasks, each in a fresh repo, and counts what their tests accept.
                Run it twice and compare. From a terminal: <code>smithy bench run --agent {pick}</code>
              </>
            ) : (
              "Set one up to run the bench."
            )
          }
        >
          {pick ? (
            starter
          ) : (
            <a class="btn p" href="#/agents">
              See the agents
            </a>
          )}
        </Empty>
      )}
      {!!runs?.length && (
        <p class="bench-why">
          {tasks ? plural(tasks, "task", "tasks") : "Tasks"} of smithy's own, the same for every run. Compare two runs
          to know if a model or your skills are worth their tokens.
        </p>
      )}
      {cmp && B && A && (
        <Box t={two ? headline(cmp, names) : `${B.passed} of ${B.total} tasks passed`} pad>
          {two && line(A, "a")}
          {line(B, "b")}
          <Read n={rows.length} at={at} set={setAt} text={hint} label="Tasks of the run" cls="bench-hint">
            {hint}
          </Read>
          {runs!.length > 1 && (
            <div class="bench-pick">
              {(
                [
                  ["Compare", b, setB],
                  ["with", a, setA],
                ] as const
              ).map(([t, v, set]) => (
                <span>
                  {t}
                  <Pick
                    v={v}
                    label={t === "with" ? "Run to compare with" : "Run to compare"}
                    w={300}
                    set={set}
                    of={runs!.map((r): Choice => [
                      r.id,
                      `${agentName(r.agent)}, ${when(r.started)}`,
                      `${r.passed} of ${r.total}`,
                    ])}
                  />
                </span>
              ))}
              {two && <p>{deltas(cmp)}</p>}
            </div>
          )}
        </Box>
      )}
      {two && cmp && (!!cmp.fixed.length || !!cmp.regressed.length) && (
        <div class="two2">
          <Box t={`Passed: ${names[1]}, not ${names[0]}`}>
            {only(cmp.fixed)}
            {!cmp.fixed.length && <p class="bench-nil">None.</p>}
          </Box>
          <Box t={`Passed: ${names[0]}, not ${names[1]}`}>
            {only(cmp.regressed)}
            {!cmp.regressed.length && <p class="bench-nil">None.</p>}
          </Box>
        </div>
      )}
      {!!runs?.length && (
        <Box t="Saved runs" r={<span class="t3">{runs.length}</span>}>
          {runs.map((r) => (
            <Row
              key={r.id}
              lead={<Harness a={r.agent} z={36} />}
              t={who(r)}
              d={`${r.passed} of ${r.total} passed, ${took(r.seconds)}, ${cost(r.usage)}`}
              on={() => {
                if (r.id === b) return;
                setA(b);
                setB(r.id);
              }}
              right={
                <>
                  {(r.id === a || r.id === b) && <Badge>{two ? "Compared" : "Shown"}</Badge>}
                  <span class="t3">{when(r.started)}</span>
                </>
              }
            />
          ))}
        </Box>
      )}
      <Confirm
        open={sure}
        close={() => setSure(false)}
        t={"Run the bench on " + agentName(pick) + "?"}
        act="Run it"
        k="p"
        i="play"
        on={run}
      >
        {estimate.runs
          ? `About ${Math.max(1, Math.round(estimate.seconds / 60))} minutes${estimate.cost == null ? "; past runs reported no cost" : " and $" + estimate.cost.toFixed(2)}, the average of ${plural(estimate.runs, "past run", "past runs")}. `
          : "No past run on this agent to estimate from. A run usually takes a few minutes. "}
        It runs {tasks ? plural(tasks, "task", "tasks") : "every task"} headless, each in a fresh repo, and spends
        tokens on your account.
      </Confirm>
    </Page>
  );
}
