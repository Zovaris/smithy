// Agents are the harnesses smithy drives: which are ready and what they have, which one new
// sessions start with, how to install the rest, and the providers reached by API.
import { useEffect, useState } from "preact/hooks";
import { Badge, Box, Btn, Dial, Dialog, Fold, Harness, I, Page, Row, Search } from "../kit/kit";
import { Loading } from "../components/loading";
import { Confirm } from "../components/pick";
import { when } from "../components/limits";
import { binary, harnessOf, loadVersion, skillsLine, split } from "../lib/agents";
import { loadSetup, useLive } from "../lib/live";
import { fails, notify } from "../lib/notify";
import {
  choice,
  installAgent,
  installSkills,
  isDefault,
  loadModels,
  modelRows,
  setDefault,
  type ModelList,
  type Ready,
  type Setup,
} from "../lib/setup";
import { agentName, type AgentLimits, windowName } from "../lib/shellbar";
import { useModelName } from "../lib/modelname";
import { useLimits } from "../shell/limits";
import { Failed } from "./failed";
import "./agents.css";

const title = (r: Ready) => r.display || agentName(r.name);
/** nearest is the limit that matters first, its 5 hours or else its fullest one, with how full it is in percent. */
const nearest = (l?: AgentLimits) => {
  const w =
    l?.windows.find((x) => x.id === "five_hour") ??
    [...(l?.windows ?? [])].sort((a, b) => b.utilization - a.utilization)[0];
  return w && { name: windowName(w)[1], used: Math.round(w.utilization) };
};
const copy = (text: string) =>
  void navigator.clipboard.writeText(text).then(() => void notify("Command copied"), fails("Could not copy"));

export default function Agents() {
  const live = useLive();
  const limits = useLimits(live);
  const [s, setS] = useState<Setup | null>(live.setup ?? null);
  const [err, setErr] = useState("");
  const [open, setOpen] = useState<string>();
  const [pick, setPick] = useState<Ready | null>(null);
  const [ask, setAsk] = useState<Ready | null>(null);
  const [busy, setBusy] = useState("");
  const load = () =>
    loadSetup().then((x) => (x ? (setS(x), setErr("")) : setErr("smithy did not answer. Try again in a moment.")));
  useEffect(() => void load(), []);

  if (!s)
    return (
      <Page t="Agents">
        {err ? (
          <Failed what="the agents" err={err} again={() => void load()} />
        ) : (
          <Loading page={false} label="Looking for agents" />
        )}
      </Page>
    );
  const { ready, missing, api } = split(s.agents);
  const shown = open ?? ready.find((r) => isDefault(r, s.default))?.name ?? ready[0]?.name;

  const run = (key: string, done: Promise<unknown>) => {
    setBusy(key);
    setErr("");
    void done.then(load, (e) => setErr(e.message)).finally(() => setBusy(""));
  };
  const install = (r: Ready) =>
    run(
      "install " + r.name,
      installAgent(r.name).then((x) => {
        if (!x.found)
          void notify(
            `${title(r)} installed, but smithy can't find it on its PATH yet. Add its folder and restart smithy.`,
          );
      }),
    );

  return (
    <Page
      t="Agents"
      tools={
        <Btn i="turn" load={busy === "check"} on={() => run("check", Promise.resolve())}>
          Check again
        </Btn>
      }
    >
      {err && (
        <p class="agents-bad" role="alert">
          {err}
        </p>
      )}
      {!ready.length && <p class="agents-nil">No agent is installed yet. Install one below, then sign in.</p>}
      <div class="agents">
        {ready.map((r) => (
          <Agent
            key={r.name}
            r={r}
            s={s}
            limits={limits.find((l) => l.agent === r.name)}
            open={shown === r.name}
            toggle={() => setOpen(shown === r.name ? "" : r.name)}
            change={() => setPick(r)}
            busy={busy}
            run={run}
          />
        ))}
      </div>
      {!!missing.length && (
        <Box t="Not installed">
          {missing.map((r) => (
            <Row
              key={r.name}
              lead={
                <span class="dim">
                  <Harness a={r.name} z={36} />
                </span>
              }
              t={title(r)}
              d={
                <>
                  <code class="agents-cmd">{r.fix || r.detail}</code>
                  <span class="agents-then">Then sign in by running {binary(r)} once.</span>
                </>
              }
              cls="agents-missing"
              right={
                <>
                  {r.fix && (
                    <Btn k="g" i="copy" label={"Copy the install command for " + title(r)} on={() => copy(r.fix!)} />
                  )}
                  {r.installable && (
                    <Btn load={busy === "install " + r.name} off={!!busy} on={() => setAsk(r)}>
                      Install
                    </Btn>
                  )}
                </>
              }
            />
          ))}
        </Box>
      )}
      {!!api.length && (
        <Box t="By API" r={<span class="t3">Any model behind a key</span>}>
          {api.map((r) => (
            <Row
              key={r.name}
              lead={<Harness a={r.name} z={36} />}
              t={
                <>
                  {title(r)}
                  {isDefault(r, s.default) && s.chosen && <Badge>default</Badge>}
                </>
              }
              d={
                r.ready ? "Ready" + (r.detail ? ", " + r.detail : "") : r.detail === "no key" ? "No key yet" : r.detail
              }
              href={r.ready || r.detail !== "no key" ? undefined : "#/settings/keys"}
              right={
                r.ready ? (
                  <Btn on={() => setPick(r)}>{isDefault(r, s.default) && s.chosen ? "Change model" : "Use"}</Btn>
                ) : r.detail === "no key" ? (
                  <span class="t3">Add a key in Settings</span>
                ) : (
                  <code class="agents-cmd">{r.fix}</code>
                )
              }
            />
          ))}
          <Row
            lead={
              <span class="ic">
                <I n="edit" />
              </span>
            }
            t="Keys and endpoints"
            d="Kept in Settings"
            href="#/settings/keys"
          />
        </Box>
      )}
      {pick && (
        <ModelPick
          r={pick}
          s={s}
          close={() => setPick(null)}
          saved={() => {
            setPick(null);
            void load();
          }}
        />
      )}
      <Confirm
        open={!!ask}
        close={() => setAsk(null)}
        t={"Install " + (ask ? title(ask) : "") + "?"}
        act="Install"
        k="p"
        i="down"
        on={() => ask && install(ask)}
      >
        This runs on the machine smithy is on: <code class="agents-cmd">{ask?.fix}</code>
      </Confirm>
    </Page>
  );
}

function Agent({
  r,
  s,
  limits,
  open,
  toggle,
  change,
  busy,
  run,
}: {
  r: Ready;
  s: Setup;
  limits?: AgentLimits;
  open: boolean;
  toggle: () => void;
  change: () => void;
  busy: string;
  run: (key: string, done: Promise<unknown>) => void;
}) {
  const [version, setVersion] = useState("");
  useEffect(() => {
    if (open) loadVersion(r.name).then(setVersion, () => {});
  }, [open, r.detail]);
  const cur = isDefault(r, s.default);
  const h = harnessOf(s.harnesses, r.name);
  const missing = h?.present ? h.missing.length : 0;
  const near = nearest(limits);
  const used = limits?.limited_until ? 100 : (near?.used ?? -1);
  const id = cur ? (s.default.model ?? "") : "";
  // The agent says what it starts with; it is only asked once its card is open.
  const model = useModelName(r.name, id, open);
  const account = limits?.limited_until
    ? "Limited until " + when(limits.limited_until)
    : near
      ? `${near.name}: ${near.used}% used`
      : "Reports no limits";
  return (
    <section class={open ? "open" : ""}>
      <button type="button" class="head" aria-expanded={open} onClick={toggle}>
        <Dial v={used} z={46}>
          <Harness a={r.name} z={43} />
        </Dial>
        <span class="tx">
          <b>
            {title(r)}
            {cur && <em>default</em>}
          </b>
          <span class="d">{model ? `Ready, ${model}` : "Ready"}</span>
        </span>
        {!!missing && (
          <span class="need">
            {missing} {missing === 1 ? "skill" : "skills"} missing
          </span>
        )}
        <I n="chev" />
      </button>
      <Fold open={open}>
        <div class="body">
          <dl>
            <dt>Account</dt>
            <dd>
              {account}
              <a class="lk" href="#/usage">
                Usage
              </a>
            </dd>
            <dt>Model</dt>
            <dd>
              {model ? model + (id ? "" : ", its own default") : "Its own default"}
              <button type="button" class="lk" onClick={change}>
                Change
              </button>
            </dd>
            {h && (
              <>
                <dt>Skills</dt>
                <dd>
                  {skillsLine(h)}
                  <a class="lk" href="#/skills">
                    See them
                  </a>
                </dd>
                <dt>MCP servers</dt>
                <dd>
                  {h.mcp_error ? <span class="agents-fail">{h.mcp_error}</span> : h.mcp.join(", ") || "None yet"}
                  <a class="lk" href="#/tools">
                    Manage
                  </a>
                </dd>
              </>
            )}
            <dt>Program</dt>
            <dd>
              <code>{r.detail}</code>
              {version && ", version " + version}
            </dd>
          </dl>
          <div class="acts2">
            {!(cur && s.chosen) && (
              <Btn
                k="p"
                load={busy === "default " + r.name}
                on={() => run("default " + r.name, setDefault({ agent: r.name, model: "" }))}
              >
                Make it the default
              </Btn>
            )}
            {h && !!h.missing.length && (
              <Btn
                load={busy === "skills " + r.name}
                off={!!busy}
                on={() => run("skills " + r.name, installSkills(r.name))}
              >
                {h.missing.length === 1
                  ? "Install the missing skill"
                  : `Install the ${h.missing.length} missing skills`}
              </Btn>
            )}
          </div>
          <p class="agents-sign">
            To sign in again, run <code class="agents-cmd">{binary(r)}</code> in a terminal.
            <Btn s k="g" i="copy" label={"Copy the command to sign in to " + title(r)} on={() => copy(binary(r))} />
          </p>
        </div>
      </Fold>
    </section>
  );
}

// ModelPick is the model new sessions start with: the ones the agent reports, or one typed.
function ModelPick({ r, s, close, saved }: { r: Ready; s: Setup; close: () => void; saved: () => void }) {
  const [list, setList] = useState<ModelList | null>(null);
  const [q, setQ] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const read = (again: boolean) => {
    setBusy(again);
    loadModels(r.name, again)
      .then(
        (l) => (setList(l), setErr(l.error ?? "")),
        (e) => setErr(e.message),
      )
      .finally(() => setBusy(false));
  };
  useEffect(() => read(false), []);
  const now = !isDefault(r, s.default)
    ? null
    : r.kind === "api"
      ? s.default.agent.split("/").slice(1).join("/")
      : (s.default.model ?? "");
  const use = (id: string) => {
    const c = choice(r, id);
    if (!c) return;
    setDefault(c).then(saved, (e) => setErr(e.message));
  };
  const rows = modelRows(list, q, r.kind);
  return (
    <Dialog
      open
      close={close}
      t={"Model for " + title(r)}
      w={480}
      foot={
        <>
          <Btn k="g" i="turn" load={busy} on={() => read(true)}>
            Ask again
          </Btn>
          <Btn k="g" on={close}>
            Cancel
          </Btn>
        </>
      }
    >
      <p class="agents-nil">New sessions start with {title(r)} and the model you choose.</p>
      <Search v={q} set={setQ} label="Search or type a model" />
      {err && (
        <p class="agents-bad" role="alert">
          {err}
        </p>
      )}
      <div class="agents-models">
        {!list && !err && <p class="agents-nil">Asking {title(r)}…</p>}
        {rows.map((m) => (
          <button type="button" key={m.id} aria-pressed={now === m.id} onClick={() => use(m.id)}>
            <span>
              {m.label}
              {m.hint && <small>{m.hint}</small>}
            </span>
            {now === m.id && <I n="check" />}
          </button>
        ))}
      </div>
    </Dialog>
  );
}
