// Saved workflows: run one (with its inputs), watch the run, read past runs step by step and edit
// its file with validation. Also how one run's steps read, which the routines use.
import { useEffect, useState } from "preact/hooks";
import { Badge, Box, Btn, Dialog, Fold, I, Row } from "../kit/kit";
import { Confirm } from "../components/pick";
import { clock, moment, went } from "../lib/automations";
import { watch } from "../lib/live";
import { fails, notify } from "../lib/notify";
import { href } from "../lib/router";
import {
  loadWorkflow,
  ms,
  opensSession,
  removeWorkflow,
  result,
  runBlock,
  runWorkflow,
  saveWorkflow,
  summary,
  validateWorkflow,
  type RunRecord,
  type Step,
  type StepResult,
  type Workflow,
  type WorkflowDetail,
} from "../lib/workflows";

const Status = ({ s }: { s: string }) => (
  <i class={`auto-dot ${s === "ok" ? "ok" : s === "failed" || s === "error" ? "bad" : s === "skipped" ? "" : "run"}`} />
);

export function Results({ steps }: { steps: StepResult[] }) {
  return (
    <ul class="auto-res">
      {steps.map((s) => (
        <li>
          <p>
            <Status s={s.status} />
            <code>{s.id}</code>
            <span class={s.status === "failed" ? "auto-bad" : "t3"}>{s.status}</span>
            <span class="t3">
              {ms(s.duration_ms)}
              {s.attempts ? `, ${s.attempts} tries` : ""}
            </span>
            <span class="auto-res-w">{result(s)}</span>
            {opensSession(s) && (
              <a class="lk" href={href({ name: "session", id: s.output ?? "" })}>
                Open the session
              </a>
            )}
          </p>
          {(s.input || s.output) && s.kind !== "iteration" && (
            <details>
              <summary>Input and output</summary>
              {s.input && <pre>{s.input}</pre>}
              {s.output && <pre>{s.output}</pre>}
            </details>
          )}
          {s.steps && <Results steps={s.steps} />}
        </li>
      ))}
    </ul>
  );
}

/** Runs is a list of past runs, each opening to its steps. */
export function Runs({ runs }: { runs: RunRecord[] }) {
  const [open, setOpen] = useState("");
  if (!runs.length) return <p class="auto-nil">No runs yet.</p>;
  return (
    <ul class="auto-runs">
      {runs.map((r) => {
        const on = open === r.started;
        return (
          <li key={r.started}>
            <button type="button" aria-expanded={on} onClick={() => setOpen(on ? "" : r.started)}>
              <Status s={r.status} />
              <span>{moment(r.started)}</span>
              <span class={went(r) === "bad" ? "auto-bad" : "t3"}>{r.status}</span>
              <span class="t3 cut">
                {[
                  r.trigger && r.trigger + (r.schedule ? ": " + r.schedule : ""),
                  r.cost_usd ? "$" + r.cost_usd.toFixed(2) : "",
                  r.error,
                ]
                  .filter(Boolean)
                  .join(", ")}
              </span>
              <I n="chev" z={14} />
            </button>
            <Fold open={on}>
              {r.outputs && Object.keys(r.outputs).length > 0 && (
                <p class="t3">
                  Outputs:{" "}
                  {Object.entries(r.outputs)
                    .map(([k, v]) => `${k}=${v}`)
                    .join(", ")}
                </p>
              )}
              <Results steps={r.steps ?? []} />
            </Fold>
          </li>
        );
      })}
    </ul>
  );
}

const Steps = ({ steps }: { steps: Step[] }) => (
  <ol class="auto-steps">
    {steps.map((s) => (
      <li>
        <code>{s.kind}</code> {s.id} <span class="t3">{summary(s)}</span>
        {s.do && <Steps steps={s.do} />}
      </li>
    ))}
  </ol>
);

function Editor({
  name,
  source,
  scheduled,
  close,
}: {
  name: string;
  source: string;
  scheduled: boolean;
  close: () => void;
}) {
  const [text, setText] = useState(source);
  const [check, setCheck] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    const t = setTimeout(
      () =>
        validateWorkflow(text)
          .then((v) => setCheck(v.ok ? "" : (v.error ?? "Not valid.")))
          .catch(() => {}),
      300,
    );
    return () => clearTimeout(t);
  }, [text]);
  const save = () => {
    setBusy(true);
    saveWorkflow(name, text).then(
      () => (void notify(name + " saved"), close()),
      (e) => (setBusy(false), setCheck(e.message)),
    );
  };
  return (
    <Dialog
      open
      close={close}
      t={"Edit " + name}
      w={760}
      foot={
        <>
          <Btn k="g" on={close}>
            Cancel
          </Btn>
          <Btn k="p" i="check" off={!!check} load={busy} on={save}>
            Save
          </Btn>
        </>
      }
    >
      <textarea
        class="inp auto-src"
        aria-label={"File of " + name}
        aria-invalid={!!check}
        rows={18}
        spellcheck={false}
        value={text}
        onInput={(e) => setText(e.currentTarget.value)}
      />
      <p class={check ? "auto-bad" : "t3"} role="status">
        {check || "Valid."}
        {scheduled && " Saving turns its schedules off until you turn them on again."}
      </p>
    </Dialog>
  );
}

function Detail({ w, onEdit, onDrop }: { w: Workflow; onEdit: (source: string) => void; onDrop: () => void }) {
  const [d, setD] = useState<WorkflowDetail | null>(null);
  const [err, setErr] = useState("");
  useEffect(() => {
    const load = () => loadWorkflow(w.name).then(setD, (e) => setErr(e.message));
    load();
    // A run started a moment ago is not listed yet.
    const t = setTimeout(load, 400);
    const off = watch("workflows", load);
    return () => (clearTimeout(t), off());
  }, [w.name]);
  if (!d) return <p class="auto-nil">{err || "Reading the workflow…"}</p>;
  return (
    <>
      {d.live && (
        <div aria-live="polite">
          <h3>Running now</h3>
          <Results steps={d.live.steps} />
        </div>
      )}
      <h3>Steps</h3>
      <Steps steps={d.info.steps ?? []} />
      <h3>Runs</h3>
      <Runs runs={d.history} />
      <div class="acts2">
        <Btn i="edit" on={() => onEdit(d.source)}>
          Edit the file
        </Btn>
        <Btn k="g" i="trash" on={onDrop}>
          Delete
        </Btn>
        <span class="t3 cut auto-path">{w.file}</span>
      </div>
    </>
  );
}

function lastWord(w: Workflow) {
  if (!w.last) return "Not run yet";
  const r = went(w.last);
  return (
    (r === "ok" ? "Went well " : r === "run" ? "Running since " : "Failed ") +
    (r === "run" ? clock(w.last.started) : moment(w.last.started))
  );
}

export default function Workflows({
  list,
  running,
  open,
  setOpen,
  reload,
}: {
  list: Workflow[];
  running: string[];
  open: string;
  setOpen: (name: string) => void;
  reload: () => void;
}) {
  const [form, setForm] = useState<{ name: string; inputs: Record<string, string> } | null>(null);
  const [edit, setEdit] = useState<{ w: Workflow; source: string } | null>(null);
  const [drop, setDrop] = useState<Workflow | null>(null);
  const run = (name: string, inputs?: Record<string, string>) =>
    runWorkflow(name, inputs).then(
      () => (void notify(name + " started"), setOpen(name), setTimeout(reload, 300)),
      fails("Could not run " + name),
    );
  return (
    <>
      <Box t="Workflows" r={<span class="t3">Several steps, one after another</span>}>
        {list.map((w) => {
          const live = running.includes(w.name);
          const why = runBlock(w, live);
          const on = open === w.name;
          return (
            <>
              <Row
                key={w.name}
                cls="auto-wf"
                lead={
                  <span class="ic">
                    <I n="layers" />
                  </span>
                }
                t={w.name}
                d={w.description || lastWord(w)}
                on={() => setOpen(on ? "" : w.name)}
                right={
                  <>
                    <span class="steps auto-chips" aria-hidden="true">
                      {(w.steps ?? []).slice(0, 3).map((s) => (
                        <span>{s.id}</span>
                      ))}
                      {(w.steps ?? []).length > 3 && <span>+{w.steps.length - 3}</span>}
                    </span>
                    {live ? (
                      <Badge k="ember">running</Badge>
                    ) : w.error ? (
                      <Badge k="fail">error</Badge>
                    ) : w.last && went(w.last) === "bad" ? (
                      <Badge k="fail">failed</Badge>
                    ) : null}
                    <Btn
                      s
                      i="play"
                      off={!!why}
                      label={why || "Run " + w.name}
                      on={() =>
                        w.inputs && Object.keys(w.inputs).length
                          ? setForm({ name: w.name, inputs: { ...w.inputs } })
                          : void run(w.name)
                      }
                    >
                      Run
                    </Btn>
                    <button
                      type="button"
                      class="ib s auto-more"
                      aria-expanded={on}
                      aria-label={(on ? "Close " : "Open ") + w.name}
                      onClick={() => setOpen(on ? "" : w.name)}
                    >
                      <I n="chev" z={16} />
                    </button>
                  </>
                }
              />
              <Fold open={on}>
                <div class="auto-open">
                  <p class="t3">
                    {lastWord(w)}
                    {!!w.schedules?.length && (
                      <>
                        . Runs by itself as{" "}
                        <a class="lk" href="#/automations/cron">
                          {w.schedules.join(", ")}
                        </a>
                      </>
                    )}
                  </p>
                  {w.error && <p class="auto-bad">{w.error}</p>}
                  {why && <p class="t3">{why}</p>}
                  <Detail
                    w={w}
                    onEdit={(source) => setEdit({ w, source })}
                    onDrop={() =>
                      w.schedules?.length
                        ? notify("Delete the routine " + w.schedules[0] + " first. It runs this workflow.")
                        : setDrop(w)
                    }
                  />
                </div>
              </Fold>
            </>
          );
        })}
      </Box>
      {edit && (
        <Editor
          name={edit.w.name}
          source={edit.source}
          scheduled={!!edit.w.schedules?.length}
          close={() => (setEdit(null), reload())}
        />
      )}
      <Confirm
        open={!!drop}
        close={() => setDrop(null)}
        t={`Delete ${drop?.name}?`}
        act="Delete"
        keep="Keep it"
        on={() => drop && void removeWorkflow(drop.name).then(reload, fails("Could not delete " + drop.name))}
      >
        Its file goes. Its past runs stay on disk.
      </Confirm>
      <Dialog
        open={!!form}
        close={() => setForm(null)}
        t={"Run " + (form?.name ?? "")}
        foot={
          <>
            <Btn k="g" on={() => setForm(null)}>
              Cancel
            </Btn>
            <Btn
              k="p"
              i="play"
              on={() => {
                if (form) void run(form.name, form.inputs);
                setForm(null);
              }}
            >
              Run
            </Btn>
          </>
        }
      >
        {form &&
          Object.keys(form.inputs)
            .sort()
            .map((k) => (
              <label class="lab">
                {k}
                <input
                  class="inp"
                  value={form.inputs[k]}
                  onInput={(e) => setForm({ ...form, inputs: { ...form.inputs, [k]: e.currentTarget.value } })}
                />
              </label>
            ))}
      </Dialog>
    </>
  );
}
