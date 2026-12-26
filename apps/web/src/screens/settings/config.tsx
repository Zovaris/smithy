// A config key as a row: its label, one line of help and the control its kind asks for. Every change
// is saved at once; Reset puts a key back to its default.
import { useEffect, useState } from "preact/hooks";
import { Btn, I, Switch } from "../../kit/kit";
import { setSetting, unsetSetting } from "../../lib/actions";
import { onValue, type SettingRow } from "../../lib/parity";
import {
  advancedShown,
  type Boxed,
  closed,
  controlFor,
  help,
  plainHelp,
  rowId,
  showAdvanced,
  titleOf,
  unitOf,
  vocabOf,
} from "../../lib/settingsnav";
import { freeOf, word } from "../../lib/settingwords";
import { loadServices } from "../../lib/services";
import { keepVoice, voices } from "../../lib/voice";
import { stillOf } from "../../lib/theme";
import type { Ready } from "../../lib/setup";
import { agentName } from "../../lib/store";
import { ModelPick } from "./modelpick";
import { Num, Pick, say, SRow, Tags, Txt, why, type Option } from "./parts";

export type Ctx = { agents: Ready[]; rows: SettingRow[]; saved: () => unknown };

const list = (v: string) =>
  v
    .split(",")
    .map((x) => x.trim())
    .filter(Boolean);

function options(r: SettingRow): Option[] {
  const o: Option[] = (r.options ?? []).map((x) => [x, word(r.key, x)]);
  return r.default && !r.options?.includes(r.default) ? [["", word(r.key, r.default) + " (default)"], ...o] : o;
}

function agentOptions(r: SettingRow, agents: Ready[]): Option[] {
  const o: Option[] = [
    ["", "Default"],
    ...agents.filter((a) => a.ready).map((a): Option => [a.name, agentName(a.name)]),
  ];
  if (r.key === "auto.agent") o.push(["pool", "Any account in the pool"]);
  if (r.value && !o.some((x) => x[0] === r.value)) o.push([r.value, r.value]);
  return o;
}

const STEPS = ["100k", "200k", "300k", "400k", "500k", "600k", "700k", "800k", "900k", "1000k"];

/** Free is a menu of the usual values, and a field for one of your own. */
function Free({
  v,
  of,
  set,
  label,
  placeholder,
}: {
  v: string;
  of: Option[];
  set: (v: string) => void;
  label: string;
  placeholder: string;
}) {
  const [custom, setCustom] = useState(false);
  const all: Option[] = [...of, ...(of.some((o) => o[0] === v) ? [] : ([[v, v]] as Option[])), ["custom", "Custom"]];
  if (custom) return <Txt v="" label={label} placeholder={placeholder} set={(x) => (setCustom(false), x && set(x))} />;
  return <Pick menu v={v} of={all} label={label} set={(x) => (x === "custom" ? setCustom(true) : set(x))} />;
}

const Limit = ({ v, set, label, own }: { v: string; set: (v: string) => void; label: string; own?: boolean }) => (
  <Free
    v={v}
    set={set}
    label={label}
    placeholder="Such as 250k"
    of={[...(own ? [] : ([["", "The model's own"]] as Option[])), ...STEPS.map((x): Option => [x, x])]}
  />
);

// context.limit_providers and context.limit_models are name=size lists: a size per name.
function LimitMap({
  v,
  set,
  label,
  what,
  names,
}: {
  v: string;
  set: (v: string) => void;
  label: string;
  what: string;
  names: string[];
}) {
  const entries = list(v)
    .map((x) => x.split("=").map((y) => y.trim()))
    .filter((x) => x.length === 2 && x[0] && x[1]);
  const [name, setName] = useState("");
  const save = (es: string[][]) => set(es.map((x) => x[0] + "=" + x[1]).join(","));
  return (
    <div class="set-map">
      {entries.map(([n, size]) => (
        <div key={n}>
          <code>{n}</code>
          <Limit
            own
            v={size}
            label={label + " " + n}
            set={(x) => save(entries.map((e) => (e[0] === n ? [n, x] : e)))}
          />
          <button
            type="button"
            class="ib s"
            aria-label={"Remove " + n}
            onClick={() => save(entries.filter((e) => e[0] !== n))}
          >
            <I n="x" z={15} />
          </button>
        </div>
      ))}
      <form
        onSubmit={(e) => {
          e.preventDefault();
          const n = name.trim();
          if (n && !entries.some((x) => x[0] === n)) save([...entries, [n, "200k"]]);
          setName("");
        }}
      >
        <input
          class="inp"
          aria-label={"Add a " + what + " to " + label}
          placeholder={names.length ? "Add " + names.slice(0, 2).join(", ") : "Add a " + what}
          value={name}
          spellcheck={false}
          onInput={(e) => setName(e.currentTarget.value)}
        />
        {name.trim() && (
          <button type="submit" class="btn">
            Add
          </button>
        )}
      </form>
    </div>
  );
}

// ui.voice is one of the voices this browser has; the list arrives after the page.
function Voice({ v, set }: { v: string; set: (v: string) => void }) {
  const [all, setAll] = useState<SpeechSynthesisVoice[]>([]);
  useEffect(() => void (typeof speechSynthesis !== "undefined" && voices().then(setAll)), []);
  const lang = navigator.language.split("-")[0];
  const mine = (x: SpeechSynthesisVoice) => (x.lang.split(/[-_]/)[0] === lang ? 0 : 1);
  const of: Option[] = [...all]
    .sort((a, b) => mine(a) - mine(b) || a.name.localeCompare(b.name))
    .map((x) => [x.name, `${x.name} (${x.lang})`]);
  if (v && !of.some((o) => o[0] === v)) of.unshift([v, v + ", not on this device"]);
  return (
    <Pick
      menu
      v={v}
      of={[["", "System default"], ...of]}
      label="Read-aloud voice"
      set={(x) => (keepVoice(x), set(x))}
    />
  );
}

const limits = ({ min, max, zero }: SettingRow) => ({ min, max, zero });

// after is what a key changes elsewhere in the app once it is saved.
const after = (key: string, v: string) => {
  if (key === "tend.daemon" || key === "auto.enabled") void loadServices();
  if (key === "ui.reduce_motion") stillOf({ settings: [{ key, value: v }] });
};

export function ConfigRow({ r, ctx }: { r: SettingRow; ctx: Ctx }) {
  const [v, setV] = useState(r.value);
  useEffect(() => setV(r.value), [r.value]);
  const c = controlFor(r);
  const title = titleOf(r);
  const said = (x: string) => (c === "multi" ? list(x) : [x]).map((y) => word(r.key, y)).join(", ");
  const save = async (x: string) => {
    const was = v;
    setV(x);
    try {
      await (x === "" && r.src === "user" ? unsetSetting(r.key) : setSetting(r.key, x));
      after(r.key, x);
    } catch (e) {
      setV(was);
      say("error: " + why(e) + ". " + title + " is back to " + (was ? said(was) : "its default"));
    }
    ctx.saved();
  };
  const reset = () =>
    unsetSetting(r.key).then(
      () => (after(r.key, r.default), ctx.saved()),
      (e) => say("error: " + why(e)),
    );
  const agent = () => {
    const a =
      ctx.rows.find((x) => x.key === "session.agent")?.value ||
      ctx.agents.find((x) => x.ready && x.kind === "cli")?.name;
    return ctx.agents.find((x) => x.name === a);
  };
  let el;
  if (r.key === "ui.voice") el = <Voice v={v} set={save} />;
  else if (c === "toggle")
    el = (
      <Switch
        label={title}
        on={(v || r.default) === onValue(r)}
        set={(on) => void save(on ? onValue(r) : r.kind === "enum" ? "off" : "false")}
      />
    );
  else if (c === "select")
    el = <Pick v={v || (r.options?.includes(r.default) ? r.default : "")} of={options(r)} set={save} label={title} />;
  else if (c === "agent") el = <Pick menu v={v} of={agentOptions(r, ctx.agents)} set={save} label={title} />;
  else if (c === "multi" || c === "list")
    el = (
      <Tags
        v={list(v || r.default)}
        options={vocabOf(r.key)}
        word={(x) => word(r.key, x)}
        keep={!!r.default}
        label={title}
        set={(x) => void save(x.join(","))}
      />
    );
  else if (c === "free")
    el = (
      <Free
        v={v || r.default}
        of={freeOf(r.key)!.map((x) => [x, word(r.key, x)])}
        set={save}
        label={title}
        placeholder={r.key.endsWith("model") ? "Such as claude:haiku" : "Such as " + freeOf(r.key)!.at(-1)}
      />
    );
  else if (c === "ctxlimit") el = <Limit v={v} set={save} label={title} />;
  else if (c === "ctxmap") {
    const model = r.key === "context.limit_models";
    el = (
      <LimitMap
        v={v}
        set={save}
        label={title}
        what={model ? "model" : "provider"}
        names={model ? [] : ctx.agents.map((a) => a.name)}
      />
    );
  } else if (c === "secret")
    el = (
      <a class="btn" href="#/setup/keys">
        <I n="key" z={16} />
        {r.value ? "Set, change it in Keys" : "Set it in Keys"}
      </a>
    );
  else if (c === "model" && agent()) el = <ModelPick agent={agent()!} value={v} onChange={save} label={title} />;
  else if (c === "number")
    el = <Num v={v} placeholder={r.default} set={save} label={title} unit={unitOf(r)} {...limits(r)} />;
  else el = <Txt v={v} placeholder={r.default} set={save} label={title} />;
  return (
    <SRow
      id={rowId(r.key)}
      t={title}
      d={
        <>
          {plainHelp(r.key) ?? help(r.meaning, c === "toggle")}
          {r.src !== "default" && r.src !== "unset" && r.src !== "user" && ` Set by the ${r.src}.`}
        </>
      }
      reset={r.src === "user" ? reset : undefined}
      resetTo={said(r.default)}
      wide={c === "ctxmap"}
    >
      {el}
    </SRow>
  );
}

// ConfigBoxes is a section's config keys, one Box per part, the rarely changed ones behind one button.
// open shows them when a search lands on one. extra puts a panel's own rows under a part's keys. A part
// with nothing set yet may wait as one line, or not show at all (settingsnav closed).
export function ConfigBoxes({
  parts,
  ctx,
  open,
  extra = {},
}: {
  parts: Boxed[];
  ctx: Ctx;
  open?: boolean;
  extra?: Record<string, preact.ComponentChildren>;
}) {
  const [unfolded, unfold] = useState<string[]>([]);
  const [adv, setAdv] = useState(advancedShown);
  const on = adv || !!open;
  const n = parts.reduce((a, p) => a + p.more.length, 0);
  return (
    <>
      {parts.map((p) => {
        const rows = [...p.rows, ...(on ? p.more : [])];
        if (!rows.length && !extra[p.label]) return null;
        const shut = closed(p) && !open && !unfolded.includes(p.label);
        if (shut && !p.fold) return null;
        return (
          <section class="box" key={p.label}>
            <h2>
              {p.label}
              {p.about && !shut && (
                <>
                  <span class="sp" />
                  <span class="set-note">{p.about}</span>
                </>
              )}
            </h2>
            <div>
              {shut ? (
                <div class="set2">
                  <div class="tx">
                    <span class="d">{p.fold}</span>
                  </div>
                  <Btn label={"Set up " + p.label} on={() => unfold([...unfolded, p.label])}>
                    Set up
                  </Btn>
                </div>
              ) : (
                <>
                  {rows.map((r) => (
                    <ConfigRow key={r.key} r={r} ctx={ctx} />
                  ))}
                  {extra[p.label]}
                </>
              )}
            </div>
          </section>
        );
      })}
      {n > 0 && (
        <button type="button" class="btn g adv" aria-expanded={on} onClick={() => (showAdvanced(!on), setAdv(!on))}>
          <I n={on ? "eye" : "plus"} z={15} />
          {on ? "Hide advanced" : `Show ${n} advanced ${n === 1 ? "setting" : "settings"}`}
        </button>
      )}
    </>
  );
}
