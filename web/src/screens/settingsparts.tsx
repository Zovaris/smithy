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
import "./settings.css";
import { ART_TITLES, type HomeArt, homeArtOf, homeArtValue, isDesktop } from "../lib/homeart";
import { useEffect, useState } from "preact/hooks";
import { type PushState, pushState, turnOff, turnOn } from "../lib/push";
import { connectTest, removeKey, runDoctor, setKey, setServe, setSetting, type Settings, unsetSetting } from "../lib/actions";
import { api } from "../lib/auth";
import type { SettingRow } from "../lib/parity";
import { type DoctorRow, doctorRows } from "../lib/doctor";
import { fails, notify } from "../lib/notify";
import { desktopNotify } from "../lib/servers";
import { desktopGlass, type GlassState } from "../lib/glass";
import { controlFor, plainHelp, testLine, titleOf, vocabOf } from "../lib/settingsnav";
import type { Ready } from "../lib/setup";
import { agentName } from "../lib/store";
import { ModelSelect } from "../features/chat/modelselect";
import { LogTable, type LogRow } from "../components/logtable";
import { Rows } from "../components/skeleton";
import { applyAccent, current, saveAccent, THEMES, type ThemeName, themeOf } from "../lib/theme";
import { swatches } from "../lib/palettes";
import { G } from "../components/glyphs";
import { setPref, sidebarMode, usePref } from "../lib/prefs";
import { type Choice, choice, setChoice } from "../lib/mode";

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
      <span class="reset-slot">
        {r.src === "user" && <IconButton variant="ghost" size="sm" className="reset" label={`Reset to default (${r.default || "unset"})`} title={`Reset to default (${r.default || "unset"})`} onClick={reset}
          icon={<svg class="i sm" viewBox="0 0 24 24" aria-hidden="true"><path d="M3 12a9 9 0 1 0 3-6.7L3 8M3 3v5h5" /></svg>} />}
      </span>
    </div>
  );
}

// help is a row's description. A toggle's config text says what "true" does ("true shows ..."); its
// row says what the on state does, in one sentence, and the toggle itself shows the default.
export function help(meaning: string, toggle: boolean): string {
  if (!toggle) return meaning;
  const off = /^false(?: skips |: driven CLIs don't get )(.+?)\s*(?:\(|;|$)/.exec(meaning);
  if (off) return (meaning.startsWith("false:") ? "Gives driven CLIs " : "Plays ") + off[1] + ".";
  const on = /^true\s+(.+?)\s*(?:;|$)/.exec(meaning);
  return on ? on[1][0].toUpperCase() + on[1].slice(1).replace(/\s*\([^)]*\)\s*$/, "") + "." : meaning;
}

// ConfigRows is one group of config keys. Keys show on a filtered list only: a name to search for, not clutter.
export function ConfigRows({ id, rows, ctx }: { id: string; rows: SettingRow[]; ctx: Ctx }) {
  if (!rows.length) return null;
  return (
    <SettingsList
      id={"set-" + id}
      groups={[{
        id,
        items: rows.map((r) => ({
          id: r.key,
          label: <label for={rowId(r)}>{titleOf(r)}{r.src === "user" && <span class="mod" title="Modified from its default" aria-label="modified" />}
            {r.src !== "default" && r.src !== "unset" && r.src !== "user" && <span class="t3"> · {r.src}</span>}</label>,
          configKey: id === "filter" ? r.key : undefined,
          description: <span class="desc" title={r.default ? "Default: " + r.default : undefined}>{plainHelp(r.key) ?? help(r.meaning, controlFor(r) === "toggle")}{r.default && controlFor(r) !== "toggle" && !plainHelp(r.key) && <span class="dflt"> · default {r.default}</span>}</span>,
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

export function Appearance({ st, onMsg }: { st: Settings | null; onMsg: (m: string) => void }) {
  const [theme, setTheme] = useState<ThemeName>(st ? themeOf(st) : "steel");
  useEffect(() => void (st && setTheme(themeOf(st))), [st]);
  const sidebar = sidebarMode(usePref("sidebar", "compact"));
  const [mode, setMode] = useState(choice);
  const [sw, setSw] = useState<Awaited<ReturnType<typeof swatches>>>({});
  useEffect(() => void swatches(current() === "dark").then(setSw), [mode]);
  // A rejected theme (an older daemon) says so once and puts the last one back.
  const pick = (n: ThemeName) => {
    const was = theme;
    setTheme(n);
    saveAccent(api, n).then(() => onMsg("theme " + n), (x) => (setTheme(was), applyAccent(was), onMsg("error: " + err(x))));
  };
  return (
    <div class="card" id="set-appearance">
      <div class="kv" id="set-mode">
        <span class="lbl"><b>Mode</b><span class="t3">System follows the OS as it changes. Saved in this browser only.</span></span>
        <SegmentedControl ariaLabel="Mode" value={mode} onValueChange={(c) => (setChoice(c as Choice), setMode(c as Choice))}
          options={[{ value: "system", label: "System" }, { value: "light", label: "Light" }, { value: "dark", label: "Dark" }]} />
      </div>
      <div class="kv" id="set-theme">
        <span class="lbl"><b>Theme</b><span class="t3">Shared with the terminal app.</span></span>
        <div class="tiles" role="radiogroup" aria-label="Color theme">
          {THEMES.map((t) => {
            const w = sw[t.name];
            return (
              <button class="tile" role="radio" aria-checked={theme === t.name} title={t.hint} onClick={() => pick(t.name)}>
                <span class="tp" style={w ? `--a:${w.bg};--b:${w.card};--c:${w.text};--d:${w.muted};--e:${w.accent}` : undefined}>
                  <i /><i /><i /><i />
                </span>
                <span class="tn">{t.name}{theme === t.name && <G n="check" />}</span>
              </button>
            );
          })}
        </div>
      </div>
      {isDesktop(window) && <HomeArtRow st={st} onMsg={onMsg} />}
      <GlassRow onMsg={onMsg} />
      <div class="kv" id="set-sidebar">
        <span class="lbl"><b>Sidebar</b><span class="t3">Compact keeps the pages in a slim icon rail. Saved in this browser only.</span></span>
        <SegmentedControl ariaLabel="Sidebar" value={sidebar} onValueChange={(n) => setPref("sidebar", n)}
          options={[{ value: "compact", label: "Compact" }, { value: "full", label: "Full" }]} />
      </div>
    </div>
  );
}

// Transparency, desktop app on macOS and Windows: the sidebar over the system's material. The
// shell keeps the choice for its window and rebuilds it; ui.transparency records it like ui.home_art.
function GlassRow({ onMsg }: { onMsg: (m: string) => void }) {
  const d = desktopGlass(window as Parameters<typeof desktopGlass>[0]);
  const [g, setG] = useState<GlassState | null>(null);
  useEffect(() => void d?.get().then(setG, () => setG(null)), []);
  if (!d || !g?.supported) return null;
  const flip = (on: boolean) =>
    d.set(on).then(() => (setG({ ...g, on }), setSetting("ui.transparency", on ? "on" : "off").catch(() => {}), onMsg("transparency " + (on ? "on" : "off"))), fails("Could not change transparency"));
  return (
    <div class="kv" id="set-glass">
      <span class="lbl"><b>Transparency</b><span class="t3">{g.reduce ? "Off while the system's Reduce transparency is on." : "The sidebar shows the desktop through a blur. The window reopens to switch."}</span></span>
      <Toggle label="Transparency" checked={g.on && !g.reduce} disabled={g.reduce} onCheckedChange={flip} />
    </div>
  );
}

// The Home background, desktop app only: Random / Fixed (a painting) / Off and how strongly it
// shows (the painting, or the dot pattern drawn when it is off). ui.home_art and ui.home_art_vis,
// saved through the daemon like ui.theme.
function HomeArtRow({ st, onMsg }: { st: Settings | null; onMsg: (m: string) => void }) {
  const [a, setA] = useState<HomeArt>(homeArtOf(st));
  useEffect(() => void (st && setA(homeArtOf(st))), [st]);
  const save = (k: string, v: string, said: string) => setSetting(k, v).then(() => onMsg(said), (x) => onMsg("error: " + err(x)));
  const art = (next: HomeArt) => (setA(next), save("ui.home_art", homeArtValue(next), "home background " + homeArtValue(next)));
  const [t, setT] = useState(0);
  const vis = (v: number) => {
    setA({ ...a, vis: v });
    clearTimeout(t);
    setT(window.setTimeout(() => save("ui.home_art_vis", String(v), "background visibility " + v), 300));
  };
  return (
    <div class="kv" id="set-homeart">
      <span class="lbl"><b>Home background</b><span class="t3">A public-domain painting behind the new-session screen. Random picks another each launch; Off draws a quiet dot pattern instead.</span></span>
      <SegmentedControl ariaLabel="Home background" value={a.mode} onValueChange={(m) => art({ ...a, mode: m as HomeArt["mode"] })}
        options={[{ value: "random", label: "Random" }, { value: "fixed", label: "Fixed" }, { value: "off", label: "Off" }]} />
      {a.mode === "fixed" && (
        <Select size="sm" ariaLabel="Painting" value={String(a.n)} onValueChange={(v) => art({ ...a, n: Number(v) })}
          options={ART_TITLES.map((label, i) => ({ value: String(i), label }))} />
      )}
      <Slider size="sm" className="homeart-vis" label="Visibility" min={0} max={100} step={5} value={a.vis} valueLabel={String(a.vis)} onValueChange={vis} />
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
  unsupported: "Not available here: browser alerts need a secure (https) address; on iPhone and iPad, add smithy to the Home Screen first.",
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
      onMsg(s === "on" ? "notifications on for this device" : s === "off" ? "notifications off for this device" : "notifications blocked");
    } catch (x) {
      onMsg("error: " + err(x));
    }
    setBusy(false);
  };
  if (!state || isDesktop(window)) return null;
  return (
    <div class="card" id="set-push">
      <div class="kv">
        <span class="lbl"><b>Notify this device</b><span class="t3">{PUSH_HINT[state]}</span></span>
        <Toggle label="Notify this device" checked={state === "on"} disabled={busy || state === "unsupported" || state === "denied"} onCheckedChange={flip} />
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
  const flip = (v: boolean) => d.set(v).then(() => (setOn(v), onMsg("desktop notifications " + (v ? "on" : "off"))), fails("Could not change desktop notifications"));
  return (
    <div class="card" id="set-desktop-notify">
      <div class="kv">
        <span class="lbl"><b>Desktop notifications</b><span class="t3">A session done or failed and a decision waiting show as system notifications while this window is in the background.</span></span>
        <Toggle label="Desktop notifications" checked={on} onCheckedChange={flip} />
      </div>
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
      <div class="kv">
        <span class="lbl"><b>Test the connections</b><span class="t3">Sends a short test message to each Telegram, Slack or Discord channel you set up.</span></span>
        <Button size="sm" className="nowrap" loading={busy} labels={{ loading: "Sending" }} onClick={test}>Send test</Button>
      </div>
      {sent && <p class="t3 small test-out" role="status">{sent.length ? sent.map(testLine).join(" · ") : "No channel is set up yet, so nothing was sent."}</p>}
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
  useEffect(() => void run(), []);
  const rows = doc ? doctorRows(doc) : [];
  const ok = rows.filter((r) => r.level === "ok");
  const log = (rs: DoctorRow[], label: string): LogRow[] => rs.map((r, i) => ({
    key: label + i,
    level: r.level === "fail" ? "err" : r.level === "warn" ? "warn" : "",
    cells: [<span class={"doc-ic " + r.level}>{r.level}</span>, r.text],
    detail: r.fix || undefined,
  }));
  return (
    <div class="doc" id="set-doctor">
      <div class="doc-head">
        <span class="t3">smithy doctor on the daemon's machine{doc && ` · ${rows.filter((r) => r.level === "fail").length} failing, ${rows.filter((r) => r.level === "warn").length} warnings`}</span>
        <span class="sp" />
        <Button variant="quiet" size="sm" loading={busy} labels={{ loading: "Running" }} onClick={run}>Run again</Button>
        <Button variant="quiet" size="sm" disabled={!doc} onClick={() => doc && navigator.clipboard.writeText(doc.join("\n")).then(() => void notify("Doctor output copied"), fails("Could not copy"))}>Copy as text</Button>
      </div>
      {!doc && <Rows n={8} label="Running doctor" />}
      {doc && (
        <>
          <LogTable label="Doctor findings" noun="finding" cols={["level", "check"]} rows={log(rows.filter((r) => r.level !== "ok"), "n")} empty="Every check passed." />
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
