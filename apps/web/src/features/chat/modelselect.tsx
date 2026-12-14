import { FieldMessage } from "@zovaris/sephiro/field-message";
import { Button } from "@zovaris/sephiro/button";
import "@zovaris/sephiro/css/field-message.css";
import "@zovaris/sephiro/css/button.css";
import "./modelselect.css";
import { useEffect, useRef, useState } from "preact/hooks";
import { loadModels, modelRows, modelShown, type ModelList, type Ready } from "../../lib/setup";

// ModelSelect is the Model field: a searchable list of what the agent reports by display name
// with the id beside it, its default first, and Other (the typed text) only when nothing matches.
export function ModelSelect({
  agent,
  value,
  onChange,
  id = "model",
  label,
}: {
  agent: Ready;
  value: string;
  onChange: (m: string) => void;
  id?: string;
  label?: string;
}) {
  const [list, setList] = useState<ModelList | null>(null);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState("");
  const [sel, setSel] = useState(0);
  const box = useRef<HTMLDivElement>(null);

  const fetch = (refresh: boolean) => {
    setBusy(true);
    setErr("");
    loadModels(agent.name, refresh)
      .then((l) => {
        setList(l);
        setErr(l.error ?? "");
      })
      .catch((e) => setErr(String(e.message ?? e)))
      .finally(() => setBusy(false));
  };
  useEffect(() => {
    setList(null);
    fetch(false);
  }, [agent.name]);
  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => !box.current?.contains(e.target as Node) && setOpen(false);
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);

  const rows = modelRows(list, q, agent.kind);
  const pick = (i: number) => {
    const r = rows[i];
    if (!r) return;
    onChange(r.id);
    setQ("");
    setOpen(false);
  };
  const shown = modelShown(list, value, agent.kind);
  const key = (e: KeyboardEvent) => {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setOpen(true);
      setSel(Math.min(sel + 1, rows.length - 1));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setSel(Math.max(sel - 1, 0));
    } else if (e.key === "Enter" && open) {
      e.preventDefault();
      pick(sel);
    } else if (e.key === "Escape") setOpen(false);
  };

  return (
    <div class="msel" ref={box}>
      <input
        id={id}
        role="combobox"
        aria-label={label}
        aria-expanded={open}
        aria-controls={id + "-list"}
        aria-autocomplete="list"
        value={open ? q : shown}
        placeholder={agent.kind === "api" ? "pick a model" : "agent default"}
        onFocus={() => (setOpen(true), setQ(""), setSel(0))}
        onInput={(e) => (setQ(e.currentTarget.value), setSel(0), setOpen(true))}
        onKeyDown={key}
        spellcheck={false}
        autoComplete="off"
      />
      <Button
        variant="secondary"
        size="sm"
        className="refresh"
        title="Ask the agent for its models again"
        loading={busy}
        onClick={() => fetch(true)}
      >
        Refresh models
      </Button>
      {open && (
        <ul id={id + "-list"} role="listbox" class="msel-list">
          {rows.flatMap((r, i) => [
            ...(r.group && r.group !== rows[i - 1]?.group
              ? [
                  <li
                    key={"g:" + r.group}
                    class="t3 grp"
                    role="presentation"
                    style={{ cursor: "default", paddingTop: 8 }}
                  >
                    {r.group}
                  </li>,
                ]
              : []),
            <li
              key={r.id}
              role="option"
              aria-selected={i === sel}
              class={(i === sel ? "on" : "") + (r.other ? " other" : "")}
              onMouseDown={(e) => (e.preventDefault(), pick(i))}
              onMouseEnter={() => setSel(i)}
            >
              <span class={r.label === r.id ? "mono" : undefined}>{r.label}</span>
              {r.isDefault && <span class="def">default</span>}
              <span class="sp" />
              <span class="t3">{r.hint}</span>
            </li>,
          ])}
          {!rows.length && <li class="t3">{busy ? "Asking the agent…" : "Type a model name"}</li>}
          <li class="t3 src" aria-hidden="true">
            {busy && !list
              ? "Asking " + agent.name + " for its models…"
              : list
                ? list.models.length + " from " + list.source
                : ""}
          </li>
        </ul>
      )}
      {err && (
        <FieldMessage className="msel-err" variant="error" title={err}>
          {err}
        </FieldMessage>
      )}
    </div>
  );
}
