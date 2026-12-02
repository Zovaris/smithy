// Model roles in Settings, its own lazy chunk: per role the chain as ordered chips (primary first,
// reorder, remove), an agent-then-model picker to add an entry (the new-session model list), and the
// custom providers an entry can name (URL here, key in the auth store).
import { Button } from "@zovaris/sephiro/button";
import { IconButton } from "@zovaris/sephiro/icon-button";
import { Input } from "@zovaris/sephiro/input";
import { PasswordField } from "@zovaris/sephiro/password-field";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import { Select } from "@zovaris/sephiro/select";
import "@zovaris/sephiro/css/icon-button.css";
import { useEffect, useState } from "preact/hooks";
import { type Settings, setKey, setSetting, unsetSetting } from "../lib/actions";
import { addEntry, chainOf, entryOf, moveEntry, providersOf, removeEntry, ROLES, validEntry } from "../lib/roles";
import type { Ready } from "../lib/setup";
import { agentName } from "../lib/store";
import { ModelSelect } from "../features/chat/modelselect";

const err = (e: unknown) => String((e as Error).message ?? e);
const OTHER = "\u0000other";

// Picker adds one entry: an installed agent (or a custom provider, or session), then its model.
function Picker({ role, agents, provs, onAdd }: { role: string; agents: Ready[]; provs: string[]; onAdd: (e: string) => void }) {
  const [a, setA] = useState("");
  const [m, setM] = useState("");
  const [typed, setTyped] = useState("");
  const ready = agents.filter((x) => x.ready);
  const opts = [
    ...ready.map((x) => ({ value: x.name, label: x.kind === "api" ? x.name : agentName(x.name) })),
    ...provs.map((p) => ({ value: p, label: p + " (provider)" })),
    ...(role === "btw" ? [{ value: "session", label: "session (the session's own model)" }] : []),
    { value: OTHER, label: "Other: type an entry" },
  ];
  const r = ready.find((x) => x.name === a);
  const entry = a === OTHER ? typed.trim() : r ? entryOf(a, r.kind, m) : a ? entryOf(a, "cli", m) : "";
  const add = (e: Event) => {
    e.preventDefault();
    if (!validEntry(entry)) return;
    onAdd(entry);
    setM("");
    setTyped("");
  };
  return (
    <form class="role-pick" onSubmit={add}>
      <Select size="sm" ariaLabel={`Agent to add to ${role}`} placeholder="Agent" value={a} options={opts} onValueChange={(x) => (setA(x), setM(""))} />
      {r && <ModelSelect agent={r} value={m} onChange={setM} id={"role-model-" + role} label={`Model to add to ${role}`} />}
      {a && a !== OTHER && !r && a !== "session" && <Input size="sm" aria-label="Model" placeholder="model (optional)" value={m} onInput={(e) => setM(e.currentTarget.value)} spellcheck={false} />}
      {a === OTHER && <Input size="sm" aria-label={`Entry to add to ${role}`} placeholder="<agent>:<model>" value={typed} onInput={(e) => setTyped(e.currentTarget.value)} spellcheck={false} />}
      <Button size="sm" type="submit" disabled={!validEntry(entry)}>{entry ? "Add " + entry : "Add"}</Button>
    </form>
  );
}

function Role({ role, label, meaning, value, src, agents, provs, onSaved }: { role: string; label: string; meaning: string; value: string; src: string; agents: Ready[]; provs: string[]; onSaved: (m: string) => void }) {
  const [c, setC] = useState(chainOf(value));
  useEffect(() => setC(chainOf(value)), [value]);
  const key = "roles." + role;
  const dirty = c.join(",") !== chainOf(value).join(",");
  const save = () => (c.length ? setSetting(key, c.join(",")) : unsetSetting(key)).then(() => onSaved("saved " + key), (e) => onSaved("error: " + err(e)));
  return (
    <div class="role" id={"role-" + role}>
      <div class="role-head">
        <span style="font-weight:500">{label}</span>
        <span class="t3">{meaning}</span>
        <span class="sp" />
        <span class="mono t3">{key}{src !== "default" && src !== "unset" ? " · " + src : ""}</span>
        {dirty && <Button size="sm" variant="primary" onClick={save}>Save chain</Button>}
      </div>
      <ol class="chips" aria-label={`${label} chain`}>
        {c.map((e, i) => (
          <li class={"chip" + (i ? "" : " first")} key={e}>
            <span class="t3 n">{i ? i + 1 : "1st"}</span>
            <span class="mono">{e}</span>
            <IconButton variant="ghost" size="sm" label={`Move ${e} earlier`} icon="‹" disabled={i === 0} onClick={() => setC(moveEntry(c, i, -1))} />
            <IconButton variant="ghost" size="sm" label={`Move ${e} later`} icon="›" disabled={i === c.length - 1} onClick={() => setC(moveEntry(c, i, 1))} />
            <IconButton variant="ghost" size="sm" label={`Remove ${e}`} icon="✕" onClick={() => setC(removeEntry(c, i))} />
          </li>
        ))}
        {!c.length && <li class="t3">No chain: {role === "btw" ? "btw.model, else the session's own model" : "the older setting or the agent's default"} applies.</li>}
      </ol>
      <Picker role={role} agents={agents} provs={provs} onAdd={(e) => setC(addEntry(c, e))} />
    </div>
  );
}

export default function Roles({ st, agents, onSaved }: { st: Settings; agents: Ready[]; onSaved: (m: string) => void }) {
  const [f, setF] = useState({ name: "", url: "", key: "" });
  const provs = providersOf(st.settings);
  const row = (k: string) => st.settings.find((r) => r.key === k);
  const addProvider = async (e: Event) => {
    e.preventDefault();
    const n = f.name.trim();
    try {
      await setSetting("provider." + n + ".url", f.url.trim());
      await setKey("provider-" + n, f.key);
      setF({ name: "", url: "", key: "" });
      onSaved("added provider " + n);
    } catch (x) {
      onSaved("error: " + err(x));
    }
  };
  return (
    <>
      <div class="card" id="set-roles">
        {ROLES.map((r) => <Role key={r.role} {...r} value={row("roles." + r.role)?.value ?? ""} src={row("roles." + r.role)?.src ?? "unset"} agents={agents} provs={provs.map((p) => p.name)} onSaved={onSaved} />)}
        <p class="hint" style="padding:0 12px 12px">The first entry is the primary. On a usage limit, quota or auth error smithy moves to the next one and says so in the chat.</p>
      </div>
      <div id="set-providers">
        <SectionHeader as="h3" title="Custom providers" />
        <div class="card">
          {provs.map((p) => (
            <div class="kv">
              <span class="mono" style="font-weight:500">{p.name}</span>
              <span class="mono t3">{p.url}</span>
              <span class="sp" />
              <span class="t3">claude, key in API keys as provider-{p.name}</span>
            </div>
          ))}
          {!provs.length && <p class="hint" style="padding:12px">No custom providers. A Claude-compatible service works with the claude agent.</p>}
          <form class="inline" onSubmit={addProvider}>
            <Input size="sm" aria-label="Provider name" placeholder="name (mygw)" value={f.name} onInput={(e) => setF({ ...f, name: e.currentTarget.value })} spellcheck={false} />
            <Input size="sm" aria-label="Base URL" placeholder="https://gateway.example.com" value={f.url} onInput={(e) => setF({ ...f, url: e.currentTarget.value })} spellcheck={false} />
            <PasswordField size="sm" aria-label="Provider key" placeholder="key" value={f.key} onInput={(e) => setF({ ...f, key: e.currentTarget.value })} autoComplete="off" />
            <Button size="sm" type="submit" disabled={!/^[a-z][a-z0-9_-]*$/.test(f.name.trim()) || !f.url.trim() || !f.key}>Add provider</Button>
          </form>
        </div>
      </div>
    </>
  );
}
