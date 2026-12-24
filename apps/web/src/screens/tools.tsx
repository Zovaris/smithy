// Tools: every tool an agent of smithy can use, where it comes from, how often it was used and how often
// it failed, with a switch for each one that smithy can take away.
import { useState } from "preact/hooks";
import { Box, Btn, Dialog, Empty, Fold, Harness, I, type Icon, Page, Row, Search, Seg, Switch } from "../kit/kit";
import { setSetting } from "../lib/actions";
import { fails, tell } from "../lib/notify";
import {
  addServer,
  calls,
  type Days,
  failed,
  first,
  groups,
  health,
  idle,
  loadTools,
  named,
  nameOf,
  pickTools,
  ranked,
  removeServer,
  serverTools,
  shaky,
  switchServer,
  switchTool,
  type ToolInfo,
  type ToolServer,
  used,
} from "../lib/reach";
import { plural } from "../lib/text";
import { Tabs, useLoad, Wait } from "./reachparts";

const DAYS: Record<string, Days> = { "7 days": 7, "30 days": 30 };
const ICON: Record<string, Icon> = { smithy: "spark", api: "robot", apps: "plug", external: "server", own: "user" };
const TITLE: Record<string, string> = { api: "Agents smithy runs itself", apps: "Your apps" };
const WHO: Record<string, string> = { bots: "Only bots in a chat", sessions: "Only sessions, not background work" };

// Servers added since this page loaded: nobody had the time to use them.
const added = new Set<string>();
const title = (s: ToolServer) => TITLE[s.kind] ?? s.name;
const about = (s: ToolServer) =>
  s.kind === "smithy"
    ? "Built in: memory, board, questions, child agents and chats"
    : s.kind === "api"
      ? "Files, commands and code mode, for agents that run on an API key"
      : s.kind === "apps"
        ? s.enabled
          ? "Mail, calendar and the rest, through Composio"
          : "Off until you let a bot or a session use an app"
        : s.kind === "own"
          ? "From the agent's own settings, not from smithy"
          : [s.at, s.transport === "https" ? "over the network" : "runs on this machine"].filter(Boolean).join(", ");

function Tool({ t, dead, d, set }: { t: ToolInfo; dead: boolean; d: Days; set?: (on: boolean) => void }) {
  const [full, setFull] = useState(false);
  const bad = failed(t.use, d);
  return (
    <div class={dead || !t.enabled ? "off" : ""}>
      <code>{t.name}</code>
      {t.about ? (
        <button type="button" class="d reach-about" aria-expanded={full} onClick={() => setFull(!full)}>
          {full ? t.about : first(t.about)}
          {full &&
            ` ${t.who ? WHO[t.who] + ". " : ""}Used ${plural(t.use.calls7, "time", "times")} in 7 days, ${t.use.calls30} in 30.`}
        </button>
      ) : (
        <span class="d" />
      )}
      <span class="t3">
        {used(t.use, d)}
        {bad > 0 && <span class="reach-fail">, {bad} failed</span>}
      </span>
      {set ? <Switch on={!dead && t.enabled} set={set} label={t.name} /> : <span />}
    </div>
  );
}

type SP = { s: ToolServer; open: boolean; toggle: () => void; q: string; d: Days; reload: () => Promise<void> };
function Server({ s, open, toggle, q, d, reload }: SP) {
  const [all, setAll] = useState<ToolInfo[]>();
  const [asking, setAsking] = useState(false);
  const [gone, setGone] = useState(false);
  const [now, setNow] = useState<Record<string, boolean>>({});
  const on = now[""] ?? s.enabled;
  // One switch at a time shows its new place at once, and the list read again settles it.
  const flip = (key: string, x: boolean, do_: () => Promise<unknown>, t: string) => {
    setNow((n) => ({ ...n, [key]: x }));
    void do_()
      .then(reload)
      .then(() => tell({ k: "ok", t: `${t} is ${x ? "on" : "off"}`, d: "From the next session" }))
      .catch(fails(`Could not change ${t}`))
      .finally(() => setNow(({ [key]: _, ...n }) => n));
  };
  const server = (x: boolean) =>
    flip("", x, () => (s.kind === "smithy" ? setSetting("kit.mcp", String(x)) : switchServer(s.name, x)), s.name);
  const load = () => {
    setAsking(true);
    serverTools(s.name)
      .then((l) =>
        setAll(
          (l.tools ?? []).map((t) => ({
            name: t.name,
            enabled: t.enabled,
            switch: true,
            use: s.tools.find((x) => x.name === t.name)?.use ?? {
              calls7: 0,
              failed7: 0,
              calls30: 0,
              failed30: 0,
              total: 0,
            },
          })),
        ),
      )
      .catch(fails(`${s.name} did not answer`))
      .finally(() => setAsking(false));
  };
  const pick = (t: ToolInfo, x: boolean) => {
    if (s.kind !== "external") return flip(t.name, x, () => switchTool(t.name, x), t.name);
    const next = all!.map((y) => (y.name === t.name ? { ...y, enabled: x } : y));
    setAll(next);
    flip(
      t.name,
      x,
      () =>
        pickTools(s.name, next.every((y) => y.enabled) ? undefined : next.filter((y) => y.enabled).map((y) => y.name)),
      t.name,
    );
  };
  const hit = (t: ToolInfo) =>
    !q || title(s).toLowerCase().includes(q) || (t.name + " " + t.about).toLowerCase().includes(q);
  const tools = (all ?? s.tools).filter(hit).map((t) => ({ ...t, enabled: now[t.name] ?? t.enabled }));
  const n = calls(s.use, d);
  return (
    <section class={`${open ? "open" : ""} ${on ? "" : "dead"}`}>
      <div class="headr">
        <button type="button" class="head" aria-expanded={open} onClick={toggle}>
          <span class="ic">
            <I n={ICON[s.kind] ?? "tool"} />
          </span>
          <span class="tx">
            <b>{title(s)}</b>
            <span class="d">{about(s)}</span>
          </span>
          <span class="t3 uses">
            {s.kind === "external" && !s.tools.length ? "" : plural(s.tools.length, "tool", "tools") + ", "}
            {n ? "used " + plural(n, "time", "times") : "not used"}
          </span>
          <span class="marks">
            {s.agents
              .filter((a) => a !== "acp" && a !== "api")
              .map((a) => (
                <Harness a={a} z={24} />
              ))}
          </span>
          <I n="chev" />
        </button>
        {s.switch && <Switch on={on} set={server} label={title(s)} />}
      </div>
      <Fold open={open}>
        <div class="tls">
          {groups(tools, (t) => t.group ?? "").flatMap(([g, l]) => [
            g && (
              <h3 class="reach-kind" key={g}>
                {g}
              </h3>
            ),
            ...l.map((t) => (
              <Tool
                key={t.name}
                t={t}
                d={d}
                dead={!on}
                set={on && (s.kind === "external" ? all : t.switch) ? (x) => pick(t, x) : undefined}
              />
            )),
          ])}
          <div class="foot reach-foot">
            <p>
              {s.kind === "apps" && !s.enabled
                ? "No bot or session may use an app yet, so nobody gets these two tools."
                : s.kind === "own"
                  ? "Change it in the settings of the agent that brings it."
                  : s.kind === "api"
                    ? "What these may do is in Settings, Sessions, Agent permissions."
                    : named(s.agents).replace(/^t/, "T") + " get it."}
            </p>
            {s.kind === "apps" && (
              <a class="btn sm" href="#/apps">
                <I n="plug" z={15} />
                Choose apps
              </a>
            )}
            {s.kind === "external" && (
              <>
                {!all && on && (
                  <Btn s i="list" load={asking} on={load}>
                    {asking ? "Asking the server" : "Show all its tools"}
                  </Btn>
                )}
                <Btn s k="d" i="trash" on={() => setGone(true)}>
                  Remove
                </Btn>
              </>
            )}
          </div>
        </div>
      </Fold>
      <Dialog
        open={gone}
        close={() => setGone(false)}
        t={`Remove ${s.name}?`}
        w={420}
        foot={
          <>
            <Btn k="g" on={() => setGone(false)}>
              Keep it
            </Btn>
            <Btn
              k="d"
              i="trash"
              on={() => {
                setGone(false);
                removeServer(s.name)
                  .then(reload)
                  .then(() => tell({ k: "ok", t: `${s.name} was removed` }))
                  .catch(fails(`Could not remove ${s.name}`));
              }}
            >
              Remove
            </Btn>
          </>
        }
      >
        <p>smithy forgets its address or command. To only stop using it, turn it off.</p>
      </Dialog>
    </section>
  );
}

function Add({ open, close, done }: { open: boolean; close: () => void; done: (name: string) => void }) {
  const [where, setWhere] = useState("");
  const [name, setName] = useState<string>();
  const [busy, setBusy] = useState(false);
  const n = name ?? nameOf(where);
  const ok = where.trim() && /^[A-Za-z0-9_-]{1,64}$/.test(n) && !/^http:/i.test(where.trim());
  const add = () => {
    setBusy(true);
    addServer(n, where)
      .then(() => (setWhere(""), setName(undefined), close(), done(n)), fails("Could not add the server"))
      .finally(() => setBusy(false));
  };
  return (
    <Dialog
      open={open}
      close={close}
      t="Add an MCP server"
      foot={
        <>
          <Btn k="g" on={close}>
            Cancel
          </Btn>
          <Btn k="p" i="plus" off={!ok} load={busy} on={add}>
            Add
          </Btn>
        </>
      }
    >
      <label class={`lab ${/^http:/i.test(where.trim()) ? "bad" : ""}`}>
        Address or command
        <input
          class="inp"
          placeholder="https://… or npx -y some-server"
          value={where}
          onInput={(e) => setWhere(e.currentTarget.value)}
        />
        {/^http:/i.test(where.trim()) && <small>Start it with https://</small>}
      </label>
      <label class={`lab ${n && !/^[A-Za-z0-9_-]{1,64}$/.test(n) ? "bad" : ""}`}>
        Name
        <input class="inp" value={n} onInput={(e) => setName(e.currentTarget.value)} />
        {n && !/^[A-Za-z0-9_-]{1,64}$/.test(n) && <small>Letters, numbers, - and _ only</small>}
      </label>
      <p class="t3">
        Sessions of Claude Code, Codex and ACP agents get it. A command runs on this machine, as you. smithy keeps what
        you write here in its settings, so do not put a key in it.
      </p>
    </Dialog>
  );
}

export default function Tools() {
  const { data, err, again } = useLoad(loadTools);
  const [q, setQ] = useState("");
  const [days, setDays] = useState("30 days");
  const [open, setOpen] = useState("");
  const [add, setAdd] = useState(false);
  const d = DAYS[days];
  const find = q.trim().toLowerCase();
  const all = data?.servers ?? [];
  const l = all.filter(
    (s) =>
      !find ||
      title(s).toLowerCase().includes(find) ||
      s.tools.some((t) => (t.name + " " + t.about).toLowerCase().includes(find)),
  );
  const most = ranked(all, d);
  const top = most.slice(0, 5);
  const look = shaky(most).slice(0, 3);
  const still = idle(all, added).slice(0, 3);
  const well = health(all, d);
  const off = (s: ToolServer) =>
    void switchServer(s.name, false)
      .then(again)
      .then(() =>
        tell({
          k: "ok",
          t: `${s.name} is off`,
          act: ["Undo", () => void switchServer(s.name, true).then(again, fails("Could not turn it on"))],
        }),
      )
      .catch(fails(`Could not turn off ${s.name}`));
  return (
    <Page
      t="Tools"
      tools={
        <>
          <Search v={q} set={setQ} label="Search tools" />
          <Tabs at="tools" />
        </>
      }
    >
      {!data ? (
        <Wait what="the tools" err={err} again={again} />
      ) : (
        <>
          <div class="bar2">
            <Seg v={days} of={Object.keys(DAYS)} set={setDays} />
            <span class="sp" />
            <Btn i="plus" on={() => setAdd(true)}>
              Add a server
            </Btn>
          </div>
          {!find && (
            <div class="two2 reach-two">
              <Box t="Most used">
                {top.length ? (
                  top.map((t) => (
                    <div class="use" key={t.server + t.name}>
                      <span>
                        {t.name}
                        <span class="t3">{t.server === "api" ? "built in" : t.server}</span>
                        <b>{t.n}</b>
                      </span>
                      <i>
                        <u style={{ width: `${(t.n / top[0].n) * 100}%` }} />
                      </i>
                    </div>
                  ))
                ) : (
                  <Empty i="tool" t="No calls yet" d="The tools your sessions use most show here." />
                )}
              </Box>
              <Box t="Worth a look">
                {look.map((t) => (
                  <Row
                    key={t.server + t.name}
                    lead={
                      <span class="ic warn">
                        <I n="warn" />
                      </span>
                    }
                    t={`${t.name} fails often`}
                    d={`${t.bad} of ${t.n} calls, from ${t.server === "api" ? "smithy" : t.server}`}
                  />
                ))}
                {still.map((s) => (
                  <Row
                    key={s.name}
                    lead={
                      <span class="ic">
                        <I n="clock" />
                      </span>
                    }
                    t={`Nobody used ${s.name}`}
                    d="Not once in 30 days, and each session still starts it"
                    right={
                      <Btn i="x" on={() => off(s)}>
                        Turn off
                      </Btn>
                    }
                  />
                ))}
                {!look.length &&
                  !still.length &&
                  (well.calls ? (
                    <>
                      <Row
                        lead={
                          <span class="ic">
                            <I n="check" />
                          </span>
                        }
                        t="No tool fails often"
                        d={`${well.failed} of ${plural(well.calls, "call", "calls")} failed in ${days}`}
                      />
                      <Row
                        lead={
                          <span class="ic">
                            <I n="clock" />
                          </span>
                        }
                        t={`${well.unused} of ${plural(well.tools, "tool", "tools")} not used in ${days}`}
                        d="Open a server below to turn some off"
                      />
                    </>
                  ) : (
                    <Empty
                      i="check"
                      t="Nothing yet"
                      d="A tool that fails often, or a server nobody uses, shows here."
                    />
                  ))}
              </Box>
            </div>
          )}
          <h2 class="h2 big">Where they come from</h2>
          <div class="agents">
            {l.map((s) => (
              <Server
                key={s.kind + s.name}
                s={s}
                q={find}
                d={d}
                open={!!find || open === s.kind + s.name}
                toggle={() => setOpen(open === s.kind + s.name ? "" : s.kind + s.name)}
                reload={again}
              />
            ))}
          </div>
          {!l.length && <p class="nil">No tool matches.</p>}
          <p class="t3 reach-note">
            Counted from what sessions wrote down. {named(data.silent)} do not say which tools they call, so their
            sessions are not in the counts. A switch works from the next session.
          </p>
        </>
      )}
      <Add
        open={add}
        close={() => setAdd(false)}
        done={(n) => (
          added.add(n),
          setOpen("external" + n),
          again().then(() => tell({ k: "ok", t: `${n} was added`, d: "Open it to see its tools" }))
        )}
      />
    </Page>
  );
}
