// (OpenAI- or Anthropic-compatible) it is an API agent, api:<name>/<model>; without one it is a
// claude CLI gateway. Add, edit, remove, and test the connection (its /models, no tokens spent).
import { Button } from "@zovaris/sephiro/button";
import { Input } from "@zovaris/sephiro/input";
import { PasswordField } from "@zovaris/sephiro/password-field";
import { Select } from "@zovaris/sephiro/select";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/input.css";
import "@zovaris/sephiro/css/password-field.css";
import "@zovaris/sephiro/css/select.css";
import { useState } from "preact/hooks";
import { removeProvider, type Settings, setKey, setSetting, testProvider, unsetSetting } from "../lib/actions";
import { type Provider, providersOf } from "../lib/roles";

const err = (e: unknown) => String((e as Error).message ?? e);
const CLI = "cli";
const PROTOCOLS = [
  { value: "openai", label: "OpenAI API" },
  { value: "anthropic", label: "Anthropic API" },
  { value: CLI, label: "claude CLI" },
];
const KIND: Record<string, string> = {
  openai: "OpenAI-compatible API",
  anthropic: "Anthropic-compatible API",
  [CLI]: "claude CLI gateway",
};
const kindOf = (p: Provider) => KIND[p.protocol || CLI] ?? p.protocol;
const blank = { name: "", url: "", protocol: "openai", key: "", models: "" };

export default function Providers({ st, onSaved }: { st: Settings; onSaved: (m: string) => void }) {
  const provs = providersOf(st.settings);
  const keyed = new Set(st.keys.map((k) => k.service));
  const [f, setF] = useState(blank);
  const [editing, setEditing] = useState("");
  const [busy, setBusy] = useState("");
  const [tested, setTested] = useState<Record<string, string>>({});
  const name = f.name.trim();
  const save = async (e: Event) => {
    e.preventDefault();
    setBusy("save");
    try {
      const p = "provider." + name + ".";
      await setSetting(p + "url", f.url.trim());
      if (f.protocol === CLI) await unsetSetting(p + "protocol");
      else await setSetting(p + "protocol", f.protocol);
      if (f.models.trim() && f.protocol !== CLI) await setSetting(p + "models", f.models);
      else await unsetSetting(p + "models");
      if (f.key) await setKey("provider-" + name, f.key);
      setF(blank);
      setEditing("");
      onSaved((editing ? "saved provider " : "added provider ") + name);
    } catch (x) {
      onSaved("error: " + err(x));
    }
    setBusy("");
  };
  const test = async (n: string) => {
    setBusy("test-" + n);
    const r = await testProvider(n).catch((x) => ({ ok: false, models: [], error: err(x) }));
    const shown = r.models.slice(0, 3).join(", ") + (r.models.length > 3 ? ", …" : "");
    setTested({
      ...tested,
      [n]: r.ok
        ? `reached: ${r.models.length} model${r.models.length === 1 ? "" : "s"}${shown ? " (" + shown + ")" : ""}`
        : "failed: " + (r.error ?? ""),
    });
    setBusy("");
  };
  const remove = async (n: string) => {
    setBusy("rm-" + n);
    try {
      await removeProvider(n);
      if (editing === n) {
        setEditing("");
        setF(blank);
      }
      onSaved("removed provider " + n);
    } catch (x) {
      onSaved("error: " + err(x));
    }
    setBusy("");
  };
  const edit = (p: Provider) => (
    setEditing(p.name),
    setF({ name: p.name, url: p.url, protocol: p.protocol || CLI, key: "", models: p.models })
  );
  const valid = /^[a-z][a-z0-9_-]*$/.test(name) && !!f.url.trim() && (!!f.key || keyed.has("provider-" + name));
  return (
    <div class="set-rows" id="set-providers">
      <h4 class="set-h">Custom providers</h4>
      <div>
        {provs.map((p) => (
          <div class="kv provider-row" key={p.name}>
            <span class="mono" style="font-weight:500">
              {p.name}
            </span>
            <span class="mono t3 provider-url">{p.url}</span>
            <span class="t3">
              {kindOf(p)}
              {keyed.has("provider-" + p.name) ? "" : ", no key"}
            </span>
            {tested[p.name] && (
              <span class={tested[p.name].startsWith("failed") ? "provider-fail small" : "t2 small"} role="status">
                {tested[p.name]}
              </span>
            )}
            <span class="sp" />
            {p.protocol && (
              <Button
                size="sm"
                variant="quiet"
                loading={busy === "test-" + p.name}
                labels={{ loading: "Testing" }}
                onClick={() => test(p.name)}
              >
                Test connection
              </Button>
            )}
            <Button size="sm" variant="quiet" onClick={() => edit(p)}>
              Edit
            </Button>
            <Button
              size="sm"
              variant="quiet"
              loading={busy === "rm-" + p.name}
              labels={{ loading: "Removing" }}
              onClick={() => remove(p.name)}
            >
              Remove
            </Button>
          </div>
        ))}
        {!provs.length && (
          <p class="hint set-empty">
            No custom providers. Add a service you pay for: it shows up as an API agent and can join the roster.
          </p>
        )}
        <form class="inline" onSubmit={save} aria-label={editing ? "Edit provider " + editing : "Add a provider"}>
          <Input
            size="sm"
            aria-label="Provider name"
            placeholder="name (kodo)"
            value={f.name}
            disabled={!!editing}
            onInput={(e) => setF({ ...f, name: e.currentTarget.value })}
            spellcheck={false}
          />
          <Input
            size="sm"
            aria-label="Base URL"
            placeholder="https://api.example.com/v1"
            value={f.url}
            onInput={(e) => setF({ ...f, url: e.currentTarget.value })}
            spellcheck={false}
          />
          <Select
            size="sm"
            id="provider-protocol"
            ariaLabel="Protocol"
            value={f.protocol}
            options={PROTOCOLS}
            onValueChange={(v: string) => setF({ ...f, protocol: v })}
          />
          <PasswordField
            size="sm"
            aria-label="Provider key"
            placeholder={editing ? "key (unchanged)" : "key"}
            value={f.key}
            onInput={(e) => setF({ ...f, key: e.currentTarget.value })}
            autoComplete="off"
          />
          {f.protocol !== CLI && (
            <Input
              size="sm"
              aria-label="Models"
              placeholder="models when /models is silent (a,b)"
              value={f.models}
              onInput={(e) => setF({ ...f, models: e.currentTarget.value })}
              spellcheck={false}
            />
          )}
          <Button size="sm" type="submit" disabled={!valid} loading={busy === "save"} labels={{ loading: "Saving" }}>
            {editing ? "Save provider" : "Add provider"}
          </Button>
          {editing && (
            <Button size="sm" variant="quiet" type="button" onClick={() => (setEditing(""), setF(blank))}>
              Cancel
            </Button>
          )}
        </form>
      </div>
    </div>
  );
}
