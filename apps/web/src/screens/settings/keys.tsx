// API keys, kept on the daemon's machine: stored ones (replace, remove) and the services with none.
import { useState } from "preact/hooks";
import { Box, Btn, Empty, I, Row } from "../../kit/kit";
import { removeKey, setKey, type Settings } from "../../lib/actions";
import { Ask, Field, Modal, Pick, type Question, say, why } from "./parts";

const SERVICES = ["anthropic", "openai", "openrouter", "deepseek", "gemini", "linear", "telegram", "slack", "discord"];

function Add({ start, saved, close }: { start: string; saved: () => unknown; close: () => void }) {
  const [svc, setSvc] = useState(SERVICES.includes(start) || !start ? start || SERVICES[0] : "other");
  const [other, setOther] = useState(SERVICES.includes(start) ? "" : start);
  const [key, setK] = useState("");
  const [err, setErr] = useState("");
  const name = (svc === "other" ? other : svc).trim();
  const add = async (e?: Event) => {
    e?.preventDefault();
    if (!name || !key) return;
    try {
      await setKey(name, key);
      say("stored the " + name + " key");
      saved();
      close();
    } catch (x) {
      setErr(why(x));
    }
  };
  return (
    <Modal
      t="Store a key"
      close={close}
      foot={
        <>
          <Btn k="g" on={close}>
            Cancel
          </Btn>
          <Btn k="p" i="check" off={!name || !key} on={() => void add()}>
            Store
          </Btn>
        </>
      }
    >
      <form class="set-form" onSubmit={add}>
        <div class="lab">
          Service
          <Pick
            menu
            label="Service"
            v={svc}
            set={setSvc}
            of={[...SERVICES, "other"].map((x) => [x, x === "other" ? "Other" : x])}
          />
        </div>
        {svc === "other" && (
          <Field t="Service name">
            <input class="inp" value={other} spellcheck={false} onInput={(e) => setOther(e.currentTarget.value)} />
          </Field>
        )}
        <Field t="Key" hint="It stays on the daemon's machine and is not shown again.">
          <input
            class="inp"
            type="password"
            autofocus
            autoComplete="off"
            value={key}
            onInput={(e) => setK(e.currentTarget.value)}
          />
        </Field>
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

export default function Keys({ st, saved }: { st: Settings; saved: () => unknown }) {
  const [add, setAdd] = useState<string | null>(null);
  const [q, setQ] = useState<Question | null>(null);
  const unset = SERVICES.filter((x) => !st.keys.some((k) => k.service === x));
  const remove = (svc: string) =>
    setQ({
      t: "Remove the " + svc + " key?",
      d: "What uses it stops working until you store it again.",
      verb: "Remove",
      yes: () =>
        removeKey(svc).then(
          () => (say("removed the " + svc + " key"), saved()),
          (e) => say("error: " + why(e)),
        ),
    });
  const tile = (
    <span class="ic">
      <I n="key" />
    </span>
  );
  return (
    <>
      <section class="box" id="set-keys">
        <h2>
          Stored
          <span class="sp" />
          <Btn s i="plus" on={() => setAdd("")}>
            Add a key
          </Btn>
        </h2>
        <div>
          {st.keys.map((k) => (
            <Row
              key={k.service}
              lead={tile}
              t={k.service}
              d={<code>{k.masked}</code>}
              right={
                <>
                  <Btn k="g" i="turn" label={"Replace the " + k.service + " key"} on={() => setAdd(k.service)}>
                    Replace
                  </Btn>
                  <Btn k="d" i="trash" label={"Remove the " + k.service + " key"} on={() => remove(k.service)} />
                </>
              }
            />
          ))}
          {!st.keys.length && (
            <Empty
              i="key"
              t="No API keys stored"
              d="Add one when a service asks for it. Agents with a subscription need none."
            />
          )}
        </div>
      </section>
      {unset.length > 0 && (
        <Box t="Without a key">
          {unset.map((x) => (
            <Row key={x} t={x} right={<Btn on={() => setAdd(x)}>Set key</Btn>} />
          ))}
        </Box>
      )}
      {add !== null && <Add start={add} saved={saved} close={() => setAdd(null)} />}
      <Ask q={q} close={() => setQ(null)} />
    </>
  );
}
