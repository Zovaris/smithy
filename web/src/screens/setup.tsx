import { Badge } from "@zovaris/sephiro/badge";
import { Button } from "@zovaris/sephiro/button";
import { Checkbox } from "@zovaris/sephiro/checkbox";
import { Input } from "@zovaris/sephiro/input";
import { Kbd } from "@zovaris/sephiro/kbd";
import { CodeBlock } from "@zovaris/sephiro/code-block";
import { Notice } from "@zovaris/sephiro/notice";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import { Select } from "@zovaris/sephiro/select";
import { Table } from "@zovaris/sephiro/table";
import "@zovaris/sephiro/css/badge.css";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/checkbox.css";
import "@zovaris/sephiro/css/input.css";
import "@zovaris/sephiro/css/kbd.css";
import "@zovaris/sephiro/css/code-block.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/section-header.css";
import "@zovaris/sephiro/css/select.css";
import "@zovaris/sephiro/css/table.css";
import { createPortal, lazy, Suspense } from "preact/compat";
import { useEffect, useLayoutEffect, useState } from "preact/hooks";
import { SlideNav } from "../components/slidenav";
import { navigate, useHashLocation } from "wouter-preact/use-hash-location";
import { getJSON, postJSON } from "../lib/client";
import { loadSetup as refresh } from "../lib/live";
import { loadSettings, type Settings } from "../lib/actions";
import { choice, installSkills, isDefault, loadSetup, type Ready, setDefault, setKit, type Setup as S, toggleSkill } from "../lib/setup";
import { configGroups, matchesRow, sectionOf, sections } from "../lib/settingsnav";
import { notify } from "../lib/notify";
import { ModelSelect } from "../features/chat/modelselect";
import { agentName } from "../lib/store";
import { versionLine } from "../lib/parity";
import { St } from "../components/ui";
import { I } from "../components/icons";
import { Appearance, Channels, ConfigRows, type Ctx, DesktopNotify, Doctor, err, Keys, PushDevice, Serve } from "./settingsparts";
import { Loading } from "../components/loading";
import { ServiceSwitches } from "../components/services";

const Roles = lazy(() => import("./roles"));
const Providers = lazy(() => import("./providers"));
const ServersSection = lazy(() => import("./servers").then((m) => ({ default: m.ServersSection })));
const DevicesSection = lazy(() => import("./servers").then((m) => ({ default: m.DevicesSection })));
const Storage = lazy(() => import("./storage"));

type Guard = { enabled: boolean; block: string[]; allow: string[]; fetch_block: string[]; fetch_allow: string[]; suggested: { host: string; added: boolean }[] };

function AgentRow({ r, s, open, onOpen, onSaved }: { r: Ready; s: S; open: boolean; onOpen: () => void; onSaved: () => void }) {
  const cur = s.chosen && isDefault(r, s.default);
  const [model, setModel] = useState(cur ? (r.kind === "api" ? s.default.agent.split("/").slice(1).join("/") : s.default.model ?? "") : "");
  const [busy, setBusy] = useState(false);
  const [e, setE] = useState("");
  const use = async (ev: Event) => {
    ev.preventDefault();
    const c = choice(r, model);
    if (!c) return setE("An API agent needs a model.");
    setBusy(true);
    setE("");
    try {
      await setDefault(c);
      onSaved();
    } catch (x) {
      setE(err(x));
    }
    setBusy(false);
  };
  return (
    <>
      <button class="row2" aria-expanded={r.ready ? open : undefined} onClick={onOpen} disabled={!r.ready} style={r.ready ? "" : "cursor:default"}>
        <div class="top2">
          <span style="font-weight:500">{r.display || agentName(r.name)}</span>
          {cur && <Badge variant="accent">default{s.default.model ? " · " + s.default.model : ""}</Badge>}
          <span class="sp" />
          <St s={r.ready ? "ready" : "missing"} />
        </div>
        <span class="mono t3 small">{r.ready ? r.detail : r.fix || r.detail}</span>
      </button>
      {open && r.ready && (
        <form class="model" onSubmit={use}>
          <ModelSelect agent={r} value={model} onChange={setModel} id={"model-" + r.name} label={`Model for ${agentName(r.name)}`} />
          <Button variant="primary" size="sm" type="submit" loading={busy} labels={{ loading: "Saving" }}>Use for new sessions</Button>
          {e && <Notice variant="danger">{e}</Notice>}
        </form>
      )}
    </>
  );
}

const NEEDS_TOKEN = new Set(["models", "keys", "serve", "notify", "doctor"]);

// Settings is first run and the agent/model picker (ctrl+l in the TUI), what goes into every
// session (smithy's MCP server and skills), what each harness has installed, the guard, model roles,
// keys and every config key: one section at a time, picked from the side list (#/settings/<id>).
// back is the route Settings was opened from (main.tsx keeps it), New session when there is none.
const back = () => (window as { smithyBack?: string }).smithyBack || "#/";
const goBack = () => void (location.hash = back());

// primeSetup reads the agents before Settings mounts (the sidebar's server switch waits for it), so
// the page paints whole; the first mount takes it and loads afresh anyway.
let primed: S | null = null;
let primedSt: Settings | null = null;
let servers: typeof import("./servers") | null = null;
export const primeSetup = () =>
  Promise.all([loadSetup().then((x) => void (primed = x)), loadSettings().then((x) => void (primedSt = x)), import("./servers").then((m) => m.primeServers().then(() => void (servers = m)))]).catch(() => {});

export default function Setup() {
  const [s, setS] = useState<S | null>(() => {
    const p = primed;
    primed = null;
    return p;
  });
  const [g, setG] = useState<Guard | null>(null);
  const [st, setSt] = useState<Settings | null>(() => {
    const p = primedSt;
    primedSt = null;
    return p;
  });
  const [stErr, setStErr] = useState("");
  const [e, setE] = useState("");
  const [q, setQ] = useState("");
  const [version, setVersion] = useState("");
  const [open, setOpen] = useState("");
  const [out, setOut] = useState("");
  const [busy, setBusy] = useState("");
  const [loc] = useHashLocation();
  const loadSt = () => loadSettings().then(setSt, (x) => setStErr(err(x)));
  const load = () => {
    loadSetup().then(setS, (x) => setE(err(x)));
    getJSON<Partial<Guard>>("/v1/guard")
      .then((x) => x && setG({ enabled: !!x.enabled, block: x.block ?? [], allow: x.allow ?? [], fetch_block: x.fetch_block ?? [], fetch_allow: x.fetch_allow ?? [], suggested: x.suggested ?? [] }))
      .catch(() => {});
    loadSt();
    getJSON<{ version?: string }>("/v1/state").then((x) => setVersion(x?.version ?? ""), () => {});
    refresh();
  };
  useEffect(load, []);
  const sid = sectionOf(loc);
  // A new section keeps the page where it is (the side list is sticky); only when the reader had
  // scrolled past the section's top does the content come back up to it, never further.
  useEffect(() => {
    const tabs = document.querySelector<HTMLElement>(".set-tabs");
    const sc = tabs?.closest<HTMLElement>(".scroll");
    const above = tabs && sc ? tabs.getBoundingClientRect().top - sc.getBoundingClientRect().top : 0;
    if (sc && above < 0) sc.scrollTop += above;
  }, [sid]);
  // On a wide window the app sidebar becomes Settings' own (main.tsx leaves #set-side empty for it).
  const [side, setSide] = useState<HTMLElement | null>(null);
  const [sheet, setSheet] = useState(false);
  useLayoutEffect(() => setSide(document.getElementById("set-side")), []);
  // Esc goes back to where Settings was opened from, unless a field, menu or dialog has it.
  useEffect(() => {
    const k = (x: KeyboardEvent) => {
      const t = x.target as HTMLElement;
      if (x.key !== "Escape" || x.defaultPrevented || t.closest("input, textarea, select, [role=dialog], [role=listbox], [role=menu]")) return;
      if (document.querySelector("[role=dialog], [role=listbox]")) return;
      goBack();
    };
    document.addEventListener("keydown", k);
    return () => document.removeEventListener("keydown", k);
  }, []);
  const filter = (cls: string) => (
    <Input size="sm" className={cls} type="search" aria-label="Filter settings" placeholder="Filter settings" value={q} onInput={(x) => setQ(x.currentTarget.value)} spellcheck={false} />
  );
  if (e && !s) return <section class="page"><Notice variant="danger">Could not read the agents: {e}</Notice></section>;
  if (!s) return <Loading label="Reading the agents" />;
  const say = (m: string) => void notify(m);
  const saved = (m: string) => (say(m), loadSt());
  const ctx: Ctx = { agents: s.agents, rows: st?.settings ?? [], onSaved: saved };
  const groups = configGroups(st?.settings ?? []);
  const nav = sections(groups);
  const sec = nav.find((x) => x.id === sectionOf(loc))?.id ?? "agents";
  const pick = (id: string) => (setQ(""), navigate("/settings/" + id, { replace: true }));
  const found = groups.flatMap((x) => x.rows).filter((r) => matchesRow(r, q));
  const rowsOf = (id: string) => groups.find((x) => x.id === id)?.rows ?? [];
  const kit = async (k: S["kit"]) => {
    setS({ ...s, kit: k });
    await setKit(k).catch((x) => setE(err(x)));
    load();
  };
  const install = async () => {
    setBusy("install");
    setOut("Installing smithy skills into every detected harness…");
    setOut(await installSkills().then((r) => r.output.trim() || "Done.", (x) => "Install failed: " + err(x)));
    setBusy("");
    load();
  };
  const addHosts = async () => {
    setBusy("hosts");
    await postJSON("/v1/guard/suggested").catch(() => {});
    setBusy("");
    load();
  };
  const ready = s.agents.filter((a) => a.ready).length;
  const rows = (list: Ready[]) => (
    <div class="card">
      {list.map((r) => <AgentRow key={r.name} r={r} s={s} open={open === r.name} onOpen={() => setOpen(open === r.name ? "" : r.name)} onSaved={() => { setOpen(""); load(); }} />)}
    </div>
  );
  const missing = g?.suggested.filter((h) => !h.added) ?? [];
  const label = nav.find((x) => x.id === sec)?.label ?? "";
  // The sheet head names the section after "Settings" and, where a change is kept at once, says so.
  const slot = document.getElementById("head-slot");
  const saves = !!q.trim() || sec === "appearance" || sec === "kit" || !!rowsOf(sec).length;

  let body;
  if (NEEDS_TOKEN.has(sec) && !st) body = stErr ? <p class="t3">{"This section needs this machine's daemon token: " + stErr}</p> : <Loading page={false} label="Reading the settings" />;
  else if (sec === "agents")
    body = (
      <>
        <div id="set-agents"><SectionHeader as="h3" title="Agent CLIs" />{rows(s.agents.filter((a) => a.kind === "cli"))}</div>
        <div><SectionHeader as="h3" title="API agents" />{rows(s.agents.filter((a) => a.kind === "api"))}</div>
        {st && <Suspense fallback={null}><Providers st={st} onSaved={(m) => (saved(m), load())} /></Suspense>}
      </>
    );
  else if (sec === "kit")
    body = (
      <div class="card" id="set-skills">
        <div class="kv">
          <Checkbox checked={s.kit.mcp} onChange={() => kit({ ...s.kit, mcp: !s.kit.mcp })}
            label={<><span style="font-weight:500">smithy MCP server</span> <span class="t3">board, cards and decisions as tools</span></>} />
        </div>
        {s.skills.map((k) => (
          <div class="kv">
            <Checkbox checked={s.kit.skills.includes(k)} onChange={() => kit(toggleSkill(s.kit, k))}
              label={<><span class="mono" style="font-weight:500">{k}</span> <span class="t3">skill</span></>} />
          </div>
        ))}
        {!s.skills.length && <p class="hint">No smithy skills installed yet.</p>}
      </div>
    );
  else if (sec === "harnesses")
    body = (
      <div>
        <div class="scrollx harness-table">
          <Table density="comfortable" rowKey="harness" rows={s.harnesses}
            columns={[
              { key: "harness", label: "Harness", width: "24%", render: (h) => <span class="hn">{h.harness}<Badge variant={!h.present ? "neutral" : h.missing.length ? "warning" : "success"}>{!h.present ? "not installed" : h.missing.length ? "needs skills" : "ready"}</Badge></span> },
              { key: "smithy", label: "smithy skills", width: "14%", align: "end", render: (h) => (h.present ? <span class="num" title={h.missing.length ? "missing: " + h.missing.join(", ") : ""}>{h.smithy.length}/{h.smithy.length + h.missing.length}</span> : <span class="t3">–</span>) },
              { key: "other", label: "Other skills", width: "14%", align: "end", render: (h) => (h.present ? <span class="num">{h.other.length}</span> : <span class="t3">–</span>) },
              { key: "mcp", label: "MCP servers", render: (h) => (h.present ? (h.mcp_error ? <span class="mcp-err" title={h.mcp_error}><span aria-hidden="true">⚠</span>{h.mcp_error}</span> : <span class="t2">{h.mcp.join(", ") || "none"}</span>) : "") },
            ]} />
        </div>
        <div class="btns harness-act">
          <Button size="sm" loading={busy === "install"} labels={{ loading: "Installing" }} onClick={install}>Install or update smithy skills</Button>
          <span class="t3 small">checksum-checked, into every detected harness</span>
        </div>
        {out && <div role="status" style="margin-top:12px"><CodeBlock code={out} wrap /></div>}
      </div>
    );
  else if (sec === "keys") body = <Keys st={st!} onSaved={saved} />;
  else if (sec === "doctor") body = <Doctor />;
  else
    body = (
      <>
        {sec === "appearance" && <Appearance st={st} rows={rowsOf(sec)} ctx={ctx} onMsg={say} />}
        {sec === "serve" && <><ServiceSwitches wide /><Serve st={st!} onSaved={saved} /></>}
        {sec === "notify" && <><DesktopNotify onMsg={say} /><PushDevice onMsg={say} /><Channels /></>}
        {sec === "models" && <Suspense fallback={<Loading page={false} label="Reading the roles" />}><Roles st={st!} agents={s.agents} onSaved={saved} /></Suspense>}
        {sec === "servers" && (servers ? <servers.ServersSection onSaved={say} /> : <Suspense fallback={<Loading page={false} label="Reading the servers" />}><ServersSection onSaved={say} /></Suspense>)}
        {sec === "devices" && <Suspense fallback={<Loading page={false} label="Reading the devices" />}><DevicesSection onSaved={say} /></Suspense>}
        {sec === "storage" && <Suspense fallback={<Loading page={false} label="Measuring the storage" />}><Storage onMsg={say} /></Suspense>}
        {sec === "advanced" && g && (
          <div class="card">
            <div class="kv"><St s={g.enabled ? "ready" : "idle"} word={g.enabled ? "on" : "off"} /><span>Dangerous-command guard</span><span class="sp" /><span class="mono t3">{g.block.length} blocked · {g.allow.length} allowed</span></div>
            <div class="kv"><span style="width:52px" /><span>Fetch allowlist</span><span class="sp" /><span class="mono t3">{g.fetch_allow.length} hosts · {g.fetch_block.length} blocked</span></div>
            {!!missing.length && (
              <div class="kv" style="flex-wrap:wrap">
                <span class="t2">Suggested hosts not allowed yet: <span class="mono">{missing.slice(0, 4).map((h) => h.host).join(", ")}{missing.length > 4 ? ` and ${missing.length - 4} more` : ""}</span></span>
                <span class="sp" />
                <Button size="sm" loading={busy === "hosts"} onClick={addHosts}>Add {missing.length} suggested</Button>
              </div>
            )}
          </div>
        )}
        {sec !== "appearance" && <ConfigRows id={sec} rows={rowsOf(sec)} ctx={ctx} />}
      </>
    );

  // The section list: the app sidebar's place on a wide window, a Select under 760px.
  const sideBody = (
    <>
      <a class="set-back" href={back()} onClick={(x) => (x.preventDefault(), goBack())}><I n="chev" sm />Back<kbd>esc</kbd></a>
      <label class="set-find"><I n="search" sm />{filter("set-side-filter")}</label>
      <SlideNav class="set-nav" label="Settings sections">
        {nav.map((x, i) => (
          <>
            {x.group && x.group !== nav[i - 1]?.group && <h5>{x.group}</h5>}
            <a href={"#/settings/" + x.id} aria-current={!q.trim() && x.id === sec ? "page" : undefined} onClick={(ev) => (ev.preventDefault(), pick(x.id))}>{x.label}</a>
          </>
        ))}
      </SlideNav>
      <p class="t3 small mono set-ver">{versionLine(version)}</p>
    </>
  );
  return (
    <section class="page set-page" data-sec={sec} aria-label="Settings">
      <header>
        <h2>Settings</h2>
        {s.chosen ? (
          <p>{ready} of {s.agents.length} agents ready · new sessions start with {agentName(s.default.agent)}{s.default.model ? " · " + s.default.model : ""}</p>
        ) : (
          <p>{ready} of {s.agents.length} agents ready · pick the one new sessions start with under Agents (or <Kbd keys="ctrl+l" /> in the TUI)</p>
        )}
      </header>
      {e && <Notice variant="danger">{e}</Notice>}
      <div class="set-jump">
        <Select size="sm" ariaLabel="Settings section" value={sec} options={nav.map((x) => ({ value: x.id, label: x.label }))} onValueChange={pick} />
      </div>
      <Button size="sm" variant="secondary" className="set-open" aria-haspopup="dialog" aria-expanded={sheet} onClick={() => setSheet(true)}><I n="menu" sm />{label}</Button>
      {sheet && createPortal(
        <>
          <div class="scrim set-scrim" onClick={() => setSheet(false)} />
          <div class="set-side set-sheet" role="dialog" aria-modal="true" aria-label="Settings sections" ref={(el) => void (el && !el.contains(document.activeElement) && el.querySelector<HTMLElement>("[aria-current=page], a")?.focus())}
            onKeyDown={(x) => x.key === "Escape" && (x.preventDefault(), setSheet(false))} onClick={(x) => (x.target as HTMLElement).closest("a") && setSheet(false)}>
            {sideBody}
          </div>
        </>, document.body)}
      {filter("set-filter")}
      <div class="set-body">
        {q.trim() ? (found.length ? <ConfigRows id="filter" rows={found} ctx={ctx} /> : <p class="hint">No setting matches “{q.trim()}”.</p>) : body}
      </div>
      <p class="t3 small mono about set-about" aria-label="About">{versionLine(version)}</p>
      {side && createPortal(sideBody, side)}
      {slot && createPortal(
        <>
          <span class="set-crumb"><span aria-hidden="true">/</span><b>{q.trim() ? "Filter" : label}</b></span>
          <span class="sp" data-tauri-drag-region />
          {saves && <span class="set-saved">Saved as you change it</span>}
        </>, slot)}
    </section>
  );
}
