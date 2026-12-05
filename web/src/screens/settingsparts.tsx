// The Settings sections the TUI reaches with /set, /keys, /serve, /doctor, /prompt, /theme and /connect:
// every config key with a typed control, stored API keys, serve, doctor, the color theme and the
// saved servers this daemon reaches. Setup shows one section at a time.
import { Button } from "@zovaris/sephiro/button";
import { CodeBlock } from "@zovaris/sephiro/code-block";
import { Combobox } from "@zovaris/sephiro/combobox";
import { Input } from "@zovaris/sephiro/input";
import { PasswordField } from "@zovaris/sephiro/password-field";
import { SegmentedControl } from "@zovaris/sephiro/segmented-control";
import { Select } from "@zovaris/sephiro/select";
import { SettingsList } from "@zovaris/sephiro/settings-list";
import { Toggle } from "@zovaris/sephiro/toggle";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/code-block.css";
import "@zovaris/sephiro/css/combobox.css";
import "@zovaris/sephiro/css/input.css";
import "@zovaris/sephiro/css/password-field.css";
import "@zovaris/sephiro/css/segmented-control.css";
import "@zovaris/sephiro/css/select.css";
import "@zovaris/sephiro/css/settings-list.css";
import "@zovaris/sephiro/css/toggle.css";
import "./settings.css";
import { useEffect, useState } from "preact/hooks";
import { type PushState, pushState, turnOff, turnOn } from "../lib/push";
import { addServer, connectTest, removeKey, removeServer, runDoctor, setKey, setServe, setSetting, type Settings, unsetSetting } from "../lib/actions";
import { api, currentServer, pickServer } from "../lib/auth";
import type { SettingRow } from "../lib/parity";
import { controlFor, titleOf, vocabOf } from "../lib/settingsnav";
import type { Ready } from "../lib/setup";
import { agentName } from "../lib/store";
import { ModelSelect } from "../features/chat/modelselect";
import { statusLine, useServers } from "../components/servers";
import { saveAccent, THEMES, type ThemeName, themeOf } from "../lib/theme";
import { St } from "../components/ui";
import { setPref, sidebarMode, usePref } from "../lib/prefs";

export const err = (e: unknown) => String((e as Error).message ?? e);

const rowId = (r: SettingRow) => "s-" + r.key.replace(/\W/g, "-");

// options is an enum's list; a default outside it (tasks.commit's ask) is the first option and unsets the key.
function options(r: SettingRow) {
  const o = (r.options ?? []).map((x) => ({ value: x, label: x }));
  return r.default && !r.options?.includes(r.default) ? [{ value: "", label: r.default + " (default)" }, ...o] : o;
}

function agentOptions(r: SettingRow, agents: Ready[]) {
  const o = [{ value: "", label: "default" }, ...agents.filter((a) => a.ready).map((a) => ({ value: a.name, label: agentName(a.name) }))];
  if (r.key === "auto.agent") o.push({ value: "pool", label: "pool (any account)" });
  if (r.value && !o.some((x) => x.value === r.value)) o.push({ value: r.value, label: r.value });
  return o;
}

export type Ctx = { agents: Ready[]; rows: SettingRow[]; onSaved: (msg: string) => void };

// Control is the typed editor of one config key, with Reset once the user has set it.
function Control({ r, ctx }: { r: SettingRow; ctx: Ctx }) {
  const [v, setV] = useState(r.value);
  useEffect(() => setV(r.value), [r.value]);
  const c = controlFor(r);
  const { onSaved } = ctx;
  // save writes x; a pick shows it at once (was is what it showed before) and goes back to was,
  // with the error, when the daemon refuses it or cannot be reached.
  const save = (x: string, was?: string) =>
    (x === "" && r.src === "user" ? unsetSetting(r.key) : setSetting(r.key, x)).then(() => onSaved("Saved " + titleOf(r)), (e) => {
      if (was !== undefined) setV(was);
      onSaved("error: " + err(e) + (was !== undefined ? "; " + titleOf(r) + " is back to " + (was || "its default") : ""));
    });
  const reset = () => unsetSetting(r.key).then(() => onSaved(titleOf(r) + " is back to its default"), (e) => onSaved("error: " + err(e)));
  const id = rowId(r);
  const pick = (x: string) => {
    const was = v;
    setV(x);
    void save(x, was);
  };
  const agentOf = () => {
    const a = ctx.rows.find((x) => x.key === "session.agent")?.value || ctx.agents.find((x) => x.ready && x.kind === "cli")?.name;
    return ctx.agents.find((x) => x.name === a);
  };
  let el;
  if (c === "toggle") el = <Toggle id={id} label={titleOf(r)} checked={(v || r.default) === "true"} onCheckedChange={(on) => pick(String(on))} />;
  else if (c === "select") el = <Select id={id} ariaLabel={titleOf(r)} value={v || (r.options?.includes(r.default) ? r.default : "")} options={options(r)} onValueChange={pick} size="sm" />;
  else if (c === "agent") el = <Select id={id} ariaLabel={titleOf(r)} value={v} options={agentOptions(r, ctx.agents)} onValueChange={pick} size="sm" />;
  else if (c === "multi") {
    const vals = (v || r.default).split(",").map((x) => x.trim()).filter(Boolean);
    const all = [...new Set([...(vocabOf(r.key) ?? []), ...vals])];
    el = <Combobox id={id} ariaLabel={titleOf(r)} size="sm" values={vals} options={all.map((x) => ({ value: x, label: x }))} placeholder={r.default || "none"} onValuesChange={(xs) => pick(xs.join(","))} />;
  } else if (c === "secret") el = <span class="mono t3">{r.value || "unset"} · set it under API keys</span>;
  else if (c === "model" && agentOf()) el = <ModelSelect agent={agentOf()!} value={v} onChange={pick} id={id} label={titleOf(r)} />;
  else
    el = (
      <form onSubmit={(e) => (e.preventDefault(), save(v))} style="display:flex;gap:6px">
        <Input size="sm" id={id} type={c === "number" ? "number" : "text"} value={v} placeholder={r.default} onInput={(e) => setV(e.currentTarget.value)} spellcheck={false} />
        {v !== r.value && <Button size="sm" type="submit">Save</Button>}
      </form>
    );
  return (
    <div class="c">
      {el}
      {r.src === "user" && <Button variant="quiet" size="sm" title="Back to the default (/unset)" onClick={reset}>Reset</Button>}
    </div>
  );
}

// ConfigRows is one group of config keys.
export function ConfigRows({ id, rows, ctx }: { id: string; rows: SettingRow[]; ctx: Ctx }) {
  if (!rows.length) return null;
  return (
    <SettingsList
      id={"set-" + id}
      groups={[{
        id,
        items: rows.map((r) => ({
          id: r.key,
          label: <label for={rowId(r)}>{titleOf(r)}{r.src !== "default" && r.src !== "unset" && <span class="t3"> · {r.src}</span>}</label>,
          configKey: r.key,
          description: r.meaning + (r.default ? ` (default ${r.default})` : ""),
          control: <Control key={r.key} r={r} ctx={ctx} />,
        })),
      }]}
    />
  );
}

const KEY_SERVICES = ["anthropic", "openai", "openrouter", "deepseek", "gemini", "linear", "telegram", "slack", "discord"];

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
  return (
    <div class="card" id="set-keys">
      {st.keys.map((k) => (
        <div class="kv">
          <span class="mono" style="font-weight:500">{k.service}</span>
          <span class="mono t3">{k.masked}</span>
          <span class="sp" />
          <Button variant="danger" size="sm" onClick={() => removeKey(k.service).then(() => onSaved("removed the " + k.service + " key"), (e) => onSaved("error: " + err(e)))}>Remove</Button>
        </div>
      ))}
      {!st.keys.length && <p class="hint">No API keys stored.</p>}
      <form class="inline" onSubmit={add}>
        <Select size="sm" ariaLabel="Service" value={svc} onValueChange={setSvc} options={[...KEY_SERVICES.map((x) => ({ value: x, label: x })), { value: "other", label: "Other…" }]} />
        {svc === "other" && <Input size="sm" aria-label="Service name" placeholder="service name" value={other} onInput={(e) => setOther(e.currentTarget.value)} spellcheck={false} />}
        <PasswordField size="sm" aria-label="Key" placeholder="key" value={key} onInput={(e) => setK(e.currentTarget.value)} autoComplete="off" />
        <Button size="sm" type="submit" disabled={!name || !key}>Store</Button>
      </form>
    </div>
  );
}

export function Servers({ onSaved }: { onSaved: (m: string) => void }) {
  const [tick, setTick] = useState(0);
  const rows = useServers(tick);
  const [f, setF] = useState({ name: "", url: "", code: "" });
  const [busy, setBusy] = useState(false);
  const cur = currentServer();
  const add = async (e: Event) => {
    e.preventDefault();
    setBusy(true);
    try {
      await addServer(f.name.trim(), f.url.trim(), f.code.trim());
      onSaved("paired with " + f.name.trim());
      setF({ name: "", url: "", code: "" });
      setTick(tick + 1);
    } catch (x) {
      onSaved("error: " + err(x));
    }
    setBusy(false);
  };
  return (
    <div class="card" id="set-servers">
      <div class="kv">
        <St s={cur ? "idle" : "ready"} word={cur ? "" : "on"} />
        <span style="font-weight:500">This machine</span>
        <span class="sp" />
        {cur ? <Button size="sm" onClick={() => pickServer("")}>Switch</Button> : <span class="t3">this tab</span>}
      </div>
      {rows.map((r) => (
        <div class="kv">
          <St s={r.online ? "ready" : "missing"} word={r.name === cur ? "on" : r.online ? "online" : "offline"} />
          <span style="font-weight:500">{r.name}</span>
          <span class="mono t3" title={r.url}>{statusLine(r)}</span>
          <span class="sp" />
          {r.name !== cur && <Button size="sm" disabled={!r.online} onClick={() => pickServer(r.name)}>Switch</Button>}
          {!cur && <Button variant="danger" size="sm" onClick={() => removeServer(r.name).then(() => (onSaved("removed " + r.name), setTick(tick + 1)), (e) => onSaved("error: " + err(e)))}>Remove</Button>}
        </div>
      ))}
      {!cur && (
        <form class="inline" onSubmit={add}>
          <Input size="sm" aria-label="Name" placeholder="name (home)" value={f.name} onInput={(e) => setF({ ...f, name: e.currentTarget.value })} spellcheck={false} />
          <Input size="sm" aria-label="URL" placeholder="http://100.x.y.z:7478" value={f.url} onInput={(e) => setF({ ...f, url: e.currentTarget.value })} spellcheck={false} />
          <Input size="sm" aria-label="Pairing code" placeholder="code from smithy pair" value={f.code} onInput={(e) => setF({ ...f, code: e.currentTarget.value })} spellcheck={false} autoComplete="off" />
          <Button size="sm" type="submit" loading={busy} labels={{ loading: "Pairing" }} disabled={!f.name || !f.url || !f.code}>Add server</Button>
        </form>
      )}
      <p class="hint" style="padding:0 12px 12px">Run <code>smithy pair</code> on the other machine for a one-time code; its sessions then show here and in the sidebar.</p>
    </div>
  );
}

export function Appearance({ st, onMsg }: { st: Settings | null; onMsg: (m: string) => void }) {
  const [theme, setTheme] = useState<ThemeName>(st ? themeOf(st) : "steel");
  useEffect(() => void (st && setTheme(themeOf(st))), [st]);
  const sidebar = sidebarMode(usePref("sidebar", "compact"));
  return (
    <div class="card" id="set-appearance">
      <div class="kv" id="set-theme">
        <SegmentedControl ariaLabel="Color theme" value={theme} onValueChange={(n) => (setTheme(n as ThemeName), saveAccent(api, n as ThemeName).then(() => onMsg("theme " + n), (x) => onMsg("error: " + err(x))))}
          options={THEMES.map((t) => ({ value: t.name, label: t.name }))} />
        <span class="t3">theme, shared with the TUI (ui.theme)</span>
      </div>
      <div class="kv" id="set-sidebar">
        <SegmentedControl ariaLabel="Sidebar" value={sidebar} onValueChange={(n) => setPref("sidebar", n)}
          options={[{ value: "compact", label: "Compact" }, { value: "full", label: "Full" }]} />
        <span class="t3">sidebar: compact keeps the pages in a slim icon rail; this browser only</span>
      </div>
    </div>
  );
}

export function Serve({ st, onSaved }: { st: Settings; onSaved: (m: string) => void }) {
  return (
    <div class="card" id="set-serve">
      <div class="kv">
        <Toggle label="Serve" checked={st.serve} onCheckedChange={(on) => setServe(on).then(() => onSaved("serve " + (on ? "on" : "off")), (x) => onSaved("error: " + err(x)))} />
        <span>{st.serve ? "Serve may launch new work" : "Serve launches nothing new (auto.paused)"}</span>
      </div>
      {st.prompt && (
        <div class="kv" id="set-prompt">
          <span>System prompt</span>
          <span class="mono t3">{st.prompt.path}</span>
          <span class="sp" />
          <span class="t3">{st.prompt.active ? "override active: replaces the default" : "no override: the default is in use"}</span>
        </div>
      )}
    </div>
  );
}

const PUSH_HINT: Record<PushState, string> = {
  unsupported: "This browser has no Web Push here: it needs https (or localhost); on iPhone and iPad, add smithy to the Home Screen first.",
  denied: "Notifications are blocked for this site; allow them in the browser's site settings, then turn this on.",
  off: "Decisions, ready PRs and blocked work reach this device even with the tab closed. A push carries the title only, never message text.",
  on: "This device gets this server's notifications (connect.push.kinds). smithy push list shows every subscribed device.",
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
      onMsg(s === "on" ? "notifications on for this device" : s === "off" ? "notifications off for this device" : "notifications blocked");
    } catch (x) {
      onMsg("error: " + err(x));
    }
    setBusy(false);
  };
  if (!state) return null;
  return (
    <div class="card" id="set-push">
      <div class="kv">
        <span style="font-weight:500">Notify this device</span>
        <span class="sp" />
        <Toggle label="Notify this device" checked={state === "on"} disabled={busy || state === "unsupported" || state === "denied"} onCheckedChange={flip} />
      </div>
      <p class="hint" style="padding:0 12px 12px">{PUSH_HINT[state]}</p>
    </div>
  );
}

export function Channels() {
  const [sent, setSent] = useState<string[] | null>(null);
  const [busy, setBusy] = useState(false);
  const test = async () => {
    setBusy(true);
    setSent(await connectTest().then((r) => [...r.results, ...(r.error ? [r.error] : [])], (x) => ["test: " + err(x)]));
    setBusy(false);
  };
  return (
    <div class="card" id="set-channels">
      <div class="kv"><span>A test message to each connector's notifications and chat channel (connect.*.notify, connect.*.chat)</span><span class="sp" /><Button size="sm" loading={busy} labels={{ loading: "Sending" }} onClick={test}>Send test</Button></div>
      {sent && <CodeBlock className="out-block" code={sent.join("\n")} wrap />}
    </div>
  );
}

export function Doctor() {
  const [doc, setDoc] = useState<string[] | null>(null);
  const [busy, setBusy] = useState(false);
  const run = async () => {
    setBusy(true);
    setDoc(await runDoctor().then((r) => r.lines, (x) => ["doctor: " + err(x)]));
    setBusy(false);
  };
  return (
    <div class="card" id="set-doctor">
      <div class="kv"><span>smithy doctor on the daemon's machine</span><span class="sp" /><Button size="sm" loading={busy} labels={{ loading: "Running" }} onClick={run}>{doc ? "Run again" : "Run"}</Button></div>
      {doc && <CodeBlock className="out-block" code={doc.join("\n")} wrap />}
    </div>
  );
}
