import { Badge } from "@zovaris/sephiro/badge";
import { Button } from "@zovaris/sephiro/button";
import { Checkbox } from "@zovaris/sephiro/checkbox";
import { Kbd } from "@zovaris/sephiro/kbd";
import { CodeBlock } from "@zovaris/sephiro/code-block";
import { Notice } from "@zovaris/sephiro/notice";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import { Table } from "@zovaris/sephiro/table";
import "@zovaris/sephiro/css/badge.css";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/checkbox.css";
import "@zovaris/sephiro/css/kbd.css";
import "@zovaris/sephiro/css/code-block.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/section-header.css";
import "@zovaris/sephiro/css/table.css";
import { useEffect, useState } from "preact/hooks";
import { api } from "../lib/auth";
import { loadSetup as refresh } from "../lib/live";
import { choice, installSkills, isDefault, loadSetup, type Ready, setDefault, setKit, type Setup as S, toggleSkill } from "../lib/setup";
import { ModelSelect } from "../features/chat/modelselect";
import { agentName } from "../lib/store";
import { St } from "../components/ui";
import Splash from "../components/splash";
import { More } from "./settingsparts";
import { Skeleton } from "../components/skeleton";

type Guard = { enabled: boolean; block: string[]; allow: string[]; fetch_block: string[]; fetch_allow: string[]; suggested: { host: string; added: boolean }[] };

function AgentRow({ r, s, open, onOpen, onSaved }: { r: Ready; s: S; open: boolean; onOpen: () => void; onSaved: () => void }) {
  const cur = s.chosen && isDefault(r, s.default);
  const [model, setModel] = useState(cur ? (r.kind === "api" ? s.default.agent.split("/").slice(1).join("/") : s.default.model ?? "") : "");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const use = async (e: Event) => {
    e.preventDefault();
    const c = choice(r, model);
    if (!c) return setErr("An API agent needs a model.");
    setBusy(true);
    setErr("");
    try {
      await setDefault(c);
      onSaved();
    } catch (x) {
      setErr(String((x as Error).message ?? x));
    }
    setBusy(false);
  };
  return (
    <>
      <button class="row2" aria-expanded={r.ready ? open : undefined} onClick={onOpen} disabled={!r.ready} style={r.ready ? "" : "cursor:default"}>
        <div class="top2">
          <span style="font-weight:500">{agentName(r.name)}</span>
          {cur && <Badge variant="accent">default{s.default.model ? " · " + s.default.model : ""}</Badge>}
          <span class="sp" />
          <St s={r.ready ? "ready" : "missing"} />
        </div>
        <span class="mono t3" style="font-size:12px">{r.ready ? r.detail : r.fix || r.detail}</span>
      </button>
      {open && r.ready && (
        <form class="model" onSubmit={use} style="padding-left:12px;flex-wrap:wrap">
          <ModelSelect agent={r} value={model} onChange={setModel} id={"model-" + r.name} label={`Model for ${agentName(r.name)}`} />
          <Button variant="primary" size="sm" type="submit" loading={busy} labels={{ loading: "Saving" }}>Use for new sessions</Button>
          {err && <Notice variant="danger">{err}</Notice>}
        </form>
      )}
    </>
  );
}

// Settings is first run and the agent/model picker (ctrl+l in the TUI), what goes into every
// session (smithy's MCP server and skills), what each harness has installed, and the guard.
export default function Setup() {
  const [s, setS] = useState<S | null>(null);
  const [g, setG] = useState<Guard | null>(null);
  const [err, setErr] = useState("");
  const [open, setOpen] = useState("");
  const [out, setOut] = useState("");
  const [busy, setBusy] = useState("");
  const load = () => {
    loadSetup().then(setS, (e) => setErr(String(e.message ?? e)));
    api("/v1/guard")
      .then((r) => (r.ok ? r.json() : null))
      .then((x) => x && setG({ enabled: !!x.enabled, block: x.block ?? [], allow: x.allow ?? [], fetch_block: x.fetch_block ?? [], fetch_allow: x.fetch_allow ?? [], suggested: x.suggested ?? [] }))
      .catch(() => {});
    refresh();
  };
  useEffect(load, []);
  if (err && !s) return <section class="page"><Notice variant="danger">Could not read the agents: {err}</Notice></section>;
  if (!s) return <Skeleton shape="form" label="Reading the agents" />;
  const kit = async (k: S["kit"]) => {
    setS({ ...s, kit: k });
    await setKit(k).catch((e) => setErr(String((e as Error).message ?? e)));
    load();
  };
  const install = async () => {
    setBusy("install");
    setOut("Installing smithy skills into every detected harness…");
    setOut(await installSkills().then((r) => r.output.trim() || "Done.", (e) => "Install failed: " + String((e as Error).message ?? e)));
    setBusy("");
    load();
  };
  const addHosts = async () => {
    setBusy("hosts");
    await api("/v1/guard/suggested", { method: "POST", headers: { "Content-Type": "application/json" }, body: "{}" }).catch(() => {});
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
  return (
    <section class="page" aria-label="Settings">
      <header>
        {s.chosen ? (
          <><h2>Settings</h2><p>{ready} of {s.agents.length} agents ready · new sessions start with {agentName(s.default.agent)}{s.default.model ? " · " + s.default.model : ""}</p></>
        ) : (
          <><Splash /><h2>Welcome to smithy</h2><p>These are the agents on this machine. Pick the one new sessions start with; you can change it here or with <Kbd keys="ctrl+l" /> in the TUI.</p></>
        )}
      </header>
      {err && <Notice variant="danger">{err}</Notice>}
      <div id="set-agents"><SectionHeader as="h3" title="Agent CLIs" />{rows(s.agents.filter((a) => a.kind === "cli"))}</div>
      <div><SectionHeader as="h3" title="API keys" />{rows(s.agents.filter((a) => a.kind === "api"))}</div>
      <div id="set-skills">
        <SectionHeader as="h3" title="Injected into every session" />
        <div class="card">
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
          {!s.skills.length && <p class="hint" style="padding:12px">No smithy skills installed yet.</p>}
        </div>
      </div>
      <div>
        <SectionHeader as="h3" title="Installed per harness" />
        <div class="card scrollx">
          <Table density="compact" rowKey="harness" rows={s.harnesses}
            columns={[
              { key: "harness", label: "Harness", render: (h) => (h.present ? <St s={h.missing.length ? "needs_you" : "ready"} word={h.harness} /> : <St s="idle" word={h.harness} />) },
              { key: "smithy", label: "smithy skills", render: (h) => (h.present ? <span title={h.missing.length ? "missing: " + h.missing.join(", ") : ""}>{h.smithy.length}/{h.smithy.length + h.missing.length}</span> : <span class="t3">not installed</span>) },
              { key: "other", label: "Other skills", render: (h) => (h.present ? h.other.length : "") },
              { key: "mcp", label: "MCP servers", render: (h) => (h.present ? <span class={h.mcp_error ? "err" : "t2"}>{h.mcp_error ?? (h.mcp.join(", ") || "none")}</span> : "") },
            ]} />
        </div>
        <div class="btns" style="margin-top:12px;align-items:center">
          <Button loading={busy === "install"} labels={{ loading: "Installing" }} onClick={install}>Install or update smithy skills</Button>
          <span class="t3" style="font-size:12px">checksum-checked, into every detected harness</span>
        </div>
        {out && <div role="status" style="margin-top:12px"><CodeBlock code={out} wrap /></div>}
      </div>
      {g && (
        <div>
          <SectionHeader as="h3" title="Guard" />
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
        </div>
      )}
      <More />
    </section>
  );
}
