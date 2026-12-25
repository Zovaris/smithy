// Servers, the TUI's /servers: the machines this device talks to (switch, add by join string,
// address or Tailscale peer, rename, make default, remove, browse) and the desktop app's local daemon.
import { useEffect, useState } from "preact/hooks";
import { statusLine, type ServerRow, useServers } from "../../components/servers";
import { Badge, Box, Btn, Fold, Harness, I, Menu, Row, Switch } from "../../kit/kit";
import { loadSettings, setSetting } from "../../lib/actions";
import { authHeaders, currentServer, getTarget, pickServer } from "../../lib/auth";
import { getJSON } from "../../lib/client";
import { unreachable } from "../../lib/loaderr";
import type { ProjectList } from "../../lib/projects";
import {
  connectingLabel,
  desktopShell,
  joinServer,
  listPeers,
  localDaemonOn,
  makeDefault,
  needsCode,
  type Peer,
  removeServer,
  renameServer,
  sortServers,
  transportOf,
} from "../../lib/servers";
import type { Sess } from "../../lib/store";
import { transport } from "../../lib/transport";
import { Ask, Field, Modal, type Question, say, SRow, why } from "./parts";
import { Failed } from "../failed";

// read is a GET on a server: this machine's daemon straight, a saved one through the /v1/servers proxy.
async function read<T>(server: string, path: string): Promise<T> {
  if (server) return getJSON<T>(`/v1/servers/${encodeURIComponent(server)}${path}`);
  const t = getTarget();
  const r = await transport().fetch(t.base + path, { headers: authHeaders(t.token) });
  if (!r.ok) throw new Error(`HTTP ${r.status}`);
  return r.json() as Promise<T>;
}

// open goes to a project or a session of a server, moving this tab there if it is another one.
function open(server: string, hash: string, dir?: string) {
  try {
    if (dir) localStorage.setItem("smithy.dir", dir);
  } catch {
    /* no storage: the project is picked again */
  }
  if (server === currentServer()) {
    location.hash = hash;
    if (dir) location.reload();
  } else pickServer(server, hash);
}

// Inside is a server's projects and their latest sessions, without switching to it.
function Inside({ server }: { server: string }) {
  const [t, set] = useState<{ p: ProjectList["projects"]; s: Sess[] } | "error" | null>(null);
  useEffect(() => {
    Promise.all([
      read<ProjectList>(server, "/v1/projects"),
      read<{ sessions: Sess[] }>(server, "/v1/sessions?limit=50"),
    ]).then(
      ([p, s]) => set({ p: p.projects ?? [], s: (s.sessions ?? []).filter((x) => !x.archived) }),
      () => set("error"),
    );
  }, [server]);
  if (t === null) return <p class="set-inside t3">Reading projects</p>;
  if (t === "error") return <p class="set-inside t3">Could not read its projects.</p>;
  if (!t.p.length) return <p class="set-inside t3">No projects yet.</p>;
  return (
    <div class="set-inside">
      {t.p.map((p) => (
        <>
          <Row lead={<I n="folder" />} t={p.name} d={p.dir} on={() => open(server, "#/new", p.dir)} />
          {t.s
            .filter((s) => s.dir === p.dir)
            .slice(0, 8)
            .map((s) => (
              <Row
                cls="set-sub"
                lead={<Harness a={s.agent} z={26} />}
                t={s.title || s.id}
                on={() => open(server, `#/s/${encodeURIComponent(s.id)}`)}
              />
            ))}
        </>
      ))}
    </div>
  );
}

function Card({
  name,
  title,
  desc,
  state,
  def,
  acts,
}: {
  name: string;
  title: string;
  desc: string;
  state: "here" | "online" | "offline" | "connecting";
  def: boolean;
  acts: preact.ComponentChildren;
}) {
  const [shown, setShown] = useState(false);
  const off = state === "offline";
  return (
    <div class="set-server">
      <section class={state === "here" ? "on" : off ? "off" : ""} aria-label={"Server " + title}>
        <span class="ic">
          <I n="server" z={20} />
        </span>
        <div class="tx">
          <b>
            {title}
            {state === "here" ? (
              <Badge k="ok">on it</Badge>
            ) : off ? (
              <Badge>not reachable</Badge>
            ) : state === "online" ? (
              <Badge k="ok">online</Badge>
            ) : null}
            {def && <Badge>default</Badge>}
          </b>
          <span class="d">{desc}</span>
        </div>
        <span class="set-acts">
          {!off && state !== "connecting" && (
            <Btn k="g" on={() => setShown(!shown)}>
              {shown ? "Hide projects" : "Projects"}
            </Btn>
          )}
          {acts}
        </span>
      </section>
      <Fold open={shown}>
        <Inside server={name} />
      </Fold>
    </div>
  );
}

// Add takes a join string (smithy://pair/…) or a daemon's address; it asks for a code only when the
// daemon wants one.
function Add({ start, onAdded, close }: { start: string; onAdded: () => void; close: () => void }) {
  const [join, setJoin] = useState(start);
  const [code, setCode] = useState<string | null>(start ? "" : null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const go = async (e?: Event) => {
    e?.preventDefault();
    if (!join.trim() || code === "") return;
    setBusy(true);
    setErr("");
    try {
      const s = await joinServer(join.trim(), (code ?? "").trim());
      say("added " + s.name);
      onAdded();
      close();
    } catch (x) {
      if (needsCode(x)) setCode("");
      else setErr(why(x));
      setBusy(false);
    }
  };
  return (
    <Modal
      t="Add a server"
      close={close}
      foot={
        <>
          <Btn k="g" on={close}>
            Cancel
          </Btn>
          <Btn k="p" i="plus" load={busy} off={!join.trim() || code === ""} on={() => void go()}>
            Add server
          </Btn>
        </>
      }
    >
      <form class="set-form" onSubmit={go}>
        <Field t="Address or join string">
          <input
            class="inp"
            autofocus
            placeholder="https://forge.tail1a2b.ts.net"
            value={join}
            spellcheck={false}
            autoComplete="off"
            onInput={(e) => setJoin(e.currentTarget.value)}
          />
        </Field>
        {code !== null && (
          <Field
            t="Pairing code"
            hint="Run smithy pair on that server, or paste the whole join string smithy remote on prints."
          >
            <input
              class="inp"
              value={code}
              spellcheck={false}
              autoComplete="off"
              onInput={(e) => setCode(e.currentTarget.value)}
            />
          </Field>
        )}
        {err && (
          <p class="set-err" role="alert">
            {unreachable(join, err) || err}
          </p>
        )}
        {err && unreachable(join, err) && (
          <details>
            <summary>Details</summary>
            <code>{err}</code>
          </details>
        )}
        <button type="submit" hidden />
      </form>
    </Modal>
  );
}

function Local() {
  const invoke = desktopShell(window as never);
  const [on, setOn] = useState<boolean | null>(null);
  useEffect(() => {
    if (invoke)
      void loadSettings().then(
        (s) => setOn(localDaemonOn(s.settings.find((r) => r.key === "client.local_daemon"))),
        () => setOn(true),
      );
  }, []);
  if (!invoke) return null;
  const pick = (v: boolean) => {
    setOn(v);
    setSetting("client.local_daemon", v ? "on" : "off").catch((e) => (setOn(!v), say("error: " + why(e))));
  };
  const stop = () =>
    invoke("stop_daemon").then(
      () => say("local daemon stopped"),
      (e) => say("error: " + why(e)),
    );
  return (
    <Box t="This computer">
      <SRow id="set-local" t="Start smithy when the app opens" d="The daemon on this machine.">
        <Switch label="Start smithy when the app opens" on={on ?? true} set={pick} />
      </SRow>
      <Row
        t="Local daemon"
        d="Stops it now. Running sessions stop with it."
        right={
          <Btn i="stop" on={stop}>
            Stop
          </Btn>
        }
      />
    </Box>
  );
}

export default function Servers() {
  const [l, retry] = useServers();
  const [def, setDef] = useState<string | null>(null);
  const [error, setError] = useState("");
  const [lost, setLost] = useState("");
  const [peers, setPeers] = useState<Peer[]>([]);
  const [add, setAdd] = useState<string | null>(null);
  const [rename, setRename] = useState<{ from: string; to: string } | null>(null);
  const [q, setQ] = useState<Question | null>(null);
  const [trying, setTrying] = useState("");
  const load = () => {
    getJSON<{ default?: string; error?: string }>("/v1/servers").then(
      (x) => (setDef(x.default ?? ""), setError(x.error ?? ""), setLost("")),
      (e) => setLost(why(e)),
    );
    listPeers().then(
      (p) => setPeers(p.peers ?? []),
      () => setPeers([]),
    );
  };
  useEffect(load, []);
  useEffect(() => setTrying(""), [l]);
  const changed = () => (retry(), load());
  const act = (p: Promise<unknown>, ok: string) =>
    p.then(
      () => (say(ok), changed()),
      (e) => say("error: " + why(e)),
    );
  const cur = currentServer();
  const local = def === "";
  const others = sortServers(
    (l?.servers ?? []).filter((r) => !(r.id && r.id === l?.self?.id)),
    def ?? "",
  );
  const forget = (name: string) =>
    setQ({
      t: "Remove " + name + "?",
      d: "It is forgotten on this machine. Nothing on the server changes.",
      verb: "Remove",
      yes: () => act(removeServer(name), "removed " + name),
    });
  const menu = (r: ServerRow) => {
    const of: Parameters<typeof Menu>[0]["of"] = [
      ["edit", "Rename", () => setRename({ from: r.name, to: r.name })],
      ["trash", "Remove", () => forget(r.name), true],
    ];
    if (r.name !== def)
      of.unshift(["check", "Make it the default", () => act(makeDefault(r.name), r.name + " is the default")]);
    return <Menu label={"More for " + r.name} of={of} />;
  };
  const saveName = (e?: Event) => {
    e?.preventDefault();
    if (rename && rename.to.trim() && rename.to !== rename.from)
      void act(renameServer(rename.from, rename.to.trim()), `renamed ${rename.from} to ${rename.to.trim()}`);
    setRename(null);
  };
  return (
    <>
      <div class="set-servers" id="set-servers">
        <Card
          name=""
          title={l?.self?.host ? `This machine (${l.self.host.split(".")[0]})` : "This machine"}
          desc="The local daemon"
          state={cur ? "online" : "here"}
          def={local}
          acts={
            <>
              {cur && (
                <Btn i="play" on={() => pickServer("")}>
                  Go there
                </Btn>
              )}
              {def !== null && !local && (
                <Btn k="g" on={() => act(makeDefault("local"), "this machine is the default")}>
                  Make default
                </Btn>
              )}
            </>
          }
        />
        {others.map((r) => (
          <Card
            key={r.name}
            name={r.name}
            title={r.name}
            desc={
              trying === r.name
                ? connectingLabel(transportOf(r.url))
                : r.url + (r.online ? ", " + statusLine(r).replace(" · ", ", ") : "") + (r.error ? ", " + r.error : "")
            }
            state={trying === r.name ? "connecting" : r.name === cur ? "here" : r.online ? "online" : "offline"}
            def={r.name === def}
            acts={
              <>
                {r.name !== cur && r.online && (
                  <Btn i="play" on={() => pickServer(r.name)}>
                    Go there
                  </Btn>
                )}
                {!r.online && (
                  <Btn i="turn" on={() => (setTrying(r.name), retry())}>
                    Try now
                  </Btn>
                )}
                {menu(r)}
              </>
            }
          />
        ))}
      </div>
      {lost && <Failed what="the other servers" err={lost} again={changed} />}
      {error && (
        <p class="set-err" role="alert">
          {error}
        </p>
      )}
      <section class="box" id="set-add-server">
        <h2>
          Add a server
          <span class="sp" />
          <Btn s i="plus" on={() => setAdd("")}>
            Add by address
          </Btn>
        </h2>
        <div>
          {peers.map((p) => (
            <Row
              key={p.url}
              lead={
                <span class="ic">
                  <I n="globe" />
                </span>
              }
              t={p.host}
              d={`On your tailnet: ${p.url}, smithy ${p.version}`}
              right={
                <Btn
                  i="plus"
                  on={() =>
                    joinServer(p.url, "").then(
                      (s) => (say("added " + s.name), changed()),
                      (e) => (needsCode(e) ? setAdd(p.url) : say("error: " + why(e))),
                    )
                  }
                >
                  Add
                </Btn>
              }
            />
          ))}
          {!peers.length && (
            <p class="set-none">
              Add one with its address or the join string it prints. Machines on your tailnet that run smithy show here.
            </p>
          )}
        </div>
      </section>
      <p class="set-foot">
        The default is where a bare <code>smithy</code> opens. Going to another server changes only this tab.
      </p>
      <Local />
      {add !== null && <Add start={add} onAdded={changed} close={() => setAdd(null)} />}
      {rename && (
        <Modal
          t={"Rename " + rename.from}
          close={() => setRename(null)}
          foot={
            <>
              <Btn k="g" on={() => setRename(null)}>
                Cancel
              </Btn>
              <Btn k="p" on={() => saveName()}>
                Save
              </Btn>
            </>
          }
        >
          <form class="set-form" onSubmit={saveName}>
            <Field t="Name">
              <input
                class="inp"
                autofocus
                value={rename.to}
                spellcheck={false}
                onInput={(e) => setRename({ ...rename, to: e.currentTarget.value })}
              />
            </Field>
          </form>
        </Modal>
      )}
      <Ask q={q} close={() => setQ(null)} />
    </>
  );
}
