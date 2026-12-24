// The model picker, what a chip on the composer opens: search, the agent's models by provider, and the
// effort when the agent takes one. A pick applies at once.
import { useEffect, useRef, useState } from "preact/hooks";
import { Btn, I, Pop, Seg } from "../../kit/kit";
import { setSessionModel } from "../../lib/actions";
import { notifyError } from "../../lib/notify";
import { effortMax, effortOptions, modelEditable } from "../../lib/parity";
import { loadModels, type ModelList, modelRows } from "../../lib/setup";
import { agentName, type Sess, sessionModel } from "../../lib/store";
import "./modelmenu.css";

// provider is a model's group, else what its id has before "/".
const provider = (id: string, group?: string) => group ?? (id.includes("/") ? id.slice(0, id.indexOf("/")) : "");
const DEFAULT = "default";

export function ModelMenu({
  agent,
  kind = "cli",
  model,
  efforts,
  effort,
  onModel,
  onEffort,
}: {
  agent: string;
  kind?: "cli" | "api";
  model: string;
  efforts: string[];
  effort: string;
  onModel: (m: string) => void;
  onEffort: (e: string) => void;
}) {
  const [list, setList] = useState<ModelList | null>(null);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const [q, setQ] = useState("");
  const [sel, setSel] = useState(-1);
  const box = useRef<HTMLDivElement>(null);
  const field = useRef<HTMLInputElement>(null);
  useEffect(() => void (matchMedia("(pointer: coarse)").matches || field.current?.focus({ preventScroll: true })), []);
  const fetch = (again: boolean) => {
    setBusy(true);
    setErr("");
    loadModels(agent, again)
      .then(
        (l) => (setList(l), setErr(l.error ?? "")),
        (e) => setErr(String(e.message ?? e)),
      )
      .finally(() => setBusy(false));
  };
  useEffect(() => fetch(false), [agent]);
  const rows = modelRows(list, q, kind);
  const at = sel < 0 ? (q ? 0 : rows.findIndex((r) => r.id === model)) : Math.min(sel, rows.length - 1);
  useEffect(() => box.current?.querySelector(".on")?.scrollIntoView({ block: "nearest" }), [at, rows.length]);
  return (
    <div class="mdl">
      <div class="mdl-h">
        <label class="srch">
          <I n="search" z={15} />
          <input
            placeholder="Search a model"
            aria-label="Search a model"
            ref={field}
            value={q}
            spellcheck={false}
            autoComplete="off"
            onInput={(e) => (setQ(e.currentTarget.value), setSel(-1))}
            onKeyDown={(e) => {
              if (e.key === "ArrowDown" || e.key === "ArrowUp") {
                e.preventDefault();
                setSel(Math.max(0, Math.min(rows.length - 1, at + (e.key === "ArrowDown" ? 1 : -1))));
              } else if (e.key === "Enter" && rows[at]) {
                e.preventDefault();
                onModel(rows[at].id);
              }
            }}
          />
        </label>
        <Btn k="g" i="turn" load={busy} label="Ask the agent for its models again" on={() => fetch(true)} />
      </div>
      <div class="mdl-l" role="listbox" aria-label="Models" ref={box}>
        {rows.map((r, i) => {
          const p = provider(r.id, r.group);
          return (
            <>
              {p && p !== provider(rows[i - 1]?.id ?? "", rows[i - 1]?.group) && <h3 role="presentation">{p}</h3>}
              <button
                type="button"
                class={i === at ? "opt on" : "opt"}
                role="option"
                aria-selected={r.id === model}
                title={r.id || r.hint}
                onClick={() => onModel(r.id)}
              >
                <b class="cut">{r.id ? r.label.replace(p + "/", "") : "The usual one"}</b>
                {r.isDefault && <span class="t3">default</span>}
                {r.id === model && <I n="check" z={15} />}
              </button>
            </>
          );
        })}
        {!rows.length && <p class="nil">{busy ? "Asking the agent" : "Write the name of a model"}</p>}
      </div>
      {err && <p class="mdl-e">{err}</p>}
      {!!efforts.length && (
        <div class="mdl-f">
          <h3>Effort</h3>
          <Seg
            v={effort || DEFAULT}
            of={efforts.map((e) => e || DEFAULT)}
            set={(e) => onEffort(e === DEFAULT ? "" : e)}
          />
        </div>
      )}
    </div>
  );
}

/** ModelChip is an open session's model and effort for its next turns. An API session's model is part of its agent. */
export function ModelChip({
  s,
  ran,
  open,
  setOpen,
  onTop,
}: {
  s: Sess;
  // ran is the model the agent said it runs, shown when you picked none.
  ran?: string;
  open: boolean;
  setOpen: (o: boolean) => void;
  onTop?: () => void;
}) {
  const [was, setWas] = useState<{ model: string; effort: string }>();
  const model = was?.model ?? s.model ?? "";
  const effort = was?.effort ?? s.effort ?? "";
  const efforts = effortOptions(s.agent);
  // The pick shows at once; the session's own event then says the same.
  useEffect(() => setWas(undefined), [s.model, s.effort]);
  const save = (m: string, e: string) => {
    setWas({ model: m, effort: e });
    setSessionModel(s.id, m, efforts.length ? e : "").then(
      () => efforts.length && e === effortMax() && e !== effort && onTop?.(),
      (x) => (setWas(undefined), void notifyError("Could not change the model", x)),
    );
  };
  const agent = s.agent.replace(/^acp:/, "");
  return (
    <span class="an">
      <button
        type="button"
        class="ch mdl-c"
        aria-haspopup="dialog"
        aria-expanded={open}
        title={`${agentName(s.agent)}, model and effort`}
        onClick={() => setOpen(!open)}
      >
        <span class="cut">{sessionModel(s.agent, model) || ran || agentName(s.agent)}</span>
        {effort && <span class="t3">{effort}</span>}
      </button>
      <Pop open={open} close={() => setOpen(false)} at="start" w={320} cls="up">
        {modelEditable(s.agent) ? (
          <ModelMenu
            agent={agent}
            model={model}
            efforts={efforts}
            effort={effort}
            onModel={(m) => (save(m, effort), setOpen(false))}
            onEffort={(e) => save(model, e)}
          />
        ) : (
          <p class="nil">The model of an API session is part of its agent.</p>
        )}
      </Pop>
    </span>
  );
}
