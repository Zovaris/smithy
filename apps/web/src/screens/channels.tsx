// Settings, Notifications: the chat channels and their bots. A channel is added, edited, tested and
// removed here; a bot's token goes to the daemon's key store and never comes back.
import { AlertDialog } from "@zovaris/sephiro/alert-dialog";
import { Button } from "@zovaris/sephiro/button";
import { CheckboxGroup } from "@zovaris/sephiro/checkbox-group";
import { Combobox } from "@zovaris/sephiro/combobox";
import { Drawer } from "@zovaris/sephiro/drawer";
import { Field } from "@zovaris/sephiro/field";
import { Notice } from "@zovaris/sephiro/notice";
import { PasswordField } from "@zovaris/sephiro/password-field";
import { SegmentedControl } from "@zovaris/sephiro/segmented-control";
import { Select } from "@zovaris/sephiro/select";
import { TextField } from "@zovaris/sephiro/text-field";
import { Textarea } from "@zovaris/sephiro/textarea";
import "@zovaris/sephiro/css/alert-dialog.css";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/checkbox.css";
import "@zovaris/sephiro/css/checkbox-group.css";
import "@zovaris/sephiro/css/combobox.css";
import "@zovaris/sephiro/css/dialog.css";
import "@zovaris/sephiro/css/drawer.css";
import "@zovaris/sephiro/css/field.css";
import "@zovaris/sephiro/css/field-message.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/password-field.css";
import "@zovaris/sephiro/css/segmented-control.css";
import "@zovaris/sephiro/css/select.css";
import "@zovaris/sephiro/css/text-field.css";
import "@zovaris/sephiro/css/textarea.css";
import "./channels.css";
import type { ComponentChildren } from "preact";
import { useEffect, useRef, useState } from "preact/hooks";
import { St } from "../components/ui";
import { connectTest, loadChannels, type Settings } from "../lib/actions";
import type { Channel, ChannelList, ChannelsSaved, ChatBot } from "../lib/api.gen";
import {
  appOf,
  botsOf,
  change,
  channelFacts,
  type ChannelForm,
  channelState,
  editOf,
  FieldError,
  fieldsOf,
  type FormField,
  formOf,
  needsToken,
  NEW_BOT,
  removeBot,
  removeChannel,
  removal,
  saveBot,
  saveChannel,
} from "../lib/channels";
import { loadProjects } from "../lib/projects";
import { testLine } from "../lib/settingsnav";

const err = (x: unknown) => String((x as Error)?.message ?? x);
const ADD = "chan-add";
const focusOn = (id: string) => () => document.getElementById(id) ?? document.getElementById(ADD);
const rowId = (c: Channel) => "chan-edit-" + c.key;
const botId = (b: ChatBot) => `bot-edit-${b.app}:${b.name}`;

type Open = { kind: "form"; form: ChannelForm; back: string } | { kind: "token"; bot: ChatBot };

export default function Channels({ st, onMsg }: { st: Settings | null; onMsg: (m: string) => void }) {
  const [list, setList] = useState<ChannelList | null>(null);
  const [lost, setLost] = useState("");
  const [sent, setSent] = useState<{ key: string; lines: string[] } | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [open, setOpen] = useState<Open | null>(null);
  const [drop, setDrop] = useState<{ c?: Channel; b?: ChatBot } | null>(null);
  const [restart, setRestart] = useState(false);
  const later = useRef(0);
  const dropped = useRef(ADD); // the Remove button the open question belongs to
  const ask = (d: { c?: Channel; b?: ChatBot }, id: string) => ((dropped.current = id), setDrop(d));
  const read = () =>
    loadChannels().then(
      (l) => {
        // An older daemon answers without what the forms need: its list is read-only.
        const full = { ...l, bots: l.bots ?? [], apps: l.apps ?? [], kinds: l.kinds ?? [] };
        setList(full);
        setLost("");
        return full;
      },
      (x) => {
        setLost(err(x));
        return null;
      },
    );
  useEffect(() => void read(), [st]);
  useEffect(() => () => clearTimeout(later.current), []);
  const done = (s: ChannelsSaved, msg: string) => {
    setList(s.list);
    setRestart(s.restart);
    onMsg(msg);
    // Whether the app takes the bot shows a moment after it connects.
    clearTimeout(later.current);
    if (!s.restart) later.current = window.setTimeout(read, 3000);
  };
  const test = async (key: string) => {
    setBusy(key);
    const lines = await connectTest(key).then(
      (r) => [...r.results, ...(r.error ? [r.error] : [])],
      (x) => ["test: " + err(x)],
    );
    setSent({ key, lines });
    setBusy(null);
  };
  const remove = async () => {
    if (!drop || !list) return;
    setBusy("drop");
    try {
      if (drop.c) done(await removeChannel(list.rev, drop.c), `${drop.c.name} removed`);
      else if (drop.b) done(await removeBot(drop.b), "Bot removed");
    } catch (x) {
      onMsg(err(x));
      await read();
    }
    setBusy(null);
    setDrop(null);
  };
  const out = (key: string) => (
    <span class={key ? "t3" : "t3 small test-out"} role="status">
      {sent?.key === key &&
        (sent.lines.length ? sent.lines.map(testLine).join(" · ") : "No channel is set up yet, so nothing was sent.")}
    </span>
  );
  const warn = (s?: string) =>
    s && (
      <span class="set-warn">
        <span aria-hidden="true">⚠</span> {s}
      </span>
    );
  const button = (key: string, text: string, name?: string) => (
    <Button
      size="sm"
      variant={key ? "quiet" : undefined}
      className="nowrap"
      aria-label={name && `${text} ${name}`}
      disabled={busy !== null && busy !== key}
      loading={busy === key}
      labels={{ loading: "Sending" }}
      onClick={() => test(key)}
    >
      {text}
    </Button>
  );
  const can = !!list?.editable;
  const add = () => list && setOpen({ kind: "form", form: formOf(list, null), back: ADD });
  return (
    <>
      <div class="card" id="set-channels">
        <div class="kv">
          <span class="lbl">
            <b>Chat channels</b>
            <span class="t3">
              {list && !list.channels.length
                ? "None yet. A channel is a place on Telegram, Slack or Discord where smithy posts alerts, chats with you or takes ideas."
                : "Where smithy talks on Telegram, Slack and Discord, and what a message does there."}
            </span>
            {list && !can && <span class="t3">Only the daemon's own machine can change these.</span>}
            {restart && warn("Saved. It counts after you restart smithy daemon.")}
            {warn(lost || list?.error)}
          </span>
          <span class="btns">
            {!!list?.channels.length && button("", "Test all")}
            {can && (
              <Button size="sm" id={ADD} onClick={add}>
                Add channel
              </Button>
            )}
          </span>
        </div>
        {out("")}
        {list?.channels.map((c, i) => {
          const state = channelState(c);
          return (
            <div class="kv" key={c.key + i}>
              <span class="lbl">
                <b>{c.name}</b>
                <span class="t3" title={c.project}>
                  {channelFacts(c).join(" · ")}
                </span>
                {c.prompt && <span class="t3 chan-prompt">Prompt: {c.prompt}</span>}
                {c.shared && <span class="t3">{c.shared}</span>}
                {c.from && <span class="t3">From the setting {c.from}.</span>}
                {warn(c.error)}
                {out(c.key)}
              </span>
              <St s={state.s} word={state.word} />
              <span class="btns">
                {button(c.key, "Test", c.name)}
                {can && !c.locked && (
                  <Button
                    size="sm"
                    variant="quiet"
                    id={rowId(c)}
                    aria-label={"Edit " + c.name}
                    onClick={() => setOpen({ kind: "form", form: formOf(list, c), back: rowId(c) })}
                  >
                    Edit
                  </Button>
                )}
                {can && (
                  <Button
                    size="sm"
                    variant="quiet"
                    id={"drop-" + c.key}
                    aria-label={"Remove " + c.name}
                    onClick={() => ask({ c }, "drop-" + c.key)}
                  >
                    Remove
                  </Button>
                )}
              </span>
            </div>
          );
        })}
      </div>
      {!!list?.bots.length && (
        <div class="card" id="set-bots">
          <div class="kv">
            <span class="lbl">
              <b>Bots</b>
              <span class="t3">The connections the channels use. One bot can serve several channels.</span>
            </span>
          </div>
          {list.bots.map((b) => (
            <div class="kv" key={b.app + b.name}>
              <span class="lbl">
                <b>
                  {appOf(list, b.app).label} {b.name}
                </b>
                <span class="t3">
                  {b.channels ? `${b.channels} ${b.channels === 1 ? "channel" : "channels"}` : "no channel uses it"}
                </span>
                {warn(b.error)}
              </span>
              <St
                s={b.error ? "needs_you" : b.channels ? "ready" : "idle"}
                word={b.error ? "off" : b.channels ? "on" : "unused"}
              />
              {can && (
                <span class="btns">
                  <Button
                    size="sm"
                    variant="quiet"
                    id={botId(b)}
                    aria-label={`${b.stored ? "Replace" : "Set"} the token of ${appOf(list, b.app).label} ${b.name}`}
                    onClick={() => setOpen({ kind: "token", bot: b })}
                  >
                    {b.stored ? "Replace token" : "Set token"}
                  </Button>
                  {b.stored && !b.channels && (
                    <Button
                      size="sm"
                      variant="quiet"
                      id={"drop-" + botId(b)}
                      aria-label={`Remove ${appOf(list, b.app).label} ${b.name}`}
                      onClick={() => ask({ b }, "drop-" + botId(b))}
                    >
                      Remove
                    </Button>
                  )}
                </span>
              )}
            </div>
          ))}
        </div>
      )}
      {list && open?.kind === "form" && (
        <ChannelDrawer
          list={list}
          start={open.form}
          back={focusOn(open.back)}
          onList={setList}
          onReload={read}
          onClose={() => setOpen(null)}
          onSaved={(s, name) => {
            done(s, `${name} saved`);
            setOpen(null);
          }}
        />
      )}
      {list && open?.kind === "token" && (
        <TokenDrawer
          list={list}
          bot={open.bot}
          onClose={() => setOpen(null)}
          onSaved={(s) => {
            done(s, "Token saved");
            setOpen(null);
          }}
        />
      )}
      <AlertDialog
        open={!!drop}
        onClose={() => setDrop(null)}
        title={drop?.c ? `Remove ${drop.c.name}?` : "Remove this bot?"}
        description={drop?.c ? removal(drop.c) : "Its token is deleted from smithy's key store."}
        confirmLabel="Remove"
        cancelLabel="Keep"
        tone="danger"
        loading={busy === "drop"}
        onConfirm={remove}
        returnFocus={focusOn(dropped.current)}
      />
    </>
  );
}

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
  return (
    <Field label={label} description={hint} message={error} messageType="error">
      <PasswordField
        id={id}
        value={value}
        onInput={(e: Event) => onInput(val(e))}
        placeholder={keep ? "empty keeps the stored one" : undefined}
        autoComplete="off"
        spellcheck={false}
        showLabel="Show what you typed"
        hideLabel="Hide what you typed"
      />
    </Field>
  );
}

// Foot holds the buttons of a drawer; its submit button belongs to the form with id form.
function Foot({ form, label, busy, onClose }: { form: string; label: string; busy: boolean; onClose: () => void }) {
  return (
    <span class="btns">
      <Button variant="primary" type="submit" form={form} loading={busy} labels={{ loading: "Saving" }}>
        {label}
      </Button>
      <Button variant="quiet" onClick={onClose}>
        Cancel
      </Button>
    </span>
  );
}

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
      setBad({ field: shown().includes(f) ? f : "", msg: err(x) });
    },
  };
}

function TokenDrawer({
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
    <Drawer
      open
      onClose={onClose}
      title={`Token of ${app.label} ${bot.name}`}
      description="It goes to smithy's key store on the daemon's machine and is not shown again."
      initialFocus={() => document.getElementById("chan-token")}
      returnFocus={focusOn(botId(bot))}
      footer={<Foot form="bot-form" label="Save token" busy={busy} onClose={onClose} />}
    >
      <form id="bot-form" class="chan-form" noValidate onSubmit={save}>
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
        {no.rest && <Notice variant="danger">{no.rest}</Notice>}
      </form>
    </Drawer>
  );
}

const MODES = [
  { value: "chat", label: "Chat" },
  { value: "ideas", label: "Ideas" },
  { value: "notify", label: "Alerts only" },
];
const MODE_HINT: Record<string, string> = {
  chat: "A message starts a session, and its thread carries it on.",
  ideas: "A message becomes a draft task for you to approve.",
  notify: "It posts alerts and starts nothing.",
};
const HEARS = [
  { value: "all", label: "Every message" },
  { value: "tag", label: "#smithy or a mention" },
];

// Group is a labelled set of segments with its hint, as Field is for one control.
const Group = ({ label, hint, children }: { label: string; hint?: string; children: ComponentChildren }) => (
  <div class="sph-field">
    <span class="sph-field__label">{label}</span>
    {children}
    {hint && <p class="sph-field__description">{hint}</p>}
  </div>
);

function ChannelDrawer({
  list,
  start,
  back,
  onList,
  onReload,
  onClose,
  onSaved,
}: {
  list: ChannelList;
  start: ChannelForm;
  back: () => HTMLElement | null;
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
    <TextField
      id={"chan-" + k}
      label={label}
      hint={hint}
      value={f[k]}
      message={no.at(k)}
      messageType="error"
      autoComplete="off"
      onInput={(e: Event) => set({ [k]: val(e) })}
      {...more}
    />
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
  const folders = [{ value: "", label: "The daemon's default project" }, ...dirs];
  if (f.project && !folders.some((d) => d.value === f.project)) folders.push({ value: f.project, label: f.project });
  return (
    <Drawer
      open
      onClose={onClose}
      title={f.was ? "Edit " + f.was.name : "Add a channel"}
      description={
        f.was ? `A ${app.label} channel.` : "A place on Telegram, Slack or Discord, and what a message does there."
      }
      initialFocus={() => document.getElementById("chan-name")}
      returnFocus={back}
      footer={<Foot form="chan-form" label={f.was ? "Save" : "Add channel"} busy={busy} onClose={onClose} />}
    >
      <form id="chan-form" class="chan-form" noValidate onSubmit={save}>
        {text("name", "Name", "What you call it here and in /channels test.", { maxLength: 80 })}
        {has("app") && (
          <Group label="App">
            <SegmentedControl
              ariaLabel="App"
              fullWidth
              options={list.apps.map((a) => ({ value: a.name, label: a.label }))}
              value={f.app}
              onValueChange={(v) => set({ app: v })}
            />
          </Group>
        )}
        <Field
          label="Bot"
          htmlFor="chan-bot"
          description={
            moved
              ? "The new bot must be in the channel too. Open threads go over to it."
              : "The connection it uses. Each bot has its own token."
          }
          message={no.at("bot")}
          messageType="error"
        >
          <Select id="chan-bot" ariaLabel="Bot" value={f.bot} options={bots} onValueChange={(v) => set({ bot: v })} />
        </Field>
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
          <SegmentedControl
            ariaLabel="Mode"
            fullWidth
            options={MODES}
            value={f.mode}
            onValueChange={(v) => set({ mode: v })}
          />
        </Group>
        {has("trigger") && (
          <Group label="Hears">
            <SegmentedControl
              ariaLabel="Hears"
              fullWidth
              options={HEARS}
              value={f.trigger}
              onValueChange={(v) => set({ trigger: v })}
            />
          </Group>
        )}
        {has("project") && (
          <Field
            label="Project"
            htmlFor="chan-project"
            description="The folder its sessions run in. Type a full path for one that is not listed."
            message={no.at("project")}
            messageType="error"
          >
            <Combobox
              id="chan-project"
              ariaLabel="Project"
              options={folders}
              value={f.project}
              onValueChange={(v) => set({ project: v })}
              placeholder={folders[0].label}
              allowCustom
              searchPlaceholder="Search or type a folder"
            />
          </Field>
        )}
        {text(
          "users",
          f.mode === "notify" ? "Who may answer there" : "Who it hears",
          `User ids, separated by commas. Empty is nobody. ${app.users}`,
          code,
        )}
        <CheckboxGroup
          label="Alerts"
          description={
            f.mode === "notify"
              ? "None ticked sends the usual ones."
              : "Alerts about other work to post there too; none unless you tick them."
          }
          orientation="horizontal"
          options={list.kinds.map((k) => ({ value: k, label: k }))}
          values={f.kinds}
          onValuesChange={(v) => set({ kinds: v })}
          message={no.at("kinds")}
          messageType="error"
        />
        {has("as") &&
          text(
            "as",
            "Answers as",
            "The bot: the name of a file in ~/.smithy/bots, without .md. Empty is smithy itself.",
            code,
          )}
        {has("prompt") && (
          <Field
            label="Prompt"
            htmlFor="chan-prompt"
            description="Instructions for the sessions it starts. It grants no permission."
            message={no.at("prompt")}
            messageType="error"
          >
            <Textarea id="chan-prompt" rows={4} value={f.prompt} onInput={(e: Event) => set({ prompt: val(e) })} />
          </Field>
        )}
        {f.was?.from && (
          <Notice variant="info">
            It comes from the setting {f.was.from}. Saving makes it an entry of connect.channels, which goes before that
            setting.
            {f.was.app === "telegram" && f.was.mode === "notify"
              ? " An alerts channel of the list does not take idea: and /server messages."
              : ""}
          </Notice>
        )}
        {no.rest && <Notice variant="danger">{no.rest}</Notice>}
      </form>
    </Drawer>
  );
}
