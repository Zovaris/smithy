// The model of an agent: what the agent reports, searched by name or id, or the name as typed.
import { useEffect, useState } from "preact/hooks";
import { Btn, I, Pop } from "../../kit/kit";
import { loadModels, modelRows, modelShown, type ModelList, type Ready } from "../../lib/setup";
import { why } from "./parts";

export function ModelPick({
  agent,
  value,
  onChange,
  label,
}: {
  agent: Ready;
  value: string;
  onChange: (m: string) => void;
  label: string;
}) {
  const [list, setList] = useState<ModelList | null>(null);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState("");
  const fetch = (refresh: boolean) => {
    setBusy(true);
    setErr("");
    loadModels(agent.name, refresh)
      .then((l) => (setList(l), setErr(l.error ?? "")))
      .catch((e) => setErr(why(e)))
      .finally(() => setBusy(false));
  };
  useEffect(() => (setList(null), fetch(false)), [agent.name]);
  const rows = modelRows(list, q, agent.kind);
  const pick = (id: string) => (onChange(id), setQ(""), setOpen(false));
  const keys = (e: KeyboardEvent) => {
    const all = [...(e.currentTarget as HTMLElement).querySelectorAll<HTMLElement>(".opt")];
    const at = all.indexOf(document.activeElement as HTMLElement);
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      all[(at + (e.key === "ArrowDown" ? 1 : all.length - 1)) % all.length]?.focus();
    }
  };
  return (
    <span class="an" onKeyDown={keys}>
      <button
        type="button"
        class="sel"
        aria-label={label}
        aria-haspopup="listbox"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        <span class="cut">{modelShown(list, value, agent.kind) || "Pick a model"}</span>
        <I n="chev" z={14} />
      </button>
      <Pop open={open} close={() => setOpen(false)} at="end" w={340} cls="menu set-models">
        <input
          class="inp"
          aria-label={"Search models for " + label}
          placeholder="Search or type a name"
          ref={(e) => void (e && open && setTimeout(() => e.focus(), 30))}
          value={q}
          spellcheck={false}
          onInput={(e) => setQ(e.currentTarget.value)}
          onKeyDown={(e) => e.key === "Enter" && rows[0] && (e.preventDefault(), pick(rows[0].id))}
        />
        <div class="set-modellist" role="listbox">
          {rows.map((r, i) => (
            <>
              {r.group && r.group !== rows[i - 1]?.group && <h3>{r.group}</h3>}
              <button type="button" class="opt" role="option" aria-selected={r.id === value} onClick={() => pick(r.id)}>
                <span class="tx">
                  <b>{r.label}</b>
                  {(r.hint || r.isDefault) && (
                    <span class="d">{[r.isDefault ? "default" : "", r.hint].filter(Boolean).join(", ")}</span>
                  )}
                </span>
                {r.id === value && <I n="check" z={15} />}
              </button>
            </>
          ))}
          {!rows.length && <p class="set-none">{busy ? "Asking the agent" : "Type a model name"}</p>}
        </div>
        <div class="set-modelfoot">
          <span class="t3">{err || (list ? `${list.models.length} from ${list.source}` : "Asking the agent")}</span>
          <Btn s k="g" i="turn" load={busy} on={() => fetch(true)}>
            Refresh
          </Btn>
        </div>
      </Pop>
    </span>
  );
}
