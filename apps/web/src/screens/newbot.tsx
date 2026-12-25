// A new bot (#/newbot), or the file of one there is (#/newbot/<name>): its face, what it is for, what it
// runs on and where it answers. The page edits the text of the file, so what it does not show stays.
import { useMemo, useState } from "preact/hooks";
import { navigate, useHashLocation } from "wouter-preact/use-hash-location";
import { Loading } from "../components/loading";
import { ModelMenu } from "../features/chat/modelmenu";
import { Btn, Check, Dialog, Empty, Face, Fold, I, Menu, Page, Pop, Seg, useFaces } from "../kit/kit";
import { facesOf, faceText, KEYS, parse, type Parts, pick } from "../kit/faces";
import type { BotInfo, BotList } from "../lib/api.gen";
import {
  BOT_NAME,
  botEdit,
  botPath,
  editBot,
  type Place,
  places,
  removeBotFile,
  reloadBots,
  saveBotFile,
  setBots,
  useBots,
} from "../lib/bots";
import { headOf, modelLine, runsOn, setHead, setTold, skillsOf, toldOf } from "../lib/botfile";
import { APP } from "../lib/channels";
import { useLive } from "../lib/live";
import { useModelName } from "../lib/modelname";
import { fails, notifyUndo } from "../lib/notify";
import { effortOptions } from "../lib/parity";
import type { Ready } from "../lib/setup";
import { agentName } from "../lib/store";
import { setSchedule } from "../lib/workflows";
import "./newbot.css";

const why = (x: unknown) => String((x as Error)?.message ?? x);
const PART: [keyof Parts, string][] = [
  ["shape", "Shape"],
  ["color", "Colour"],
  ["hair", "Hair"],
  ["eyes", "Eyes"],
  ["mouth", "Mouth"],
  ["extra", "Extra"],
];
const MERGES: [string, string, string][] = [
  ["", "As smithy is set", "What Settings say for every bot"],
  ["auto", "By itself", "Once the checks pass"],
  ["manual", "After you say yes", "It asks you each time"],
];

export default function NewBot() {
  const at = decodeURIComponent(useHashLocation()[0].split("?")[0].split("/")[2] ?? "");
  const { list, error } = useBots();
  const back = at ? "#" + botPath(at) : "#/bots";
  const b = list?.bots.find((x) => x.name === at);
  if (list && (!at || b) && list.editable) return <Form key={at} list={list} b={b} />;
  return (
    <Page t={at ? "Edit " + at : "New bot"} up={back}>
      {error ? (
        <Empty i="warn" t="Could not read the bots" d={error}>
          <Btn i="turn" on={() => void reloadBots()}>
            Try again
          </Btn>
        </Empty>
      ) : !list ? (
        <Loading page={false} label="Reading the bots" />
      ) : at && !b ? (
        <Empty i="bot" t={`There is no bot ${at}`}>
          <a class="btn" href="#/bots">
            See all of them
          </a>
        </Empty>
      ) : (
        <Empty i="lock" t="Bots are not edited from here" d="Change their files on the machine where smithy runs." />
      )}
    </Page>
  );
}

function Form({ list, b }: { list: BotList; b?: BotInfo }) {
  const l = useLive();
  const faces = useFaces();
  const [was, setWas] = useState(b?.text ?? "");
  const [text, setText] = useState(was);
  const [typed, setTyped] = useState("");
  const [roll, setRoll] = useState(0);
  const [mine, setMine] = useState<Parts | null>(null);
  const [parts, setParts] = useState(false);
  const [tab, setTab] = useState("Form");
  const [where, setWhere] = useState<Place>({ at: "", app: "", channel: "" });
  const [busy, setBusy] = useState(false);
  const [bad, setBad] = useState("");
  const [said, setSaid] = useState("");
  const [drop, setDrop] = useState(false);

  const name = b?.name ?? typed.trim().toLowerCase().replace(/\s+/g, "-");
  const taken = !b && list.bots.some((x) => x.name === name);
  const wrong = !!name && !b && !BOT_NAME.test(name);
  const set = (k: Parameters<typeof setHead>[1], v: string) => setText((t) => setHead(t, k, v));

  // A new bot takes the face its name gives, unlike the ones there are, until you choose one.
  const given = useMemo(() => {
    const k = (name || "new bot") + (roll || "");
    return facesOf([...Object.keys(faces).filter((n) => n !== b?.name), k], faces)[k] ?? pick(k);
  }, [faces, name, roll]);
  const written = headOf(text, "face").trim();
  const face = mine ?? (written ? parse(written, name) : b && !roll ? (faces[b.name] ?? pick(b.name)) : given);
  const wear = (p: Parts) => (setMine(p), set("face", faceText(p)));
  const another = () => {
    const k = (name || "new bot") + (roll + 1);
    const others = Object.keys(faces).filter((n) => n !== b?.name);
    setRoll(roll + 1);
    wear(facesOf([...others, k], faces)[k]);
  };

  const final = b || written ? text : setHead(text, "face", faceText(face));
  const dirty = b ? final !== was || !!where.at : !!(typed || text);
  const ready =
    !!name &&
    !wrong &&
    !taken &&
    !!toldOf(final).trim() &&
    (where.at !== "+" || (!!where.channel.trim() && !!where.app));
  const need = !name
    ? "Give it a name."
    : !toldOf(final).trim()
      ? "Say what it is told."
      : where.at === "+" && !where.channel.trim()
        ? "Name the new channel."
        : "";

  const save = () => {
    if (!ready || busy || !dirty) return;
    setBusy(true);
    setBad("");
    saveBotFile(name, botEdit(final, was, where))
      .then(
        (x) => {
          const now = x.bots.find((y) => y.name === name);
          setBots(x);
          // What did not come out (a channel it has not got) stays in view.
          if (x.said && !now?.channels.some((c) => !b?.channels.some((o) => o.name === c.name))) {
            setSaid(x.said);
            setWas(now?.text ?? final);
          } else navigate(botPath(name) + (b ? "" : "/new"));
        },
        (e) => setBad(why(e)),
      )
      .finally(() => setBusy(false));
  };
  const remove = () => {
    if (!b) return;
    setDrop(false);
    removeBotFile(b.name).then((x) => {
      setBots(x);
      // One that comes with smithy is still there, as it came.
      const left = x.bots.find((y) => y.name === b.name);
      navigate(botPath(left?.name));
      void notifyUndo(left ? `${b.name} is as it came` : `${b.name} is deleted`, () =>
        saveBotFile(b.name, { text: b.text, was: left?.text ?? "" }).then(setBots, fails("Could not bring it back")),
      );
    }, fails("Could not delete it"));
  };
  const on = b?.routines.filter((r) => r.enabled) ?? [];
  const pause = () =>
    void Promise.all((on.length ? on : (b?.routines ?? [])).map((r) => setSchedule(r.name, !on.length))).then(
      () => reloadBots(),
      fails("Could not change its routines"),
    );

  if (said)
    return (
      <Page t={b ? "Edit " + name : "New bot"} up="#/bots">
        <Empty n={name} t={b ? "It is saved" : `${name} is ready`} d={said}>
          <a class="btn p" href={"#" + botPath(name)}>
            Talk to {name}
          </a>
          <a class="btn" href="#/settings/channels">
            Channels
          </a>
        </Empty>
      </Page>
    );
  return (
    <Page
      t={b ? "Edit " + b.name : "New bot"}
      up={b ? "#" + botPath(b.name) : "#/bots"}
      tools={
        <>
          <Seg v={tab} of={["Form", "File"]} set={setTab} />
          {b && (!b.ours || b.routines.length > 0) && (
            <Menu
              label={"More about " + b.name}
              of={
                [
                  ...(b.routines.length
                    ? [
                        [
                          on.length ? "pause" : "play",
                          on.length ? "Pause its routines" : "Resume its routines",
                          pause,
                        ] as const,
                      ]
                    : []),
                  ...(b.ours ? [] : [["trash", "Delete its file", () => setDrop(true), true] as const]),
                ] as unknown as Parameters<typeof Menu>[0]["of"]
              }
            />
          )}
        </>
      }
    >
      <form
        class="nb newbot"
        onSubmit={(e) => {
          e.preventDefault();
          save();
        }}
      >
        <span class="big">
          <Face key={faceText(face)} n="" parts={face} z={128} cls="in" />
        </span>
        <div class="newbot-face">
          <Btn k="g" i="turn" on={another}>
            Another face
          </Btn>
          <button type="button" class="btn g" aria-expanded={parts} onClick={() => setParts(!parts)}>
            <I n="palette" z={16} />
            Make your own
          </button>
        </div>
        <Fold open={parts}>
          <Maker p={face} set={wear} />
        </Fold>
        {tab === "File" ? (
          <>
            {!b && <Name v={typed} set={setTyped} name={name} taken={taken} wrong={wrong} />}
            <label>
              Its file
              <textarea
                class="newbot-file"
                rows={20}
                spellcheck={false}
                value={final}
                onInput={(e) => (setMine(null), setText(e.currentTarget.value))}
              />
            </label>
            <p class="newbot-hint">
              Between the two lines of dashes: about, model or role, effort, skills, face and autonomy (auto merges by
              itself, manual asks you). Below them, what it is told.
            </p>
          </>
        ) : (
          <>
            {!b && <Name v={typed} set={setTyped} name={name} taken={taken} wrong={wrong} />}
            <label>
              What it does
              <textarea
                class="newbot-about"
                rows={2}
                value={headOf(text, "about")}
                placeholder="Reviews the pull requests people paste here"
                onInput={(e) => set("about", e.currentTarget.value)}
              />
            </label>
            <label>
              What it is told
              <textarea
                rows={8}
                value={toldOf(text)}
                placeholder="What it does when somebody writes, how it answers, and what it never does."
                onInput={(e) => {
                  const v = e.currentTarget.value;
                  setText((t) => setTold(t, v));
                }}
              />
            </label>
            <Runs text={text} set={set} agents={l.setup?.agents.filter((a) => a.ready) ?? []} />
            <Skills all={l.setup?.skills ?? []} descs={l.setup?.descs} text={text} set={(v) => set("skills", v)} />
            <div class="fld" role="radiogroup" aria-label="Merges what it builds">
              Merges what it builds
              <div class="newbot-of">
                {MERGES.map(([v, t, d]) => (
                  <Check key={v} one on={headOf(text, "autonomy").trim() === v} set={() => set("autonomy", v)}>
                    <span class="tx">
                      <b>{t}</b>
                      <span class="d">{d}</span>
                    </span>
                  </Check>
                ))}
              </div>
            </div>
            <Where bots={list.bots} b={b} v={where} set={setWhere} />
          </>
        )}
        {bad && (
          <p class="newbot-bad" role="alert">
            {bad}
          </p>
        )}
        <button type="submit" class={`btn p ${busy ? "load" : ""}`} disabled={!ready || !dirty} aria-busy={busy}>
          {busy ? <i class="spin" /> : <I n={b ? "check" : "bot"} z={17} />}
          {b ? "Save" : "Create bot"}
        </button>
        <p class="newbot-hint newbot-end">
          {(dirty && need) ||
            (b
              ? "New conversations use what you save. Open ones keep what they started with."
              : "Next, you can give it something to do by itself, such as every morning.")}
        </p>
      </form>
      {b && (
        <Dialog
          open={drop}
          close={() => setDrop(false)}
          t={`Delete the file of ${b.name}?`}
          foot={
            <>
              <Btn on={() => setDrop(false)}>Keep it</Btn>
              <Btn k="d" i="trash" on={remove}>
                Delete
              </Btn>
            </>
          }
        >
          <p>
            A bot that comes with smithy goes back to its own instructions. Any other is gone. Its conversations stay in
            Sessions.
          </p>
        </Dialog>
      )}
    </Page>
  );
}

function Name(p: { v: string; set: (v: string) => void; name: string; taken: boolean; wrong: boolean }) {
  return (
    <label>
      Name
      <input
        value={p.v}
        placeholder="reviewer"
        autoCapitalize="none"
        autoComplete="off"
        spellcheck={false}
        aria-invalid={p.taken || p.wrong}
        onInput={(e) => p.set(e.currentTarget.value)}
      />
      {p.taken && (
        <small>
          There is already a bot with that name. <a href={editBot(p.name)}>Edit it</a>
        </small>
      )}
      {p.wrong && <small>Up to 32 letters, digits, hyphens and underscores, starting with a letter or a digit.</small>}
    </label>
  );
}

// Maker is every part of a face, each drawn on the face it would make.
function Maker({ p, set }: { p: Parts; set: (p: Parts) => void }) {
  const [k, setK] = useState<keyof Parts>("shape");
  const label = PART.find((x) => x[0] === k)![1];
  return (
    <div class="newbot-maker">
      <Seg v={label} of={PART.map((x) => x[1])} set={(t) => setK(PART.find((x) => x[1] === t)![0])} />
      <div class="parts newbot-parts" role="radiogroup" aria-label={label}>
        {KEYS[k].map((x) => (
          <button
            type="button"
            key={k + x}
            role="radio"
            aria-checked={p[k] === x}
            onClick={() => set({ ...p, [k]: x })}
          >
            <Face n="" parts={{ ...p, [k]: x }} z={52} />
            {x}
          </button>
        ))}
      </div>
    </div>
  );
}

function Runs({
  text,
  set,
  agents,
}: {
  text: string;
  set: (k: "model" | "effort", v: string) => void;
  agents: Ready[];
}) {
  const [pop, setPop] = useState("");
  // An agent by key has no line to write until its model is picked.
  const [half, setHalf] = useState("");
  const line = headOf(text, "model").trim();
  const role = headOf(text, "role").trim();
  const effort = headOf(text, "effort").trim();
  const run = runsOn(line);
  const agent = half || run.agent;
  const cur = agents.find((a) => a.name === agent);
  const to = (a: Ready | undefined) => {
    setPop("");
    set("effort", "");
    if (!a) return (setHalf(""), set("model", ""));
    const v = modelLine(a, "");
    setHalf(v ? "" : a.name);
    if (v) set("model", v);
    else setPop("model");
  };
  const efforts = agent ? effortOptions(agent) : [];
  const model = useModelName(agent, half ? "" : run.model, !!run.model && !half);
  return (
    <div class="fld">
      Runs on
      <div class="newbot-runs">
        <span class="an">
          <button
            type="button"
            class="sel"
            aria-label={`Agent: ${agent ? agentName(agent) : role ? `The ${role} role` : "The default agent"}`}
            aria-expanded={pop === "agent"}
            onClick={() => setPop(pop === "agent" ? "" : "agent")}
          >
            <span class="cut">{agent ? agentName(agent) : role ? `The ${role} role` : "The default agent"}</span>
            <I n="chev" z={14} />
          </button>
          <Pop open={pop === "agent"} close={() => setPop("")} at="start" w={260} cls="menu">
            <button type="button" class="opt" onClick={() => to(undefined)}>
              <span class="tx">
                <b>{role ? `The ${role} role` : "The default agent"}</b>
                <span class="d">{role ? "As your roster says" : "What Settings say for new sessions"}</span>
              </span>
              {!agent && <I n="check" z={15} />}
            </button>
            {agents.map((a) => (
              <button type="button" class="opt" key={a.name} onClick={() => to(a)}>
                <span class="tx">
                  <b>{agentName(a.name)}</b>
                  {a.kind === "api" && <span class="d">By key</span>}
                </span>
                {a.name === agent && <I n="check" z={15} />}
              </button>
            ))}
          </Pop>
        </span>
        {agent && (
          <span class="an">
            <button
              type="button"
              class="sel"
              aria-label={`Model and effort: ${[model || (cur?.kind === "api" ? "Pick a model" : "Its default model"), effort].filter(Boolean).join(", ")}`}
              aria-expanded={pop === "model"}
              onClick={() => setPop(pop === "model" ? "" : "model")}
            >
              <span class="cut">{model || (cur?.kind === "api" ? "Pick a model" : "Its default model")}</span>
              {effort && <span class="t3">{effort}</span>}
              <I n="chev" z={14} />
            </button>
            <Pop open={pop === "model"} close={() => setPop("")} at="start" w={330}>
              <ModelMenu
                agent={agent}
                kind={cur?.kind ?? "cli"}
                model={half ? "" : run.model}
                efforts={efforts}
                effort={effort}
                onModel={(m) => {
                  const v = modelLine(
                    cur ?? ({ name: agent, kind: agent.startsWith("api:") ? "api" : "cli" } as Ready),
                    m,
                  );
                  if (v) (set("model", v), setHalf(""));
                  setPop("");
                }}
                onEffort={(e) => set("effort", e)}
              />
            </Pop>
          </span>
        )}
      </div>
    </div>
  );
}

function Skills({
  all,
  descs,
  text,
  set,
}: {
  all: string[];
  descs?: Record<string, string>;
  text: string;
  set: (v: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const has = skillsOf(text);
  // One it names that is not installed here stays on the list, to be taken out.
  const names = [...new Set([...all, ...has])];
  if (!names.length) return null;
  const flip = (k: string) => set((has.includes(k) ? has.filter((x) => x !== k) : [...has, k]).join(", "));
  return (
    <div class="fld">
      <span class="newbot-top">
        Skills it starts with
        <span class="sp" />
        <button type="button" class="btn sm g" aria-expanded={open} onClick={() => setOpen(!open)}>
          {open ? "Done" : has.length ? "Change" : "Choose"}
        </button>
      </span>
      {!open && <span class="newbot-hint">{has.join(", ") || "None. It can still use any when asked."}</span>}
      <Fold open={open}>
        <div class="newbot-of newbot-skills">
          {names.map((k) => (
            <Check key={k} on={has.includes(k)} set={() => flip(k)}>
              <span class="tx" title={descs?.[k]}>
                <b>{k}</b>
                {(descs?.[k] || !all.includes(k)) && (
                  <span class="d cut">{all.includes(k) ? descs?.[k] : "Not installed here"}</span>
                )}
              </span>
            </Check>
          ))}
        </div>
      </Fold>
    </div>
  );
}

// Where gives it a channel. A channel has one bot: the free ones are those where smithy answers.
function Where({ bots, b, v, set }: { bots: BotInfo[]; b?: BotInfo; v: Place; set: (p: Place) => void }) {
  const { free, apps } = places(bots);
  const has = b?.channels ?? [];
  const main = b?.name === "smithy";
  const kind = v.at === "+" ? "A new channel" : v.at ? "A channel" : has.length ? "As it is" : "Only here";
  const of = [has.length ? "As it is" : "Only here", ...(free.length ? ["A channel"] : []), "A new channel"];
  const choose = (k: string) =>
    set({ ...v, at: k === "A new channel" ? "+" : k === "A channel" ? free[0] : "", app: v.app || (apps[0] ?? "") });
  return (
    <div class="fld">
      Where it answers
      {has.length > 0 && (
        <span class="newbot-hint">
          Here, and in {has.map((c) => `#${c.name} on ${APP[c.app] ?? c.app}${c.error ? " (off)" : ""}`).join(", ")}.
        </span>
      )}
      {main || !apps.length ? (
        <span class="newbot-hint">
          {!apps.length && "Here. Connect Discord, Slack or Telegram to give it a channel. "}
          <a href="#/settings/channels">{apps.length ? "Change its channels in Settings" : "Connect one"}</a>
        </span>
      ) : (
        <>
          <Seg v={kind} of={of} set={choose} />
          {kind === "A channel" && (
            <div class="newbot-of" role="radiogroup" aria-label="Channel">
              {free.map((c) => (
                <Check key={c} one on={v.at === c} set={() => set({ ...v, at: c })}>
                  #{c}
                </Check>
              ))}
            </div>
          )}
          {v.at === "+" && (
            <div class="newbot-new">
              <input
                aria-label="Name of the new channel"
                placeholder="reviews"
                value={v.channel}
                onInput={(e) => set({ ...v, channel: e.currentTarget.value })}
              />
              {apps.length > 1 && (
                <Seg
                  v={APP[v.app] ?? v.app}
                  of={apps.map((a) => APP[a] ?? a)}
                  set={(t) => set({ ...v, app: apps.find((a) => (APP[a] ?? a) === t) ?? v.app })}
                />
              )}
            </div>
          )}
          <span class="newbot-hint">
            {kind === "A channel"
              ? "smithy answers there now. This bot takes its place."
              : v.at === "+" && apps.length === 1
                ? `It is made on ${APP[apps[0]] ?? apps[0]}. A channel has one bot.`
                : "A channel has one bot."}
          </span>
        </>
      )}
    </div>
  );
}
