import { Badge } from "@zovaris/sephiro/badge";
import { Button } from "@zovaris/sephiro/button";
import { Checkbox } from "@zovaris/sephiro/checkbox";
import { Input } from "@zovaris/sephiro/input";
import { Kbd } from "@zovaris/sephiro/kbd";
import { CodeBlock } from "@zovaris/sephiro/code-block";
import { Notice } from "@zovaris/sephiro/notice";
import { Select } from "@zovaris/sephiro/select";
import "@zovaris/sephiro/css/badge.css";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/checkbox.css";
import "@zovaris/sephiro/css/input.css";
import "@zovaris/sephiro/css/kbd.css";
import "@zovaris/sephiro/css/code-block.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/select.css";
import { createPortal, lazy, Suspense } from "preact/compat";
import { useEffect, useLayoutEffect, useState } from "preact/hooks";
import { SlideNav } from "../components/slidenav";
import { navigate, useHashLocation } from "wouter-preact/use-hash-location";
import { getJSON, postJSON } from "../lib/client";
import { loadSetup as refresh } from "../lib/live";
import { loadSettings, type Settings } from "../lib/actions";
import {
  choice,
  installAgent,
  installSkills,
  isDefault,
  loadSetup,
  type Ready,
  setDefault,
  setKit,
  type Setup as S,
  toggleSkill,
} from "../lib/setup";
import { configGroups, matchesRow, openSection, saveNote, sectionOf, sections } from "../lib/settingsnav";
import { fails, notify } from "../lib/notify";
import { ModelSelect } from "../features/chat/modelselect";
import { agentName } from "../lib/store";
import { versionLine } from "../lib/parity";
import { St } from "../components/ui";
import { I } from "../components/icons";
import { SecIcon } from "./settingsicons";
import {
  Appearance,
  ConfigRows,
  type Ctx,
  DesktopNotify,
  Doctor,
  err,
  Keys,
  PartedRows,
  PushDevice,
  Serve,
} from "./settingsparts";
import { Loading } from "../components/loading";
import { ServiceSwitches } from "../components/services";

const Roster = lazy(() => import("./roster"));
const ServersSection = lazy(() => import("./servers").then((m) => ({ default: m.ServersSection })));
const DevicesSection = lazy(() => import("./servers").then((m) => ({ default: m.DevicesSection })));
const Channels = lazy(() => import("./channels"));
const Storage = lazy(() => import("./storage"));

type Guard = {
  enabled: boolean;
  block: string[];
  allow: string[];
  fetch_block: string[];
  fetch_allow: string[];
  suggested: { host: string; added: boolean }[];
};

function AgentRow({
  r,
  s,
  open,
  onOpen,
  onSaved,
}: {
  r: Ready;
  s: S;
  open: boolean;
  onOpen: () => void;
  onSaved: () => void;
}) {
  const cur = s.chosen && isDefault(r, s.default);
  const [model, setModel] = useState(
    cur ? (r.kind === "api" ? s.default.agent.split("/").slice(1).join("/") : (s.default.model ?? "")) : "",
  );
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
  // A row like every settings row: the name (and "default") over its path or install command, the
  // status on the right edge with the one action that fits it.
  const name = r.display || agentName(r.name);
  const copy = () =>
    navigator.clipboard
      .writeText(r.fix || r.detail)
      .then(() => void notify("Install command copied"), fails("Could not copy"));
  // install runs the catalog command once the user has seen it in the confirm; the daemon refuses
  // anything else. A CLI on a PATH the daemon lacks stays missing, and the user is told so.
  const install = async () => {
    if (!confirm(`Install ${name} on this machine by running:\n\n${r.fix}\n\nContinue?`)) return;
    setBusy(true);
    setE("");
    await installAgent(r.name).then(
      (x) => {
        if (!x.found)
          void notify(
            `${name} installed, but this smithy can't find it on its PATH yet. Add its folder and restart smithy.`,
          );
        setBusy(false);
        onSaved();
      },
      (x) => {
        setBusy(false);
        setE(err(x));
      },
    );
  };
  return (
    <>
      <div class="kv agent-row">
        <span class="lbl">
          <b>
            {name}
            {cur && <Badge variant="accent">default{s.default.model ? " · " + s.default.model : ""}</Badge>}
          </b>
          <span class="t3 mono">{r.ready ? r.detail : r.fix || r.detail}</span>
        </span>
        <St s={r.ready ? "ready" : "missing"} />
        {r.ready ? (
          <Button size="sm" aria-expanded={open} onClick={onOpen}>
            {cur ? "Change model" : "Use"}
          </Button>
        ) : r.kind === "api" ? (
          <Button size="sm" onClick={() => navigate("/settings/keys", { replace: true })}>
            Set key
          </Button>
        ) : r.installable ? (
          <span class="btns">
            <Button
              size="sm"
              title={`Runs: ${r.fix}`}
              loading={busy}
              labels={{ loading: "Installing" }}
              disabled={busy}
              onClick={install}
            >
              Install
            </Button>
            <Button
              size="sm"
              variant="quiet"
              aria-label={`Copy the install command for ${name}`}
              title={r.fix}
              onClick={copy}
            >
              Copy
            </Button>
          </span>
        ) : (
          <Button size="sm" disabled={!r.fix} title={r.fix} onClick={copy}>
            Copy install
          </Button>
        )}
      </div>
      {open && r.ready && (
        <form class="model" onSubmit={use}>
          <ModelSelect agent={r} value={model} onChange={setModel} id={"model-" + r.name} label={`Model for ${name}`} />
          <Button variant="primary" size="sm" type="submit" loading={busy} labels={{ loading: "Saving" }}>
            Use for new sessions
          </Button>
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
  Promise.all([
    loadSetup().then((x) => void (primed = x)),
    loadSettings().then((x) => void (primedSt = x)),
    import("./servers").then((m) => m.primeServers().then(() => void (servers = m))),
  ]).catch(() => {});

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
      .then(
        (x) =>
          x &&
          setG({
            enabled: !!x.enabled,
            block: x.block ?? [],
            allow: x.allow ?? [],
            fetch_block: x.fetch_block ?? [],
            fetch_allow: x.fetch_allow ?? [],
            suggested: x.suggested ?? [],
          }),
      )
      .catch(() => {});
    loadSt();
    getJSON<{ version?: string }>("/v1/state").then(
      (x) => setVersion(x?.version ?? ""),
      () => {},
    );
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
  useLayoutEffect(() => setSide(document.getElementById("set-side")), []);
  // Esc goes back to where Settings was opened from, unless a field, menu or dialog has it.
  useEffect(() => {
    const k = (x: KeyboardEvent) => {
      const t = x.target as HTMLElement;
      if (
        x.key !== "Escape" ||
        x.defaultPrevented ||
        t.closest("input, textarea, select, [role=dialog], [role=alertdialog], [role=listbox], [role=menu]")
      )
        return;
      if (document.querySelector("[role=dialog], [role=alertdialog], [role=listbox]")) return;
      goBack();
    };
    document.addEventListener("keydown", k);
    return () => document.removeEventListener("keydown", k);
  }, []);
  const filter = (cls: string) => (
    <Input
      size="sm"
      className={cls}
      type="search"
      aria-label="Filter settings"
      placeholder="Filter settings"
      value={q}
      onInput={(x) => setQ(x.currentTarget.value)}
      spellcheck={false}
    />
  );
  if (e && !s)
    return (
      <section class="page">
        <Notice variant="danger">Could not read the agents: {e}</Notice>
      </section>
    );
  if (!s) return <Loading label="Reading the agents" />;
  const say = (m: string) => void (m && notify(m));
  const saved = (m: string) => (say(m), loadSt());
  const ctx: Ctx = { agents: s.agents, rows: st?.settings ?? [], onSaved: saved };
  const groups = configGroups(st?.settings ?? []);
  const nav = sections(groups);
  const sec = openSection(loc, nav);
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
    setOut(
      await installSkills().then(
        (r) => r.output.trim() || "Done.",
        (x) => "Install failed: " + err(x),
      ),
    );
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
  const rows = (list: Ready[]) =>
    list.map((r) => (
      <AgentRow
        key={r.name}
        r={r}
        s={s}
        open={open === r.name}
        onOpen={() => setOpen(open === r.name ? "" : r.name)}
        onSaved={() => {
          setOpen("");
          load();
        }}
      />
    ));
  const missing = g?.suggested.filter((h) => !h.added) ?? [];
  const label = nav.find((x) => x.id === sec)?.label ?? "";
  // The sheet head names the section after "Settings" and, where a change is kept at once, says so.
  const slot = document.getElementById("head-slot");
  const note = saveNote(sec, q, rowsOf(sec).length);

  let body;
  if (NEEDS_TOKEN.has(sec) && !st)
    body = stErr ? (
      <p class="t3">{"This section needs this machine's daemon token: " + stErr}</p>
    ) : (
      <Loading page={false} label="Reading the settings" />
    );
  else if (sec === "agents")
    body = (
      <>
        <div class="set-rows" id="set-agents">
          <h4 class="set-h">Agent CLIs</h4>
          {rows(s.agents.filter((a) => a.kind === "cli"))}
          <h4 class="set-h">API agents</h4>
          {rows(s.agents.filter((a) => a.kind === "api"))}
        </div>
      </>
    );
  else if (sec === "kit")
    body = (
      <div class="card" id="set-skills">
        <div class="kv">
          <Checkbox
            checked={s.kit.mcp}
            onChange={() => kit({ ...s.kit, mcp: !s.kit.mcp })}
            label={
              <>
                <span style="font-weight:500">smithy MCP server</span>{" "}
                <span class="t3">board, cards and decisions as tools</span>
              </>
            }
          />
        </div>
        {s.skills.map((k) => (
          <div class="kv">
            <Checkbox
              checked={s.kit.skills.includes(k)}
              onChange={() => kit(toggleSkill(s.kit, k))}
              label={
                <>
                  <span class="mono" style="font-weight:500">
                    {k}
                  </span>{" "}
                  <span class="t3">skill</span>
                </>
              }
            />
          </div>
        ))}
        {!s.skills.length && <p class="hint">No smithy skills installed yet.</p>}
      </div>
    );
  else if (sec === "harnesses")
    body = (
      <div class="set-rows" id="set-harnesses">
        <h4 class="set-h">Harnesses</h4>
        {s.harnesses.map((h) => (
          <div class="kv">
            <span class="lbl">
              <b>{h.harness}</b>
              <span class="t3">
                {h.present
                  ? `${h.smithy.length}/${h.smithy.length + h.missing.length} smithy skills · ${h.other.length} other · MCP: ${h.mcp.join(", ") || "none"}`
                  : "Not installed on this machine."}
              </span>
              {h.present && !!h.missing.length && <span class="t3">Missing: {h.missing.join(", ")}</span>}
              {h.present && h.mcp_error && (
                <span class="set-warn">
                  <span aria-hidden="true">⚠</span> {h.mcp_error}
                </span>
              )}
            </span>
            <St
              s={!h.present ? "idle" : h.missing.length ? "needs_you" : "ready"}
              word={!h.present ? "not installed" : h.missing.length ? "needs skills" : "ready"}
            />
          </div>
        ))}
        <div class="kv">
          <span class="lbl">
            <b>smithy skills</b>
            <span class="t3">Installs or updates them in every harness above, checksum-checked.</span>
          </span>
          <Button size="sm" loading={busy === "install"} labels={{ loading: "Installing" }} onClick={install}>
            Install or update
          </Button>
        </div>
        {out && (
          <div role="status" style="margin-top:12px">
            <CodeBlock code={out} wrap />
          </div>
        )}
      </div>
    );
  else if (sec === "keys") body = <Keys st={st!} onSaved={saved} />;
  else if (sec === "doctor") body = <Doctor />;
  else
    body = (
      <>
        {sec === "appearance" && <Appearance st={st} rows={rowsOf(sec)} ctx={ctx} onMsg={say} />}
        {sec === "serve" && (
          <>
            <ServiceSwitches wide />
            <Serve st={st!} onSaved={saved} />
          </>
        )}
        {sec === "notify" && (
          <>
            <DesktopNotify onMsg={say} />
            <PushDevice onMsg={say} />
            <Suspense fallback={<Loading page={false} label="Reading the channels" />}>
              <Channels st={st} onMsg={say} />
            </Suspense>
          </>
        )}
        {sec === "models" && (
          <Suspense fallback={<Loading page={false} label="Reading the roster" />}>
            <Roster st={st!} onSaved={saved} onReload={load} />
          </Suspense>
        )}
        {sec === "servers" &&
          (servers ? (
            <servers.ServersSection onSaved={say} />
          ) : (
            <Suspense fallback={<Loading page={false} label="Reading the servers" />}>
              <ServersSection onSaved={say} />
            </Suspense>
          ))}
        {sec === "devices" && (
          <Suspense fallback={<Loading page={false} label="Reading the devices" />}>
            <DevicesSection onSaved={say} />
          </Suspense>
        )}
        {sec === "storage" && (
          <Suspense fallback={<Loading page={false} label="Measuring the storage" />}>
            <Storage onMsg={say} />
          </Suspense>
        )}
        {sec !== "appearance" && (
          <PartedRows
            id={sec}
            rows={rowsOf(sec)}
            ctx={ctx}
            after={{
              Guard: !!missing.length && (
                <div class="kv" id="set-guard-hosts">
                  <span class="lbl">
                    <b>Suggested sites</b>
                    <span class="t3">
                      Not allowed yet:{" "}
                      <span class="mono">
                        {missing
                          .slice(0, 3)
                          .map((h) => h.host)
                          .join(", ")}
                        {missing.length > 3 ? ` and ${missing.length - 3} more` : ""}
                      </span>
                    </span>
                  </span>
                  <Button size="sm" loading={busy === "hosts"} onClick={addHosts}>
                    Allow {missing.length}
                  </Button>
                </div>
              ),
            }}
          />
        )}
      </>
    );

  // The section list: the app sidebar's place on a wide window, a Select under 760px.
  const sideBody = (
    <>
      <a class="set-back" href={back()} onClick={(x) => (x.preventDefault(), goBack())}>
        <I n="chev" sm />
        Back<kbd>esc</kbd>
      </a>
      <label class="set-find">
        <I n="search" sm />
        {filter("set-side-filter")}
      </label>
      <SlideNav class="set-nav" label="Settings sections">
        {nav.map((x, i) => (
          <>
            {x.group && x.group !== nav[i - 1]?.group && <h5>{x.group}</h5>}
            <a
              href={"#/settings/" + x.id}
              aria-current={!q.trim() && x.id === sec ? "page" : undefined}
              onClick={(ev) => (ev.preventDefault(), pick(x.id))}
            >
              <SecIcon id={x.id} />
              {x.label}
            </a>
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
          <p>
            {ready} of {s.agents.length} agents ready · new sessions start with {agentName(s.default.agent)}
            {s.default.model ? " · " + s.default.model : ""}
          </p>
        ) : (
          <p>
            {ready} of {s.agents.length} agents ready · pick the one new sessions start with under Agents (or{" "}
            <Kbd keys="ctrl+l" /> in the TUI)
          </p>
        )}
      </header>
      {e && <Notice variant="danger">{e}</Notice>}
      <div class="set-jump">
        <Select
          size="sm"
          ariaLabel="Settings section"
          value={sec}
          options={nav.map((x) => ({ value: x.id, label: x.label }))}
          onValueChange={pick}
        />
      </div>
      {filter("set-filter")}
      <div class="set-body">
        {q.trim() ? (
          found.length ? (
            <ConfigRows id="filter" rows={found} ctx={ctx} />
          ) : (
            <p class="hint">No setting matches “{q.trim()}”.</p>
          )
        ) : (
          body
        )}
      </div>
      <p class="t3 small mono about set-about" aria-label="About">
        {versionLine(version)}
      </p>
      {side && createPortal(sideBody, side)}
      {slot &&
        createPortal(
          <>
            <span class="set-crumb">
              <span aria-hidden="true">/</span>
              <b>{q.trim() ? "Filter" : label}</b>
            </span>
            <span class="sp" data-tauri-drag-region />
            {note && <span class="set-saved">{note}</span>}
          </>,
          slot,
        )}
    </section>
  );
}
