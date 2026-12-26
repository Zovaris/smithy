// Your own providers: a base URL, a protocol, a key and models. With a protocol (OpenAI or Anthropic
// compatible) it is an API agent, api:<name>/<model>; without one it is a claude CLI gateway.
import { useState } from "preact/hooks";
import { Btn, I, Menu, Row } from "../../kit/kit";
import { removeProvider, type Settings, setKey, setSetting, testProvider, unsetSetting } from "../../lib/actions";
import { type Provider, providersOf } from "../../lib/roles";
import { Ask, Field, Modal, Pick, type Question, say, why } from "./parts";

const CLI = "cli";
const KIND: Record<string, string> = {
  openai: "OpenAI-compatible API",
  anthropic: "Anthropic-compatible API",
  [CLI]: "claude CLI gateway",
};
const blank = { name: "", url: "", protocol: "openai", key: "", models: "" };
type Form = typeof blank;

function Edit({
  start,
  editing,
  keyed,
  saved,
  close,
}: {
  start: Form;
  editing: boolean;
  keyed: Set<string>;
  saved: () => unknown;
  close: () => void;
}) {
  const [f, setF] = useState(start);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const name = f.name.trim();
  const valid = /^[a-z][a-z0-9_-]*$/.test(name) && !!f.url.trim() && (!!f.key || keyed.has("provider-" + name));
  const save = async (e?: Event) => {
    e?.preventDefault();
    if (!valid) return;
    setBusy(true);
    try {
      const p = "provider." + name + ".";
      await setSetting(p + "url", f.url.trim());
      if (f.protocol === CLI) await unsetSetting(p + "protocol");
      else await setSetting(p + "protocol", f.protocol);
      if (f.models.trim() && f.protocol !== CLI) await setSetting(p + "models", f.models);
      else await unsetSetting(p + "models");
      if (f.key) await setKey("provider-" + name, f.key);
      say((editing ? "saved provider " : "added provider ") + name);
      saved();
      close();
    } catch (x) {
      setErr(why(x));
      setBusy(false);
    }
  };
  const field = (k: keyof Form, t: string, more: object = {}, hint?: string) => (
    <Field t={t} hint={hint}>
      <input
        class="inp"
        value={f[k]}
        spellcheck={false}
        autoComplete="off"
        onInput={(e) => setF({ ...f, [k]: e.currentTarget.value })}
        {...more}
      />
    </Field>
  );
  return (
    <Modal
      t={editing ? "Edit " + start.name : "Add a provider"}
      close={close}
      foot={
        <>
          <Btn k="g" on={close}>
            Cancel
          </Btn>
          <Btn k="p" i="check" off={!valid} load={busy} on={() => void save()}>
            {editing ? "Save provider" : "Add provider"}
          </Btn>
        </>
      }
    >
      <form class="set-form" onSubmit={save}>
        {field("name", "Name", { disabled: editing, placeholder: "kodo" })}
        {field("url", "Base URL", { placeholder: "https://api.example.com/v1" })}
        <div class="lab">
          Protocol
          <Pick
            menu
            label="Protocol"
            v={f.protocol}
            set={(v) => setF({ ...f, protocol: v })}
            of={[
              ["openai", "OpenAI API"],
              ["anthropic", "Anthropic API"],
              [CLI, "claude CLI"],
            ]}
          />
        </div>
        {field("key", "Key", { type: "password", placeholder: editing ? "Unchanged" : "" })}
        {f.protocol !== CLI &&
          field("models", "Models", { placeholder: "a,b" }, "Only when the provider does not list them itself.")}
        {err && (
          <p class="set-err" role="alert">
            {err}
          </p>
        )}
        <button type="submit" hidden />
      </form>
    </Modal>
  );
}

export default function Providers({ st, saved }: { st: Settings; saved: () => unknown }) {
  const provs = providersOf(st.settings);
  const keyed = new Set(st.keys.map((k) => k.service));
  const [edit, setEdit] = useState<{ f: Form; editing: boolean } | null>(null);
  const [q, setQ] = useState<Question | null>(null);
  const [busy, setBusy] = useState("");
  const [tested, setTested] = useState<Record<string, { ok: boolean; line: string }>>({});
  const test = async (n: string) => {
    setBusy(n);
    const r = await testProvider(n).catch((x) => ({ ok: false, models: [] as string[], error: why(x) }));
    const some = r.models.slice(0, 3).join(", ") + (r.models.length > 3 ? " and more" : "");
    const count = `${r.models.length} model${r.models.length === 1 ? "" : "s"}`;
    setTested((t) => ({
      ...t,
      [n]: r.ok
        ? { ok: true, line: `Reached: ${count}${some ? " (" + some + ")" : ""}` }
        : { ok: false, line: "Failed: " + (r.error ?? "") },
    }));
    setBusy("");
  };
  const remove = (n: string) =>
    setQ({
      t: "Remove " + n + "?",
      d: "Its settings and key are removed.",
      verb: "Remove",
      yes: () =>
        removeProvider(n).then(
          () => (say("removed provider " + n), saved()),
          (e) => say("error: " + why(e)),
        ),
    });
  const editOf = (p: Provider): Form => ({
    name: p.name,
    url: p.url,
    protocol: p.protocol || CLI,
    key: "",
    models: p.models,
  });
  return (
    <>
      <section class="box" id="set-providers">
        <h2>
          Your own providers
          <span class="sp" />
          <Btn s i="plus" on={() => setEdit({ f: blank, editing: false })}>
            Add a provider
          </Btn>
        </h2>
        <div>
          {provs.map((p) => (
            <Row
              key={p.name}
              lead={
                <span class="ic">
                  <I n="globe" />
                </span>
              }
              t={p.name}
              d={
                <span class="set-wrap">
                  {p.url}, {KIND[p.protocol || CLI] ?? p.protocol}
                  {keyed.has("provider-" + p.name) ? "" : ", no key"}
                  {tested[p.name] && (
                    <span class={tested[p.name].ok ? "set-good" : "set-err"} role="status">
                      {tested[p.name].line}
                    </span>
                  )}
                </span>
              }
              right={
                <>
                  {p.protocol && (
                    <Btn i="pulse" load={busy === p.name} on={() => void test(p.name)}>
                      Test
                    </Btn>
                  )}
                  <Menu
                    label={"More for " + p.name}
                    of={[
                      ["edit", "Edit", () => setEdit({ f: editOf(p), editing: true })],
                      ["trash", "Remove", () => remove(p.name), true],
                    ]}
                  />
                </>
              }
            />
          ))}
          {!provs.length && (
            <p class="set-none">
              No custom providers. Add a service you pay for: it shows up as an API agent and can join the roster.
            </p>
          )}
        </div>
      </section>
      {edit && <Edit start={edit.f} editing={edit.editing} keyed={keyed} saved={saved} close={() => setEdit(null)} />}
      <Ask q={q} close={() => setQ(null)} />
    </>
  );
}
