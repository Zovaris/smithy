// Model roles in Settings, its own lazy chunk: per role the primary and its fallbacks (add, reorder,
// make primary, remove), and the custom providers an entry can name (URL here, key in the auth store).
import { Badge } from "@zovaris/sephiro/badge";
import { Button } from "@zovaris/sephiro/button";
import { Input } from "@zovaris/sephiro/input";
import { PasswordField } from "@zovaris/sephiro/password-field";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import "@zovaris/sephiro/css/badge.css";
import { useEffect, useState } from "preact/hooks";
import { type Settings, setKey, setSetting, unsetSetting } from "../lib/actions";
import { addEntry, chainOf, moveEntry, primary, providersOf, removeEntry, ROLES, validEntry } from "../lib/roles";

const err = (e: unknown) => String((e as Error).message ?? e);

function Role({ role, label, meaning, value, src, agents, onSaved }: { role: string; label: string; meaning: string; value: string; src: string; agents: string[]; onSaved: (m: string) => void }) {
  const [c, setC] = useState(chainOf(value));
  const [add, setAdd] = useState("");
  useEffect(() => setC(chainOf(value)), [value]);
  const key = "roles." + role;
  const dirty = c.join(",") !== chainOf(value).join(",");
  const save = () => (c.length ? setSetting(key, c.join(",")) : unsetSetting(key)).then(() => onSaved("saved " + key), (e) => onSaved("error: " + err(e)));
  const list = "role-entries-" + role;
  return (
    <div class="kv" style="flex-direction:column;align-items:stretch;gap:6px" id={"role-" + role}>
      <div style="display:flex;gap:8px;align-items:baseline">
        <span style="font-weight:500">{label}</span>
        <span class="t3">{meaning}</span>
        <span class="sp" />
        <span class="mono t3">{key}{src !== "default" && src !== "unset" ? " · " + src : ""}</span>
      </div>
      {c.map((e, i) => (
        <div style="display:flex;gap:6px;align-items:center" key={e}>
          <span class="mono" style="min-width:16ch">{e}</span>
          {i === 0 ? <Badge variant="accent">primary</Badge> : <span class="t3">fallback {i}</span>}
          <span class="sp" />
          {i > 0 && <Button variant="quiet" size="sm" title="Make primary" onClick={() => setC(primary(c, i))}>Primary</Button>}
          <Button variant="quiet" size="sm" aria-label={`Move ${e} up`} disabled={i === 0} onClick={() => setC(moveEntry(c, i, -1))}>↑</Button>
          <Button variant="quiet" size="sm" aria-label={`Move ${e} down`} disabled={i === c.length - 1} onClick={() => setC(moveEntry(c, i, 1))}>↓</Button>
          <Button variant="quiet" size="sm" aria-label={`Remove ${e}`} onClick={() => setC(removeEntry(c, i))}>✕</Button>
        </div>
      ))}
      {!c.length && <span class="t3">No chain: {role === "btw" ? "btw.model, else the session's own model" : "the older setting or the agent's default"} applies.</span>}
      <form class="inline" onSubmit={(e) => (e.preventDefault(), setC(addEntry(c, add)), setAdd(""))} style="display:flex;gap:6px">
        <Input size="sm" aria-label={`Add to ${label}`} placeholder={c.length ? "fallback: codex:gpt-5" : "primary: claude:opus"} value={add} onInput={(e) => setAdd(e.currentTarget.value)} spellcheck={false} {...{ list }} />
        <datalist id={list}>{agents.map((a) => <option value={a} />)}</datalist>
        <Button size="sm" type="submit" disabled={!validEntry(add.trim())}>Add</Button>
        <span class="sp" />
        {dirty && <Button size="sm" variant="primary" onClick={save}>Save</Button>}
      </form>
    </div>
  );
}

export default function Roles({ st, agents, onSaved }: { st: Settings; agents: string[]; onSaved: (m: string) => void }) {
  const [f, setF] = useState({ name: "", url: "", key: "" });
  const provs = providersOf(st.settings);
  const row = (k: string) => st.settings.find((r) => r.key === k);
  const names = [...agents, ...provs.map((p) => p.name), "session"];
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
      <div id="set-roles">
        <SectionHeader as="h3" title="Model roles" />
        <div class="card">
          {ROLES.map((r) => <Role key={r.role} {...r} value={row("roles." + r.role)?.value ?? ""} src={row("roles." + r.role)?.src ?? "unset"} agents={names} onSaved={onSaved} />)}
          <p class="hint" style="padding:0 12px 12px">Each entry is &lt;agent&gt;:&lt;model&gt;, an agent alone or session. On a usage limit, quota or auth error smithy moves to the next entry and says so in the chat.</p>
        </div>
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
