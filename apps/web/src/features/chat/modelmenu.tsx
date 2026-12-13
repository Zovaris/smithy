import { IconButton } from "@zovaris/sephiro/icon-button";
import { SegmentedControl } from "@zovaris/sephiro/segmented-control";
import "@zovaris/sephiro/css/icon-button.css";
import "@zovaris/sephiro/css/segmented-control.css";
import { useEffect, useRef, useState } from "preact/hooks";
import { G } from "../../components/glyphs";
import { loadModels, modelRows, type ModelList } from "../../lib/setup";
import "./modelmenu.css";

// provider is a row's muted provider: its group, else the id's prefix before "/".
const provider = (id: string, group?: string) => group ?? (id.includes("/") ? id.slice(0, id.indexOf("/")) : "");

// ModelMenu is the model picker's panel (a popover's body): a search field with Refresh beside
// it, the models grouped by provider (name, provider muted, a check on the current one, the id
// in the tooltip), and effort as one compact segmented row when the agent takes one. A pick
// applies at once. Arrows move, Enter picks; the popover closes on Esc.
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
  const [sel, setSel] = useState(0);
  const box = useRef<HTMLUListElement>(null);
  const fetch = (refresh: boolean) => {
    setBusy(true);
    setErr("");
    loadModels(agent, refresh)
      .then(
        (l) => (setList(l), setErr(l.error ?? "")),
        (e) => setErr(String(e.message ?? e)),
      )
      .finally(() => setBusy(false));
  };
  useEffect(() => fetch(false), [agent]);
  const rows = modelRows(list, q, kind);
  useEffect(() => box.current?.querySelector(".on")?.scrollIntoView({ block: "nearest" }), [sel]);
  const key = (e: KeyboardEvent) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      setSel(Math.max(0, Math.min(rows.length - 1, sel + (e.key === "ArrowDown" ? 1 : -1))));
    } else if (e.key === "Enter" && rows[sel]) {
      e.preventDefault();
      onModel(rows[sel].id);
    }
  };
  return (
    <div class="mm">
      <div class="mm-head">
        <input
          class="mm-q"
          type="text"
          aria-label="Search models"
          placeholder="Search models"
          autoFocus
          value={q}
          spellcheck={false}
          autoComplete="off"
          aria-controls="mm-list"
          onInput={(e) => (setQ(e.currentTarget.value), setSel(0))}
          onKeyDown={key}
        />
        <IconButton
          className={busy ? "busy" : undefined}
          label="Refresh models"
          title="Ask the agent for its models again"
          onClick={() => fetch(true)}
          icon={<G n="refresh" />}
        />
      </div>
      <ul id="mm-list" role="listbox" aria-label="Models" class="mm-list" ref={box}>
        {rows.flatMap((r, i) => {
          const p = provider(r.id, r.group);
          const head =
            p && p !== provider(rows[i - 1]?.id ?? "", rows[i - 1]?.group)
              ? [
                  <li role="presentation" class="mm-grp">
                    {p}
                  </li>,
                ]
              : [];
          return [
            ...head,
            <li
              role="option"
              aria-selected={r.id === model}
              class={i === sel ? "on" : undefined}
              title={r.id || r.hint}
              onMouseDown={(e) => (e.preventDefault(), onModel(r.id))}
              onMouseEnter={() => setSel(i)}
            >
              <span class="n">{r.label.replace(p + "/", "")}</span>
              {r.isDefault && <span class="t3">default</span>}
              <span class="sp" />
              {r.id === model && <G n="check" />}
            </li>,
          ];
        })}
        {!rows.length && <li class="t3 mm-none">{busy ? "Asking the agent…" : "Type a model name"}</li>}
      </ul>
      {err && (
        <p class="mm-err" title={err}>
          {err}
        </p>
      )}
      {!!efforts.length && (
        <div class="mm-eff">
          <span class="t3">Effort</span>
          <SegmentedControl
            size="sm"
            density="compact"
            ariaLabel="Reasoning effort"
            value={effort}
            onValueChange={onEffort}
            options={efforts.map((e) => ({ value: e, label: e || "default" }))}
          />
        </div>
      )}
    </div>
  );
}
