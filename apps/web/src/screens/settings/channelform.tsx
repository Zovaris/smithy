// The dialogs of a chat channel: the channel's form, and a new token for a bot.
import type { ComponentChildren } from "preact";
import { useEffect, useState } from "preact/hooks";
import { Btn, Check, Seg } from "../../kit/kit";
import type { ChannelList, ChannelsSaved, ChatBot } from "../../lib/api.gen";
import {
  appOf,
  botsOf,
  change,
  type ChannelForm,
  editOf,
  FieldError,
  fieldsOf,
  type FormField,
  NEW_BOT,
  saveBot,
  saveChannel,
} from "../../lib/channels";
import { loadProjects } from "../../lib/projects";
import { word } from "../../lib/settingwords";
import { Field, Modal, Pick, why } from "./parts";

const val = (e: Event) => (e.target as HTMLInputElement).value;

function Token({
  id,
  label,
  hint,
  keep,
  value,
  error,
  onInput,
}: {
  id: string;
  label: string;
  hint?: string;
  keep?: boolean;
  value: string;
  error?: string;
  onInput: (v: string) => void;
}) {
  const [shown, setShown] = useState(false);
  return (
    <Field t={label} hint={hint} bad={error}>
      <span class="set-secret">
        <input
          id={id}
          class="inp"
          type={(shown ? "text" : "password") as "password"}
          value={value}
          onInput={(e) => onInput(val(e))}
          placeholder={keep ? "Empty keeps the stored one" : undefined}
          autoComplete="off"
          spellcheck={false}
        />
        <Btn
          k="g"
          i={shown ? "off" : "eye"}
          label={shown ? "Hide what you typed" : "Show what you typed"}
          on={() => setShown(!shown)}
        />
      </span>
    </Field>
  );
}

// Foot holds a dialog's buttons; its submit button belongs to the form with id form.
const Foot = ({ form, label, busy, onClose }: { form: string; label: string; busy: boolean; onClose: () => void }) => (
  <>
    <Btn k="g" on={onClose}>
      Cancel
    </Btn>
    <button type="submit" form={form} class={"btn p" + (busy ? " load" : "")} disabled={busy}>
      {busy && <i class="spin" />}
      {label}
    </button>
  </>
);

// useRefusal keeps a refused save's message by its field, and moves the focus to that field.
function useRefusal(shown: () => string[]) {
  const [bad, setBad] = useState<{ field: string; msg: string } | null>(null);
  useEffect(() => {
    if (bad?.field) (document.getElementById("chan-" + bad.field) as HTMLElement | null)?.focus();
  }, [bad]);
  return {
    clear: (k: string) => bad?.field === k && setBad(null),
    reset: () => setBad(null),
    at: (k: string) => (bad?.field === k ? bad.msg : undefined),
    rest: bad && !bad.field ? bad.msg : "",
    say: (x: unknown) => {
      const f = x instanceof FieldError ? x.field : "";
      setBad({ field: shown().includes(f) ? f : "", msg: why(x) });
    },
  };
}

export function TokenDialog({
  list,
  bot,
  onClose,
  onSaved,
}: {
  list: ChannelList;
  bot: ChatBot;
  onClose: () => void;
  onSaved: (s: ChannelsSaved) => void;
}) {
  const app = appOf(list, bot.app);
  const [token, setToken] = useState("");
  const [socket, setSocket] = useState("");
  const [busy, setBusy] = useState(false);
  const no = useRefusal(() => ["token", "socket"]);
  const save = async (e: Event) => {
    e.preventDefault();
    if (!token.trim() && !socket.trim()) return no.say(new FieldError("paste the new token", "token"));
    setBusy(true);
    try {
      onSaved(await saveBot(bot.app, bot.name, { token, socket }));
    } catch (x) {
      no.say(x);
      setBusy(false);
    }
  };
  return (
    <Modal
      t={`Token of ${app.label} ${bot.name}`}
      close={onClose}
      foot={<Foot form="bot-form" label="Save token" busy={busy} onClose={onClose} />}
    >
      <p>It goes to smithy's key store on the daemon's machine and is not shown again.</p>
      <form id="bot-form" class="set-form" noValidate onSubmit={save}>
        <Token
          id="chan-token"
          label="Bot token"
          hint={app.token}
          keep={bot.stored && !!app.socket}
          value={token}
          error={no.at("token")}
          onInput={(v) => (setToken(v), no.clear("token"))}
        />
        {app.socket && (
          <Token
            id="chan-socket"
            label="App-level token"
            hint={app.socket}
            keep={bot.stored}
            value={socket}
            error={no.at("socket")}
            onInput={(v) => (setSocket(v), no.clear("socket"))}
          />
        )}
        {no.rest && (
          <p class="set-err" role="alert">
            {no.rest}
          </p>
        )}
      </form>
    </Modal>
  );
}

const MODES = [
  { value: "chat", label: "Chat" },
  { value: "notify", label: "Alerts only" },
];
const MODE_HINT: Record<string, string> = {
  chat: "A message starts a session, and its thread carries it on.",
  notify: "It posts alerts and starts nothing.",
};
const HEARS = [
  { value: "all", label: "Every message" },
  { value: "tag", label: "#smithy or a mention" },
];

// Group is a labelled control that is more than one field, with its hint or what was refused.
const Group = ({
  label,
  hint,
  bad,
  children,
}: {
  label: string;
  hint?: string;
  bad?: string;
  children: ComponentChildren;
}) => (
  <div class={"lab" + (bad ? " bad" : "")} role="group" aria-label={label}>
    {label}
    {children}
    {(bad || hint) && <small class={bad ? "" : "set-hint"}>{bad || hint}</small>}
  </div>
);

const Choice = ({ of, v, set }: { of: { value: string; label: string }[]; v: string; set: (v: string) => void }) => (
  <Seg
    v={of.find((o) => o.value === v)?.label ?? ""}
    of={of.map((o) => o.label)}
    set={(l) => set(of.find((o) => o.label === l)!.value)}
  />
);

export function ChannelDialog({
  list,
  start,
  onList,
  onReload,
  onClose,
  onSaved,
}: {
  list: ChannelList;
  start: ChannelForm;
  onList: (l: ChannelList) => void;
  onReload: () => Promise<ChannelList | null>;
  onClose: () => void;
  onSaved: (s: ChannelsSaved, name: string) => void;
}) {
  const [f, setF] = useState(start);
  const [busy, setBusy] = useState(false);
  const [dirs, setDirs] = useState<{ value: string; label: string }[]>([]);
  const shown = fieldsOf(list, f);
  const no = useRefusal(() => fieldsOf(list, f));
  const has = (k: FormField) => shown.includes(k);
  const app = appOf(list, f.app);
  useEffect(
    () =>
      void loadProjects().then(
        (l) => setDirs((l.known ?? []).map((p) => ({ value: p.dir, label: p.name }))),
        () => {}, // without them the folder is typed
      ),
    [],
  );
  const set = (p: Partial<ChannelForm>) => {
    setF(change(list, f, p));
    for (const k of Object.keys(p)) no.clear(k);
  };
  const text = (k: "name" | "botname" | "channel" | "users" | "as", label: string, hint?: string, more?: object) => (
    <Field t={label} hint={hint} bad={no.at(k)}>
      <input
        id={"chan-" + k}
        class="inp"
        value={f[k]}
        autoComplete="off"
        onInput={(e) => set({ [k]: val(e) })}
        {...more}
      />
    </Field>
  );
  const code = { spellcheck: false, autoCapitalize: "none", autoCorrect: "off" };
  const save = async (e: Event) => {
    e.preventDefault();
    no.reset();
    setBusy(true);
    let l = list;
    try {
      const s = editOf(l, f);
      if (s.bot) {
        l = (await saveBot(f.app, s.name, s.bot)).list;
        // The bot is there now, whatever the channel's answer is: its fields go, its token with them.
        onList(l);
        setF({ ...f, bot: s.name, botname: "", token: "", socket: "" });
      }
      onSaved(await saveChannel(s.edit), s.edit.channel.name);
    } catch (x) {
      if (x instanceof FieldError && x.field === "rev") await onReload();
      no.say(x);
      setBusy(false);
    }
  };
  const bots = [
    ...botsOf(list, f.app).map((b) => ({ value: b, label: b })),
    ...(list.bots.some((b) => b.app === f.app) ? [{ value: NEW_BOT, label: "Another bot…" }] : []),
  ];
  const moved = !!f.was && f.was.bot !== f.bot;
  return (
    <Modal
      t={f.was ? "Edit " + f.was.name : "Add a channel"}
      w={560}
      close={onClose}
      foot={<Foot form="chan-form" label={f.was ? "Save" : "Add channel"} busy={busy} onClose={onClose} />}
    >
      <form id="chan-form" class="set-form" noValidate onSubmit={save}>
        {text("name", "Name", "What you call it here and in /channels test.", { maxLength: 80, autofocus: true })}
        {has("app") && (
          <Group label="App">
            <Seg
              v={appOf(list, f.app).label}
              of={list.apps.map((a) => a.label)}
              set={(l) => set({ app: list.apps.find((a) => a.label === l)!.name })}
            />
          </Group>
        )}
        <Group
          label="Bot"
          bad={no.at("bot")}
          hint={
            moved
              ? "The new bot must be in the channel too. Open threads go over to it."
              : "The connection it uses. Each bot has its own token."
          }
        >
          <Pick menu label="Bot" v={f.bot} of={bots.map((b) => [b.value, b.label])} set={(v) => set({ bot: v })} />
        </Group>
        {has("botname") && text("botname", "New bot's name", "Lowercase letters, digits, - and _.", code)}
        {has("token") && (
          <Token
            id="chan-token"
            label="Bot token"
            hint={app.token + " It goes to smithy's key store and is not shown again."}
            keep={list.bots.some((b) => b.app === f.app && b.name === f.bot && b.stored)}
            value={f.token}
            error={no.at("token")}
            onInput={(v) => set({ token: v })}
          />
        )}
        {has("socket") && (
          <Token
            id="chan-socket"
            label="App-level token"
            hint={app.socket}
            value={f.socket}
            error={no.at("socket")}
            onInput={(v) => set({ socket: v })}
          />
        )}
        {text("channel", "Channel id", app.channel, code)}
        <Group label="Mode" hint={MODE_HINT[f.mode]}>
          <Choice of={MODES} v={f.mode} set={(v) => set({ mode: v })} />
        </Group>
        {has("trigger") && (
          <Group label="Hears">
            <Choice of={HEARS} v={f.trigger} set={(v) => set({ trigger: v })} />
          </Group>
        )}
        {has("project") && (
          <Field
            t="Project"
            hint="The folder its sessions run in. Empty is the daemon's default project."
            bad={no.at("project")}
          >
            <input
              id="chan-project"
              class="inp"
              list="chan-folders"
              value={f.project}
              placeholder="The daemon's default project"
              spellcheck={false}
              onInput={(e) => set({ project: val(e) })}
            />
            <datalist id="chan-folders">
              {dirs.map((d) => (
                <option value={d.value}>{d.label}</option>
              ))}
            </datalist>
          </Field>
        )}
        {text(
          "users",
          f.mode === "notify" ? "Who may answer there" : "Who it hears",
          `User ids, separated by commas. Empty is nobody. ${app.users}`,
          code,
        )}
        <Group
          label="Alerts"
          bad={no.at("kinds")}
          hint={
            f.mode === "notify"
              ? "None ticked sends the usual ones."
              : "Alerts about other work to post there too; none unless you tick them."
          }
        >
          <div class="cks">
            {list.kinds.map((k) => (
              <Check
                key={k}
                on={f.kinds.includes(k)}
                set={() => set({ kinds: f.kinds.includes(k) ? f.kinds.filter((x) => x !== k) : [...f.kinds, k] })}
              >
                {word("notify.kinds", k)}
              </Check>
            ))}
          </div>
        </Group>
        {has("as") &&
          text(
            "as",
            "Answers as",
            "The bot: the name of a file in ~/.smithy/bots, without .md. Empty is smithy itself.",
            code,
          )}
        {has("prompt") && (
          <Field
            t="Prompt"
            hint="Instructions for the sessions it starts. It grants no permission."
            bad={no.at("prompt")}
          >
            <textarea id="chan-prompt" class="inp" rows={4} value={f.prompt} onInput={(e) => set({ prompt: val(e) })} />
          </Field>
        )}
        {f.was?.from && (
          <p class="set-note">
            It comes from the setting {f.was.from}. Saving makes it an entry of connect.channels, which goes before that
            setting.
            {f.was.app === "telegram" && f.was.mode === "notify"
              ? " An alerts channel of the list does not take /server messages."
              : ""}
          </p>
        )}
        {no.rest && (
          <p class="set-err" role="alert">
            {no.rest}
          </p>
        )}
      </form>
    </Modal>
  );
}
