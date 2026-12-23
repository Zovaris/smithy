// The Settings sections the TUI reaches with /set, /keys, /serve, /doctor, /prompt and /theme
// (/connect and /servers are ./servers): every config key with a typed control, stored API keys, serve, doctor and the
// color theme. Setup shows one section at a time.
import { Button } from "@zovaris/sephiro/button";
import { IconButton } from "@zovaris/sephiro/icon-button";
import "@zovaris/sephiro/css/icon-button.css";
import { Combobox } from "@zovaris/sephiro/combobox";
import { Input } from "@zovaris/sephiro/input";
import { PasswordField } from "@zovaris/sephiro/password-field";
import { SegmentedControl } from "@zovaris/sephiro/segmented-control";
import { Select } from "@zovaris/sephiro/select";
import { Slider } from "@zovaris/sephiro/slider";
import { SettingsList } from "@zovaris/sephiro/settings-list";
import { Toggle } from "@zovaris/sephiro/toggle";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/combobox.css";
import "@zovaris/sephiro/css/input.css";
import "@zovaris/sephiro/css/password-field.css";
import "@zovaris/sephiro/css/segmented-control.css";
import "@zovaris/sephiro/css/select.css";
import "@zovaris/sephiro/css/settings-list.css";
import "@zovaris/sephiro/css/slider.css";
import "@zovaris/sephiro/css/toggle.css";
import "../components/switch.css";
import "./settings.css";
import { ART_TITLES, type HomeArt, homeArtFrom, homeArtOf, homeArtValue, isDesktop, keepVis } from "../lib/homeart";
import { type ComponentChildren, Fragment } from "preact";
import { useEffect, useRef, useState } from "preact/hooks";
import { type PushState, pushState, turnOff, turnOn } from "../lib/push";
import {
  connectTest,
  loadChannels,
  removeKey,
  runDoctor,
  setKey,
  setServe,
  setSetting,
  type Settings,
  unsetSetting,
} from "../lib/actions";
import type { ChannelList } from "../lib/api.gen";
import { api } from "../lib/auth";
import { channelFacts, channelState } from "../lib/channels";
import { onOff, type SettingRow } from "../lib/parity";
import { type DoctorRow, doctorRows } from "../lib/doctor";
import { fails, notify } from "../lib/notify";
import { desktopNotify } from "../lib/servers";
import { applyLevel, desktopGlass, levelOf, showGlass, type GlassState } from "../lib/glass";
import { keepVoice, voices } from "../lib/voice";
import {
  advancedShown,
  appearanceParts,
  controlFor,
  partsOf,
  plainHelp,
  showAdvanced,
  slug,
  testLine,
  titleOf,
  vocabOf,
} from "../lib/settingsnav";
import type { Ready } from "../lib/setup";
import { agentName } from "../lib/store";
import { ModelSelect } from "../features/chat/modelselect";
import { LogTable, type LogRow } from "../components/logtable";
import { Loading } from "../components/loading";
import { applyAccent, current, saveAccent, THEMES, type ThemeName, themeOf } from "../lib/theme";
import { swatches } from "../lib/palettes";
import { G } from "../components/glyphs";
import { St } from "../components/ui";
import { type Choice, choice, setChoice } from "../lib/mode";

export const err = (e: unknown) => String((e as Error).message ?? e);

const rowId = (r: SettingRow) => "s-" + r.key.replace(/\W/g, "-");

// options is an enum's list; a default outside it (tasks.commit's ask) is the first option and unsets the key.
function options(r: SettingRow) {
  const o = (r.options ?? []).map((x) => ({ value: x, label: x }));
  return r.default && !r.options?.includes(r.default) ? [{ value: "", label: r.default + " (default)" }, ...o] : o;
}

function agentOptions(r: SettingRow, agents: Ready[]) {
  const o = [
    { value: "", label: "default" },
    ...agents.filter((a) => a.ready).map((a) => ({ value: a.name, label: agentName(a.name) })),
  ];
  if (r.key === "auto.agent") o.push({ value: "pool", label: "pool (any account)" });
  if (r.value && !o.some((x) => x.value === r.value)) o.push({ value: r.value, label: r.value });
  return o;
}

// CTX_STEPS are the context limit sizes offered besides the model's own window and a custom one.
const CTX_STEPS = ["100k", "200k", "300k", "400k", "500k", "600k", "700k", "800k", "900k", "1000k"];

// ContextLimitSelect picks a context limit: the model's own window, a step of 100k, or a custom count.
function ContextLimitSelect({
  id,
  label,
  value,
  onPick,
  noDefault,
}: {
  id: string;
  label: string;
  value: string;
  onPick: (v: string) => void;
  noDefault?: boolean;
}) {
  const [custom, setCustom] = useState(false);
  const [text, setText] = useState("");
  const opts = [
    ...(noDefault ? [] : [{ value: "", label: "model default" }]),
    ...CTX_STEPS.map((x) => ({ value: x, label: x })),
    ...(value && !CTX_STEPS.includes(value) ? [{ value, label: value }] : []),
    { value: "custom", label: "Custom…" },
  ];
  if (custom)
    return (
      <form
        onSubmit={(e) => (e.preventDefault(), setCustom(false), text.trim() && onPick(text.trim()))}
        style="display:flex;gap:6px"
      >
        <Input
          size="sm"
          id={id}
          value={text}
          placeholder="such as 250k"
          aria-label={label}
          onInput={(e) => setText(e.currentTarget.value)}
          spellcheck={false}
        />
        <Button size="sm" type="submit">
          Save
        </Button>
      </form>
    );
  return (
    <Select
      id={id}
      ariaLabel={label}
      value={value}
      options={opts}
      onValueChange={(x) => (x === "custom" ? setCustom(true) : onPick(x))}
      size="sm"
    />
  );
}

// ContextLimitMap edits a name=size list (context.limit_providers, context.limit_models): a size
// selector per entry, a remove button, and a row to add one.
function ContextLimitMap({
  id,
  label,
  value,
  what,
  names,
  onPick,
}: {
  id: string;
  label: string;
  value: string;
  what: string;
  names: string[];
  onPick: (v: string) => void;
}) {
  const entries = value
    .split(",")
    .map((x) => x.split("=").map((y) => y.trim()))
    .filter((x) => x.length === 2 && x[0] && x[1]);
  const [name, setName] = useState("");
  const save = (es: string[][]) => onPick(es.map((x) => x[0] + "=" + x[1]).join(","));
  return (
    <div style="display:flex;flex-direction:column;gap:6px;align-items:flex-end">
      {entries.map(([n, size], i) => (
        <div style="display:flex;gap:6px;align-items:center" key={n}>
          <span class="mono">{n}</span>
          <ContextLimitSelect
            id={id + "-" + i}
            label={label + " " + n}
            value={size}
            noDefault
            onPick={(x) => save(entries.map((e) => (e[0] === n ? [n, x] : e)))}
          />
          <Button size="sm" variant="quiet" onClick={() => save(entries.filter((e) => e[0] !== n))}>
            Remove
          </Button>
        </div>
      ))}
      <form
        onSubmit={(e) => {
          e.preventDefault();
          const n = name.trim();
          if (n && !entries.some((x) => x[0] === n)) save([...entries, [n, "200k"]]);
          setName("");
        }}
        style="display:flex;gap:6px"
      >
        <Input
          size="sm"
          id={id}
          value={name}
          placeholder={names.length ? "add: " + names.slice(0, 2).join(", ") : "add a " + what}
          aria-label={"Add a " + what + " to " + label}
          onInput={(e) => setName(e.currentTarget.value)}
          spellcheck={false}
        />
        {name.trim() && (
          <Button size="sm" type="submit">
            Add
          </Button>
        )}
      </form>
    </div>
  );
}

export type Ctx = { agents: Ready[]; rows: SettingRow[]; onSaved: (msg: string) => void };

// Control is the typed editor of one config key, at the row's right edge; once the user has set it,
// Reset stands in a fixed slot to its left, so the controls of a page keep one edge.
function Control({ r, ctx }: { r: SettingRow; ctx: Ctx }) {
  const [v, setV] = useState(r.value);
  useEffect(() => setV(r.value), [r.value]);
  const c = controlFor(r);
  const { onSaved } = ctx;
  // save writes x; a pick shows it at once (was is what it showed before) and goes back to was,
  // with the error, when the daemon refuses it or cannot be reached.
  const save = (x: string, was?: string) =>
    (x === "" && r.src === "user" ? unsetSetting(r.key) : setSetting(r.key, x)).then(
      () => onSaved(""),
      (e) => {
        if (was !== undefined) setV(was);
        onSaved(
          "error: " + err(e) + (was !== undefined ? "; " + titleOf(r) + " is back to " + (was || "its default") : ""),
        );
      },
    );
  const reset = () =>
    unsetSetting(r.key).then(
      () => onSaved(""),
      (e) => onSaved("error: " + err(e)),
    );
  const id = rowId(r);
  const pick = (x: string) => {
    const was = v;
    setV(x);
    void save(x, was);
  };
  const agentOf = () => {
    const a =
      ctx.rows.find((x) => x.key === "session.agent")?.value ||
      ctx.agents.find((x) => x.ready && x.kind === "cli")?.name;
    return ctx.agents.find((x) => x.name === a);
  };
  let el;
  if (c === "toggle")
    el = (
      <Toggle
        id={id}
        label={titleOf(r)}
        checked={["true", "on"].includes(v || r.default)}
        onCheckedChange={(on) => pick(onOff(r) ? (on ? "on" : "off") : String(on))}
      />
    );
  else if (c === "select")
    el = (
      <Select
        id={id}
        ariaLabel={titleOf(r)}
        value={v || (r.options?.includes(r.default) ? r.default : "")}
        options={options(r)}
        onValueChange={pick}
        size="sm"
      />
    );
  else if (c === "agent")
    el = (
      <Select
        id={id}
        ariaLabel={titleOf(r)}
        value={v}
        options={agentOptions(r, ctx.agents)}
        onValueChange={pick}
        size="sm"
      />
    );
  else if (c === "multi") {
    const vals = (v || r.default)
      .split(",")
      .map((x) => x.trim())
      .filter(Boolean);
    const all = [...new Set([...(vocabOf(r.key) ?? []), ...vals])];
    el = (
      <Combobox
        id={id}
        ariaLabel={titleOf(r)}
        size="sm"
        values={vals}
        options={all.map((x) => ({ value: x, label: x }))}
        placeholder={r.default || "none"}
        onValuesChange={(xs) => pick(xs.join(","))}
      />
    );
  } else if (c === "ctxlimit") el = <ContextLimitSelect id={id} label={titleOf(r)} value={v} onPick={pick} />;
  else if (c === "ctxmap")
    el = (
      <ContextLimitMap
        id={id}
        label={titleOf(r)}
        value={v}
        what={r.key === "context.limit_models" ? "model" : "provider"}
        names={r.key === "context.limit_providers" ? ctx.agents.map((a) => a.name) : []}
        onPick={pick}
      />
    );
  else if (c === "secret") el = <span class="mono t3">{r.value || "unset"} · set it under API keys</span>;
  else if (c === "model" && agentOf())
    el = <ModelSelect agent={agentOf()!} value={v} onChange={pick} id={id} label={titleOf(r)} />;
  else
    el = (
      <form onSubmit={(e) => (e.preventDefault(), save(v))} style="display:flex;gap:6px">
        <Input
          size="sm"
          id={id}
          type={c === "number" ? "number" : "text"}
          value={v}
          placeholder={r.default}
          onInput={(e) => setV(e.currentTarget.value)}
          spellcheck={false}
        />
        {v !== r.value && (
          <Button size="sm" type="submit">
            Save
          </Button>
        )}
      </form>
    );
  return (
    <div class="c">
      <span class="reset-slot">
        {r.src === "user" && (
          <IconButton
            variant="ghost"
            size="sm"
            className="reset"
            label={`Reset to default (${r.default || "unset"})`}
            title={`Reset to default (${r.default || "unset"})`}
            onClick={reset}
            icon={
              <svg class="i sm" viewBox="0 0 24 24" aria-hidden="true">
                <path d="M3 12a9 9 0 1 0 3-6.7L3 8M3 3v5h5" />
              </svg>
            }
          />
        )}
      </span>
      {el}
    </div>
  );
}

// help is a row's description. A toggle's config text says what "true" does ("true shows ..."); its
// row says what the on state does, in one sentence, and the toggle itself shows the default.
export function help(meaning: string, toggle: boolean): string {
  if (!toggle) return sentence(meaning);
  const off = /^false(?: skips |: driven CLIs don't get )(.+?)\s*(?:\(|;|$)/.exec(meaning);
  if (off) return (meaning.startsWith("false:") ? "Gives driven CLIs " : "Plays ") + off[1] + ".";
  const on = /^true\s+(.+?)\s*(?:;|$)/.exec(meaning);
  return on ? on[1][0].toUpperCase() + on[1].slice(1).replace(/\s*\([^)]*\)\s*$/, "") + "." : sentence(meaning);
}

// sentence writes the daemon's text (lower case, no full stop) as a sentence.
const sentence = (t: string) => (t ? t[0].toUpperCase() + t.slice(1) + (/[.!?:…)]$/.test(t) ? "" : ".") : t);

// ConfigRows is one group of config keys. Keys show on a filtered list only: a name to search for, not clutter.
export function ConfigRows({ id, rows, ctx }: { id: string; rows: SettingRow[]; ctx: Ctx }) {
  if (!rows.length) return null;
  return (
    <SettingsList
      id={"set-" + id}
      groups={[
        {
          id,
          items: rows.map((r) => ({
            id: r.key,
            label: (
              <label for={rowId(r)}>
                {titleOf(r)}
                {r.src === "user" && <span class="mod" title="Modified from its default" aria-label="modified" />}
                {r.src !== "default" && r.src !== "unset" && r.src !== "user" && <span class="t3"> · {r.src}</span>}
              </label>
            ),
            configKey: id === "filter" ? r.key : undefined,
            description: (
              <span class="desc" title={r.meaning + (r.default ? " (default: " + r.default + ")" : "")}>
                {plainHelp(r.key) ?? help(r.meaning, controlFor(r) === "toggle")}
              </span>
            ),
            control: <Control key={r.key} r={r} ctx={ctx} />,
          })),
        },
      ]}
    />
  );
}

// PartedRows is a page's config keys under its labels (settingsnav's partsOf), the rarely changed
// ones behind one "Show advanced" at the bottom; a page without parts is one list.
// after puts a panel's own rows under a part's keys (the guard's suggested hosts under Guard).
export function PartedRows({
  id,
  rows,
  ctx,
  after = {},
}: {
  id: string;
  rows: SettingRow[];
  ctx: Ctx;
  after?: Record<string, ComponentChildren>;
}) {
  const [adv, setAdv] = useState(advancedShown);
  const parts = partsOf(id, rows);
  if (!parts) return <ConfigRows id={id} rows={rows} ctx={ctx} />;
  const more = parts.filter((p) => p.more.length);
  const n = more.reduce((a, p) => a + p.more.length, 0);
  const flip = () => (showAdvanced(!adv), setAdv(!adv));
  const part = (label: string, rs: SettingRow[], tag: string) => (
    <>
      <h4 class="set-h">{label}</h4>
      <ConfigRows id={id + "-" + tag + slug(label)} rows={rs} ctx={ctx} />
    </>
  );
  return (
    <div class="set-rows" id={"set-" + id}>
      {parts
        .filter((p) => p.rows.length)
        .map((p) => (
          <>
            {part(p.label, p.rows, "")}
            {after[p.label]}
          </>
        ))}
      {!!n && (
        <div class="set-adv">
          <Button variant="quiet" size="sm" aria-expanded={adv} aria-controls={"set-" + id + "-adv"} onClick={flip}>
            {adv ? "Hide advanced" : "Show advanced"}
          </Button>
          <span class="t3 small">
            {n} rarely changed {n === 1 ? "setting" : "settings"}
          </span>
        </div>
      )}
      {adv && <div id={"set-" + id + "-adv"}>{more.map((p) => part(p.label, p.more, "adv-"))}</div>}
    </div>
  );
}

const KEY_SERVICES = [
  "anthropic",
  "openai",
  "openrouter",
  "deepseek",
  "gemini",
  "linear",
  "telegram",
  "slack",
  "discord",
];

// Keys are rows like every settings page: a stored key with Remove at the right edge, a service
// with no key yet with Set key (it picks the service in the add row), then the add row itself.
export function Keys({ st, onSaved }: { st: Settings; onSaved: (m: string) => void }) {
  const [svc, setSvc] = useState("anthropic");
  const [other, setOther] = useState("");
  const [key, setK] = useState("");
  const name = (svc === "other" ? other : svc).trim();
  const add = async (e: Event) => {
    e.preventDefault();
    try {
      await setKey(name, key);
      setK("");
      setOther("");
      onSaved("stored the " + name + " key");
    } catch (x) {
      onSaved("error: " + err(x));
    }
  };
  const unset = KEY_SERVICES.filter((x) => !st.keys.some((k) => k.service === x));
  const choose = (x: string) => (
    setSvc(x),
    document.querySelector<HTMLInputElement>("#set-key-add input[type=password]")?.focus()
  );
  return (
    <div class="set-rows" id="set-keys">
      <h4 class="set-h">Stored keys</h4>
      {st.keys.map((k) => (
        <div class="kv">
          <span class="lbl">
            <b class="mono">{k.service}</b>
            <span class="t3 mono">{k.masked}</span>
          </span>
          <Button
            size="sm"
            onClick={() =>
              removeKey(k.service).then(
                () => onSaved("removed the " + k.service + " key"),
                (e) => onSaved("error: " + err(e)),
              )
            }
          >
            Remove
          </Button>
        </div>
      ))}
      {!st.keys.length && <p class="hint set-empty">No API keys stored.</p>}
      <h4 class="set-h">Add a key</h4>
      <form class="kv" id="set-key-add" onSubmit={add}>
        <span class="lbl">
          <b>New key</b>
          <span class="t3">Kept on the daemon's machine and never shown in full again.</span>
        </span>
        <span class="set-key-form">
          <Select
            size="sm"
            ariaLabel="Service"
            value={svc}
            onValueChange={setSvc}
            options={[...KEY_SERVICES.map((x) => ({ value: x, label: x })), { value: "other", label: "Other…" }]}
          />
          {svc === "other" && (
            <Input
              size="sm"
              aria-label="Service name"
              placeholder="service name"
              value={other}
              onInput={(e) => setOther(e.currentTarget.value)}
              spellcheck={false}
            />
          )}
          <PasswordField
            size="sm"
            aria-label="Key"
            placeholder="key"
            value={key}
            onInput={(e) => setK(e.currentTarget.value)}
            autoComplete="off"
          />
          <Button size="sm" type="submit" disabled={!name || !key}>
            Store
          </Button>
        </span>
      </form>
      {unset.map((x) => (
        <div class="kv">
          <span class="lbl">
            <b class="mono">{x}</b>
            <span class="t3">No key stored.</span>
          </span>
          <Button size="sm" onClick={() => choose(x)}>
            Set key
          </Button>
        </div>
      ))}
    </div>
  );
}

// Appearance, as labelled groups of rows: Color (mode, theme), Window (the desktop app's
// translucent bench, the window's keys), Home (the background) and Motion; rows are its config
// keys, each under its group (settingsnav's appearanceParts).
export function Appearance({
  st,
  rows,
  ctx,
  onMsg,
}: {
  st: Settings | null;
  rows: SettingRow[];
  ctx: Ctx;
  onMsg: (m: string) => void;
}) {
  const [theme, setTheme] = useState<ThemeName>(st ? themeOf(st) : "steel");
  useEffect(() => void (st && setTheme(themeOf(st))), [st]);
  const [mode, setMode] = useState(choice);
  const [sw, setSw] = useState<Awaited<ReturnType<typeof swatches>>>({});
  useEffect(() => void swatches(current() === "dark").then(setSw), [mode]);
  const d = desktopGlass(window as Parameters<typeof desktopGlass>[0]);
  const [g, setG] = useState<GlassState | null>(null);
  useEffect(() => void d?.get().then(setG, () => setG(null)), []);
  // A rejected theme (an older daemon) says so once and puts the last one back.
  const pick = (n: ThemeName) => {
    const was = theme;
    setTheme(n);
    saveAccent(api, n).then(
      () => onMsg(""),
      (x) => (setTheme(was), applyAccent(was), onMsg("error: " + err(x))),
    );
  };
  const flip = (on: boolean) =>
    d &&
    g &&
    d
      .set(on)
      .then(
        () => (
          setSetting("ui.transparency", on ? "on" : "off").catch(() => {}),
          d.get().then((n) => (setG(n), showGlass(n.active)))
        ),
        fails("Could not change transparency"),
      );
  const glass = !!d && !!g?.supported;
  const parts = appearanceParts(rows);
  const keys = (label: string) => {
    const part = parts.find((x) => x.label === label)!;
    return <ConfigRows id={"appearance-" + label.toLowerCase()} rows={part.rows} ctx={ctx} />;
  };
  const has = (label: string) => !!parts.find((x) => x.label === label)!.rows.length;
  return (
    <div class="set-rows" id="set-appearance">
      <h4 class="set-h">Color</h4>
      <div class="kv" id="set-mode">
        <span class="lbl">
          <b>Mode</b>
          <span class="t3">System follows the OS as it changes. Saved in this browser only.</span>
        </span>
        <SegmentedControl
          ariaLabel="Mode"
          value={mode}
          onValueChange={(c) => (setChoice(c as Choice), setMode(c as Choice))}
          options={[
            { value: "system", label: "System" },
            { value: "light", label: "Light" },
            { value: "dark", label: "Dark" },
          ]}
        />
      </div>
      <div class="kv" id="set-theme">
        <span class="lbl">
          <b>Theme</b>
          <span class="t3">{THEMES.length} palettes, each light and dark. Shared with the terminal app.</span>
        </span>
        <div class="themes" role="radiogroup" aria-label="Color theme">
          {THEMES.map((t) => {
            const w = sw[t.name];
            return (
              <button
                class="theme"
                role="radio"
                aria-checked={theme === t.name}
                title={t.hint}
                onClick={() => pick(t.name)}
              >
                <i aria-hidden="true">{w && [w.bg, w.text, w.accent].map((c) => <s style={"background:" + c} />)}</i>
                <span>{t.name}</span>
                {theme === t.name && <G n="check" />}
              </button>
            );
          })}
        </div>
      </div>
      {(glass || has("Window")) && <h4 class="set-h">Window</h4>}
      {glass && (
        <div class="kv" id="set-glass">
          <span class="lbl">
            <b>Translucent window</b>
            <span class="t3">
              {g!.reduce
                ? "Off while the system's Reduce transparency is on."
                : "The sidebar and status bar let the desktop show through. The work sheet and side panel stay solid."}
            </span>
          </span>
          <Toggle
            label="Translucent window"
            checked={g!.on && !g!.reduce}
            disabled={g!.reduce}
            onCheckedChange={flip}
          />
        </div>
      )}
      {glass && g!.on && !g!.reduce && <TintRow st={st} onMsg={onMsg} />}
      {keys("Window")}
      <h4 class="set-h">Home</h4>
      <HomeArtRows st={st} onMsg={onMsg} />
      {typeof speechSynthesis !== "undefined" && <VoiceRow st={st} onMsg={onMsg} />}
      {has("Motion") && <h4 class="set-h">Motion</h4>}
      {keys("Motion")}
      {has("More") && <h4 class="set-h">More</h4>}
      {keys("More")}
    </div>
  );
}

// The voice read aloud speaks in (ui.voice): the browser's voices, the user's language first,
// listed once the browser has them; empty is the system default.
function VoiceRow({ st, onMsg }: { st: Settings | null; onMsg: (m: string) => void }) {
  const row = () => st?.settings?.find((r) => r.key === "ui.voice")?.value ?? "";
  const [v, setV] = useState(row);
  useEffect(() => void (st && setV(row())), [st]);
  const [list, setList] = useState<SpeechSynthesisVoice[]>([]);
  useEffect(() => void voices().then(setList), []);
  const lang = navigator.language.split("-")[0];
  const mine = (x: SpeechSynthesisVoice) => (x.lang.split(/[-_]/)[0] === lang ? 0 : 1);
  const sorted = [...list].sort((a, b) => mine(a) - mine(b) || a.name.localeCompare(b.name));
  const pick = (n: string) => {
    const was = v;
    setV(n);
    keepVoice(n);
    (n ? setSetting("ui.voice", n) : unsetSetting("ui.voice")).then(
      () => onMsg(""),
      (x) => (setV(was), keepVoice(was), onMsg("error: " + err(x))),
    );
  };
  return (
    <>
      <h4 class="set-h">Read aloud</h4>
      <div class="kv" id="set-voice">
        <span class="lbl">
          <b>Voice</b>
          <span class="t3">
            {v && list.length && !list.some((x) => x.name === v)
              ? "Not on this device: the system voice reads instead."
              : "The voice an answer is read aloud in."}
          </span>
        </span>
        <Select
          size="sm"
          ariaLabel="Read-aloud voice"
          value={v}
          onValueChange={pick}
          options={[
            { value: "", label: "System default" },
            ...(v && !list.some((x) => x.name === v) ? [{ value: v, label: v }] : []),
            ...sorted.map((x) => ({ value: x.name, label: x.name + " (" + x.lang + ")" })),
          ]}
        />
      </div>
    </>
  );
}

// The tint over the material: ui.transparency_level, applied as the slider moves and saved once
// it rests, like the Home background's visibility.
function TintRow({ st, onMsg }: { st: Settings | null; onMsg: (m: string) => void }) {
  const [v, setV] = useState(() => levelOf(st));
  useEffect(() => void (st && setV(levelOf(st))), [st]);
  const t = useRef<{ id: number; v: number } | null>(null);
  const flush = () => {
    const p = t.current;
    if (!p) return;
    clearTimeout(p.id);
    t.current = null;
    setSetting("ui.transparency_level", String(p.v)).then(
      () => onMsg(""),
      (x) => onMsg("Warning: transparency kept on this device only (" + err(x) + ")"),
    );
  };
  useEffect(() => flush, []);
  const move = (n: number) => {
    setV(n);
    applyLevel(n);
    if (t.current) clearTimeout(t.current.id);
    t.current = { id: window.setTimeout(flush, 300), v: n };
  };
  return (
    <div class="kv" id="set-tint">
      <span class="lbl">
        <b>Transparency</b>
        <span class="t3">How solid the tint over the desktop is. Lower lets more of it through.</span>
      </span>
      <Slider
        size="sm"
        className="dotrange"
        label="Transparency"
        min={40}
        max={95}
        step={5}
        value={v}
        onValueChange={move}
      />
      <span class="dotval mono" aria-hidden="true">
        {v}%
      </span>
    </div>
  );
}

const ART_HELP: Record<HomeArt["mode"], string> = {
  random: "A painting redrawn in dots, a new one each launch.",
  fixed: "A painting redrawn in dots, the same one each launch.",
  off: "A pattern of dots drawn fresh each launch, no painting.",
};

// The Home background: which one (the desktop app: a painting at random, one painting, or the dot
// pattern a browser always gets) and how dense its dots are. ui.home_art and ui.home_art_vis, saved
// through the daemon like ui.theme.
function HomeArtRows({ st, onMsg }: { st: Settings | null; onMsg: (m: string) => void }) {
  const [a, setA] = useState<HomeArt>(homeArtOf(st));
  useEffect(() => void (st && setA(homeArtOf(st))), [st]);
  const save = (k: string, v: string) =>
    setSetting(k, v).then(
      () => onMsg(""),
      (x) => onMsg("error: " + err(x)),
    );
  const art = (next: HomeArt) => (setA(next), save("ui.home_art", homeArtValue(next)));
  // One pending save, kept across renders and sent at once if the page closes first.
  const t = useRef<{ id: number; v: number } | null>(null);
  const flush = () => {
    const p = t.current;
    if (!p) return;
    clearTimeout(p.id);
    t.current = null;
    setSetting("ui.home_art_vis", String(p.v)).then(
      () => onMsg(""),
      (x) => onMsg("Warning: background visibility kept on this device only (" + err(x) + ")"),
    );
  };
  useEffect(() => flush, []);
  const vis = (v: number) => {
    setA((was) => ({ ...was, vis: v }));
    keepVis(v);
    if (t.current) clearTimeout(t.current.id);
    t.current = { id: window.setTimeout(flush, 300), v };
  };
  return (
    <>
      {isDesktop(window) && (
        <div class="kv" id="set-homeart">
          <span class="lbl">
            <b>Background</b>
            <span class="t3">{ART_HELP[a.mode]}</span>
          </span>
          <Select
            size="sm"
            ariaLabel="Home background"
            value={homeArtValue(a)}
            onValueChange={(v) => art(homeArtFrom(v, a.vis))}
            options={[
              { value: "random", label: "Paintings, at random" },
              { value: "off", label: "Dots, no painting" },
              ...ART_TITLES.map((label, i) => ({ value: String(i), label })),
            ]}
          />
        </div>
      )}
      <div class="kv" id="set-homevis">
        <span class="lbl">
          <b>Visibility</b>
          <span class="t3">How dense the dots are.</span>
        </span>
        <Slider
          size="sm"
          className="dotrange"
          label="Visibility"
          min={0}
          max={100}
          step={5}
          value={a.vis}
          onValueChange={vis}
        />
        <span class="dotval mono" aria-hidden="true">
          {a.vis}
        </span>
      </div>
    </>
  );
}

export function Serve({ st, onSaved }: { st: Settings; onSaved: (m: string) => void }) {
  return (
    <div class="set-rows" id="set-serve">
      <div class="kv">
        <span class="lbl">
          <b>Launch new work</b>
          <span class="t3">
            {st.serve ? "Serve may launch new work." : "Serve launches nothing new until this is back on."}
          </span>
        </span>
        <Toggle
          label="Launch new work"
          checked={st.serve}
          onCheckedChange={(on) =>
            setServe(on).then(
              () => onSaved(""),
              (x) => onSaved("error: " + err(x)),
            )
          }
        />
      </div>
      {st.prompt && (
        <div class="kv" id="set-prompt">
          <span class="lbl">
            <b>System prompt</b>
            <span class="t3">
              {st.prompt.active
                ? "Your file replaces the default prompt."
                : "No file of your own: the default prompt is in use."}
            </span>
          </span>
          <span class="mono t2 set-path" title={st.prompt.path}>
            {st.prompt.path}
          </span>
        </div>
      )}
    </div>
  );
}

const PUSH_HINT: Record<PushState, string> = {
  unsupported:
    "Not available here: browser alerts need a secure (https) address; on iPhone and iPad, add smithy to the Home Screen first.",
  denied: "Notifications are blocked for this site; allow them in the browser's site settings, then turn this on.",
  off: "Decisions, ready PRs and blocked work reach this device even with the tab closed. Only the title is sent, never message text.",
  on: "This device gets this server's notifications. Run smithy push list to see every device that does.",
};

export function PushDevice({ onMsg }: { onMsg: (m: string) => void }) {
  const [state, setState] = useState<PushState | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => void pushState().then(setState, () => setState("unsupported")), []);
  const flip = async (on: boolean) => {
    setBusy(true);
    try {
      const s = await (on ? turnOn() : turnOff());
      setState(s);
      onMsg(s === "on" || s === "off" ? "" : "Warning: notifications blocked");
    } catch (x) {
      onMsg("error: " + err(x));
    }
    setBusy(false);
  };
  if (!state || isDesktop(window)) return null;
  return (
    <div class="card" id="set-push">
      <div class="kv">
        <span class="lbl">
          <b>Notify this device</b>
          <span class="t3">{PUSH_HINT[state]}</span>
        </span>
        <Toggle
          label="Notify this device"
          checked={state === "on"}
          disabled={busy || state === "unsupported" || state === "denied"}
          onCheckedChange={flip}
        />
      </div>
    </div>
  );
}

// DesktopNotify is the desktop app's switch for OS notifications (a session done or failed, a
// decision waiting) while its window is not focused; the browser keeps in-app toasts only.
export function DesktopNotify({ onMsg }: { onMsg: (m: string) => void }) {
  const d = desktopNotify(window as Parameters<typeof desktopNotify>[0]);
  const [on, setOn] = useState<boolean | null>(null);
  useEffect(() => void d?.get().then(setOn, () => setOn(true)), []);
  if (!d || on == null) return null;
  const flip = (v: boolean) =>
    d.set(v).then(() => (setOn(v), onMsg("")), fails("Could not change desktop notifications"));
  return (
    <div class="card" id="set-desktop-notify">
      <div class="kv">
        <span class="lbl">
          <b>Desktop notifications</b>
          <span class="t3">
            A session done or failed and a decision waiting show as system notifications while this window is in the
            background.
          </span>
        </span>
        <Toggle label="Desktop notifications" checked={on} onCheckedChange={flip} />
      </div>
    </div>
  );
}

// Channels lists the chat channels and what each one does, each with its own test message. st is
// the settings the list is read again for; a daemon without the list shows only the test for all.
export function Channels({ st }: { st: Settings | null }) {
  const [list, setList] = useState<ChannelList | null>(null);
  const [sent, setSent] = useState<{ key: string; lines: string[] } | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  useEffect(() => void loadChannels().then(setList, () => setList(null)), [st]);
  const test = async (key: string) => {
    setBusy(key);
    const lines = await connectTest(key).then(
      (r) => [...r.results, ...(r.error ? [r.error] : [])],
      (x) => ["test: " + err(x)],
    );
    setSent({ key, lines });
    setBusy(null);
  };
  const out = (key: string) =>
    sent?.key === key && (
      <p class="t3 small test-out" role="status">
        {sent.lines.length ? sent.lines.map(testLine).join(" · ") : "No channel is set up yet, so nothing was sent."}
      </p>
    );
  const button = (key: string, text: string, name?: string) => (
    <Button
      size="sm"
      variant={key ? "quiet" : undefined}
      className="nowrap"
      aria-label={name && `${text} to ${name}`}
      disabled={busy !== null && busy !== key}
      loading={busy === key}
      labels={{ loading: "Sending" }}
      onClick={() => test(key)}
    >
      {text}
    </Button>
  );
  return (
    <div class="card" id="set-channels">
      <div class="kv">
        <span class="lbl">
          <b>Chat channels</b>
          <span class="t3">
            {list && !list.channels.length
              ? "None yet: add a Telegram, Slack or Discord channel below."
              : "Where smithy talks on Telegram, Slack and Discord, and what a message does there."}
          </span>
          {list?.error && (
            <span class="set-warn">
              <span aria-hidden="true">⚠</span> {list.error}
            </span>
          )}
        </span>
        {button("", list?.channels.length ? "Test all" : "Send test")}
      </div>
      {out("")}
      {list?.channels.map((c, i) => {
        const state = channelState(c);
        return (
          <Fragment key={c.key + i}>
            <div class="kv">
              <span class="lbl">
                <b>{c.name}</b>
                <span class="t3">{channelFacts(c).join(" · ")}</span>
                {c.prompt && <span class="t3 chan-prompt">Prompt: {c.prompt}</span>}
                {c.error && (
                  <span class="set-warn">
                    <span aria-hidden="true">⚠</span> {c.error}
                  </span>
                )}
              </span>
              <St s={state.s} word={state.word} />
              {!c.error && button(c.key, "Send test", c.name)}
            </div>
            {out(c.key)}
          </Fragment>
        );
      })}
    </div>
  );
}

export function Doctor() {
  const [doc, setDoc] = useState<string[] | null>(null);
  const [busy, setBusy] = useState(false);
  const run = async () => {
    setBusy(true);
    setDoc(
      await runDoctor().then(
        (r) => r.lines,
        (x) => ["doctor: " + err(x)],
      ),
    );
    setBusy(false);
  };
  useEffect(() => void run(), []);
  const rows = doc ? doctorRows(doc) : [];
  const ok = rows.filter((r) => r.level === "ok");
  const log = (rs: DoctorRow[], label: string): LogRow[] =>
    rs.map((r, i) => ({
      key: label + i,
      level: r.level === "fail" ? "err" : r.level === "warn" ? "warn" : "",
      cells: [<span class={"doc-ic " + r.level}>{r.level}</span>, r.text],
      detail: r.fix || undefined,
    }));
  return (
    <div class="doc" id="set-doctor">
      <div class="doc-head">
        <span class="t3">
          smithy doctor on the daemon's machine
          {doc &&
            ` · ${rows.filter((r) => r.level === "fail").length} failing, ${rows.filter((r) => r.level === "warn").length} warnings`}
        </span>
        <span class="sp" />
        <Button variant="quiet" size="sm" loading={busy} labels={{ loading: "Running" }} onClick={run}>
          Run again
        </Button>
        <Button
          variant="quiet"
          size="sm"
          disabled={!doc}
          onClick={() =>
            doc &&
            navigator.clipboard
              .writeText(doc.join("\n"))
              .then(() => void notify("Doctor output copied"), fails("Could not copy"))
          }
        >
          Copy as text
        </Button>
      </div>
      {!doc && <Loading page={false} label="Running doctor" />}
      {doc && (
        <>
          <LogTable
            label="Doctor findings"
            noun="finding"
            cols={["level", "check"]}
            rows={log(
              rows.filter((r) => r.level !== "ok"),
              "n",
            )}
            empty="Every check passed."
          />
          {!!ok.length && (
            <details class="doc-ok">
              <summary>{ok.length} checks passed</summary>
              <LogTable label="Passed checks" noun="check" cols={["", ""]} rows={log(ok, "o")} />
            </details>
          )}
        </>
      )}
    </div>
  );
}
