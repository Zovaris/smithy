import { Button } from "@zovaris/sephiro/button";
import { Collapsible } from "@zovaris/sephiro/collapsible";
import { Input } from "@zovaris/sephiro/input";
import { Notice } from "@zovaris/sephiro/notice";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import { Textarea } from "@zovaris/sephiro/textarea";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/collapsible.css";
import "@zovaris/sephiro/css/input.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/section-header.css";
import "@zovaris/sephiro/css/textarea.css";
import { useEffect, useState } from "preact/hooks";
import { useLive, watch } from "../lib/live";
import { href } from "../lib/router";
import {
  addExamples,
  loadWorkflow,
  loadWorkflows,
  runBlock,
  ms,
  opensSession,
  result,
  runWorkflow,
  saveWorkflow,
  summary,
  validateWorkflow,
  type RunRecord,
  type Step,
  type StepResult,
  type WorkflowDetail,
  type WorkflowList,
} from "../lib/workflows";
import { Loading } from "../components/loading";
import { Empty } from "../components/empty";

const when = (t?: string) =>
  t
    ? new Date(t).toLocaleString([], {
        weekday: "short",
        month: "short",
        day: "numeric",
        hour: "2-digit",
        minute: "2-digit",
      })
    : "";

function Steps({ steps }: { steps: Step[] }) {
  return (
    <ol style="margin:0;padding-left:20px">
      {steps.map((s) => (
        <li>
          <code>{s.kind}</code> {s.id} <span class="t3">{summary(s)}</span>
          {s.do && <Steps steps={s.do} />}
        </li>
      ))}
    </ol>
  );
}

export function Results({ steps }: { steps: StepResult[] }) {
  return (
    <ul style="margin:4px 0;padding-left:20px">
      {steps.map((s) => (
        <li>
          <code>{s.id}</code> <span class={s.status === "failed" ? "err" : "t3"}>{s.status}</span>{" "}
          <span class="t3">
            {ms(s.duration_ms)}
            {s.attempts ? ` · ${s.attempts} tries` : ""}
          </span>{" "}
          {result(s)}
          {opensSession(s) && (
            <>
              {" "}
              <a href={href({ name: "session", id: s.output ?? "" })}>open the session</a>
            </>
          )}
          {(s.input || s.output) && s.kind !== "iteration" && (
            <Collapsible trigger={<span class="t3">input and output</span>}>
              {s.input && <pre style="white-space:pre-wrap;max-height:200px;overflow:auto">{s.input}</pre>}
              {s.output && <pre style="white-space:pre-wrap;max-height:240px;overflow:auto">{s.output}</pre>}
            </Collapsible>
          )}
          {s.steps && <Results steps={s.steps} />}
        </li>
      ))}
    </ul>
  );
}

export const runHead = (r: RunRecord) =>
  `${when(r.started)} · ${r.status} · ${r.trigger ?? ""}${r.schedule ? ":" + r.schedule : ""}${r.cost_usd ? ` · $${r.cost_usd.toFixed(2)}` : ""}${r.error ? " · " + r.error : ""}`;

// Workflows is the Automations page's Workflows tab: run one (a form for its inputs), watch the
// run live, read past runs step by step, or edit its file with validation. New ones come from
// the page's one New automation form; the Cron tab runs them on their own.
export default function Workflows({ all }: { all?: boolean }) {
  const [l, setL] = useState<WorkflowList | null>(null);
  const [open, setOpen] = useState("");
  const [d, setD] = useState<WorkflowDetail | null>(null);
  const [edit, setEdit] = useState<string | null>(null);
  const [check, setCheck] = useState("");
  const [err, setErr] = useState("");
  const [form, setForm] = useState<{ name: string; inputs: Record<string, string> } | null>(null);
  const notes = useLive().store.notes.slice(-5).reverse();

  const reload = () =>
    loadWorkflows(all)
      .then(setL)
      .catch((e) => setErr(String(e.message ?? e)));
  const detail = (name: string) =>
    loadWorkflow(name)
      .then(setD)
      .catch((e) => setErr(String(e.message ?? e)));
  useEffect(() => {
    reload();
    return watch("workflows", reload);
  }, []);
  useEffect(() => {
    setD(null);
    setEdit(null);
    if (!open) return;
    detail(open);
    return watch("workflows", () => detail(open));
  }, [open]);
  useEffect(() => {
    if (edit === null) return setCheck("");
    const t = setTimeout(
      () =>
        validateWorkflow(edit)
          .then((v) => setCheck(v.ok ? "" : (v.error ?? "invalid")))
          .catch(() => {}),
      300,
    );
    return () => clearTimeout(t);
  }, [edit]);

  const act = async (f: () => Promise<unknown>) => {
    setErr("");
    try {
      await f();
    } catch (e) {
      setErr((e as Error).message);
    }
    reload();
    if (open) setTimeout(() => detail(open), 300);
  };

  if (!l) return err ? <Notice variant="danger">{err}</Notice> : <Loading label="Reading the workflows" />;
  return (
    <div class="auto-tab" aria-label="Workflows">
      {!!l.workflows.length && (
        <p class="hint">{`${l.workflows.length} workflow${l.workflows.length === 1 ? "" : "s"}${l.running.length ? `, ${l.running.length} running` : ""}.`}</p>
      )}
      {err && <Notice variant="danger">{err}</Notice>}
      {!!notes.length && (
        <div aria-label="Notifications">
          <SectionHeader as="h3" title="Notifications" />
          {notes.map((n) => (
            <div class="card" style="padding:8px 16px;margin-top:6px">
              <strong>{n.title}</strong>{" "}
              <span class="t3">
                {n.workflow} · {when(n.at)}
              </span>
              <p class="hint" style="white-space:pre-wrap">
                {n.text}
              </p>
            </div>
          ))}
        </div>
      )}
      {!l.workflows.length && (
        <Empty
          title="No saved workflows"
          action="Add example workflows"
          onAction={() => act(addExamples)}
          command="smithy workflow example"
        >
          Saved workflows are steps that run commands, ask an agent or you, branch, loop and notify. Start from the
          examples, or write a prompt with New automation and name it to keep it.
        </Empty>
      )}
      {l.workflows.map((w) => {
        const running = l.running.includes(w.name);
        const st = running ? "running" : w.error ? "error" : (w.last?.status ?? "");
        const why = runBlock(w, running);
        return (
          <div class="card" style="padding:12px 16px;display:flex;flex-direction:column;gap:8px">
            <div style="display:flex;gap:12px;align-items:baseline;flex-wrap:wrap">
              <strong>{w.name}</strong>
              <span class={st === "error" ? "err" : "t3"}>{st}</span>
              {!!w.schedules?.length && (
                <a class="t3" href="#/automations/cron">
                  cron: {w.schedules.join(", ")}
                </a>
              )}
              {w.last && (
                <span class="t3">
                  last {w.last.status} {when(w.last.started)}
                </span>
              )}
              <span class="btns" style="margin-left:auto">
                <Button
                  variant="primary"
                  size="sm"
                  disabled={!!why}
                  aria-describedby={why ? "why-" + w.name : undefined}
                  onClick={() =>
                    w.inputs && Object.keys(w.inputs).length
                      ? setForm({ name: w.name, inputs: { ...w.inputs } })
                      : act(async () => {
                          await runWorkflow(w.name);
                          setOpen(w.name);
                        })
                  }
                >
                  Run
                </Button>
                <Button
                  variant="quiet"
                  size="sm"
                  onClick={() => setOpen(open === w.name ? "" : w.name)}
                  aria-expanded={open === w.name}
                >
                  {open === w.name ? "Close" : "Open"}
                </Button>
              </span>
            </div>
            {why && (
              <p class="hint" id={"why-" + w.name}>
                {why}
              </p>
            )}
            {w.description && <p class="hint">{w.description}</p>}
            {w.error && <Notice variant="danger">{w.error}</Notice>}
            {form?.name === w.name && (
              <form
                aria-label={`Inputs for ${w.name}`}
                style="display:flex;flex-direction:column;gap:6px"
                onSubmit={(e) => {
                  e.preventDefault();
                  const f = form;
                  setForm(null);
                  act(async () => {
                    await runWorkflow(f.name, f.inputs);
                    setOpen(f.name);
                  });
                }}
              >
                {Object.keys(form.inputs)
                  .sort()
                  .map((k) => (
                    <label style="display:flex;gap:8px;align-items:center">
                      <span class="mono t3" style="min-width:120px">
                        {k}
                      </span>
                      <Input
                        size="sm"
                        style="flex:1"
                        value={form.inputs[k]}
                        onInput={(e) => setForm({ ...form, inputs: { ...form.inputs, [k]: e.currentTarget.value } })}
                      />
                    </label>
                  ))}
                <span class="btns">
                  <Button variant="primary" size="sm" type="submit">
                    Run {w.name}
                  </Button>
                  <Button variant="quiet" size="sm" onClick={() => setForm(null)}>
                    Cancel
                  </Button>
                </span>
              </form>
            )}
            {open === w.name && d && (
              <div style="display:flex;flex-direction:column;gap:8px">
                {d.live && (
                  <div aria-label="Running now" aria-live="polite">
                    <SectionHeader as="h3" title="Running now" />
                    <Results steps={d.live.steps} />
                  </div>
                )}
                <SectionHeader as="h3" title="Steps" />
                <Steps steps={d.info.steps ?? []} />
                <SectionHeader as="h3" title="Runs" />
                {!d.history.length && <p class="t3">No runs yet.</p>}
                {d.history.map((r) => (
                  <Collapsible trigger={runHead(r)}>
                    {r.outputs && Object.keys(r.outputs).length > 0 && (
                      <p class="hint">
                        outputs:{" "}
                        {Object.entries(r.outputs)
                          .map(([k, v]) => `${k}=${v}`)
                          .join(", ")}
                      </p>
                    )}
                    <Results steps={r.steps} />
                  </Collapsible>
                ))}
                {edit === null ? (
                  <span class="btns">
                    <Button size="sm" onClick={() => setEdit(d.source)}>
                      Edit
                    </Button>
                  </span>
                ) : (
                  <div style="display:flex;flex-direction:column;gap:6px">
                    <Textarea
                      aria-label={`Edit ${w.name}`}
                      invalid={!!check}
                      rows={18}
                      spellcheck={false}
                      style="font-family:var(--sph-font-mono);width:100%"
                      value={edit}
                      onInput={(e) => setEdit(e.currentTarget.value)}
                    />
                    <Notice variant={check ? "danger" : "success"}>{check || "Valid."}</Notice>
                    <span class="btns">
                      <Button
                        variant="primary"
                        size="sm"
                        disabled={!!check}
                        onClick={() =>
                          act(async () => {
                            await saveWorkflow(w.name, edit);
                            setEdit(null);
                          })
                        }
                      >
                        {w.schedules?.length ? "Save (turns its schedules off)" : "Save"}
                      </Button>
                      <Button variant="quiet" size="sm" onClick={() => setEdit(null)}>
                        Cancel
                      </Button>
                    </span>
                  </div>
                )}
              </div>
            )}
          </div>
        );
      })}
    </div>
  );
}
