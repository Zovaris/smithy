// Settings > Servers and Settings > Devices, the TUI's /servers: the servers this device talks to
// (switch, add by join string, URL or Tailscale peer, rename, make default, remove) and the devices
// paired with this machine's daemon (pair one with a join string and QR, revoke). Lazy: only
// Settings loads it.
import { Badge } from "@zovaris/sephiro/badge";
import { Button } from "@zovaris/sephiro/button";
import { CodeBlock } from "@zovaris/sephiro/code-block";
import { Input } from "@zovaris/sephiro/input";
import { Notice } from "@zovaris/sephiro/notice";
import { SegmentedControl } from "@zovaris/sephiro/segmented-control";
import "@zovaris/sephiro/css/badge.css";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/code-block.css";
import "@zovaris/sephiro/css/input.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/segmented-control.css";
import "./settings.css";
import { useEffect, useState } from "preact/hooks";
import { currentServer, pickServer } from "../lib/auth";
import { getJSON } from "../lib/client";
import { Toggle } from "@zovaris/sephiro/toggle";
import "@zovaris/sephiro/css/toggle.css";
import "../components/switch.css";
import { loadSettings, setSetting } from "../lib/actions";
import {
  type Device,
  desktopShell,
  localDaemonOn,
  joinServer,
  lastSeen,
  listDevices,
  listPeers,
  makeDefault,
  needsCode,
  type Pairing,
  pairDevice,
  type Peer,
  qrPath,
  removeServer,
  renameServer,
  revokeDevice,
  sortServers,
} from "../lib/servers";
import { type ServerRow, statusLine } from "../components/servers";
import { St } from "../components/ui";
import { unreachable } from "../lib/loaderr";

const msg = (e: unknown) => String((e as Error).message ?? e);
type Say = (m: string) => void;

type List = { servers: ServerRow[]; default: string; error?: string };

// The list and this device's settings, fetched before Settings > Servers mounts (primeServers, from
// the sidebar's server switch), so the page paints whole instead of filling in row by row.
let primed: { list?: List; local?: boolean } = {};
let priming: Promise<unknown> | null = null;
const fetchList = (): Promise<List> =>
  getJSON<{ servers: ServerRow[]; default?: string }>("/v1/servers").then(
    (x) => ({ servers: x.servers ?? [], default: x.default ?? "" }),
    (e) => ({ servers: [], default: "", error: msg(e) }),
  );
const fetchLocal = (): Promise<boolean> =>
  loadSettings().then(
    (s) => localDaemonOn(s.settings.find((r) => r.key === "client.local_daemon")),
    () => true,
  );
export function primeServers(): Promise<unknown> {
  priming ??= Promise.all([fetchList(), desktopShell(window as never) ? fetchLocal() : undefined]).then(
    ([list, local]) => (primed = { list, local }),
  );
  return priming;
}
// takePrimed hands the primed values to the first mount only; later mounts fetch afresh.
function takePrimed() {
  const p = primed;
  primed = {};
  priming = null;
  return p;
}

function useList(tick: number, first: List | undefined) {
  const [l, set] = useState<List | null>(first ?? null);
  useEffect(() => {
    if (tick === 0 && first) return;
    void fetchList().then(set);
  }, [tick]);
  return l;
}

function Row({ r, def, cur, onDone, say }: { r: ServerRow; def: string; cur: string; onDone: () => void; say: Say }) {
  const [name, setName] = useState<string | null>(null);
  const [sure, setSure] = useState(false);
  const act = (p: Promise<unknown>, ok: string) =>
    p.then(
      () => (say(ok), onDone()),
      (e) => say("error: " + msg(e)),
    );
  const rename = (e: Event) => {
    e.preventDefault();
    if (name && name !== r.name) act(renameServer(r.name, name), `renamed ${r.name} to ${name}`);
    setName(null);
  };
  return (
    <div class="kv srv-row" aria-label={`Server ${r.name}`}>
      <St s={r.online ? "ready" : "missing"} word={r.name === cur ? "on" : r.online ? "online" : "offline"} />
      {name === null ? (
        <span style="font-weight:500">{r.name}</span>
      ) : (
        <form class="srv-rename" onSubmit={rename}>
          <Input
            size="sm"
            aria-label={`New name for ${r.name}`}
            value={name}
            onInput={(e) => setName(e.currentTarget.value)}
            spellcheck={false}
            autoFocus
          />
          <Button size="sm" type="submit">
            Save
          </Button>
          <Button size="sm" variant="quiet" onClick={() => setName(null)}>
            Cancel
          </Button>
        </form>
      )}
      {r.name === def && <Badge variant="accent">default</Badge>}
      <span class="mono t3 srv-line" title={r.url}>
        {r.url} · {statusLine(r)}
      </span>
      <span class="sp" />
      {r.name !== cur && (
        <Button size="sm" disabled={!r.online} onClick={() => pickServer(r.name)}>
          Switch
        </Button>
      )}
      {r.name !== def && (
        <Button size="sm" variant="quiet" onClick={() => act(makeDefault(r.name), r.name + " is the default")}>
          Make default
        </Button>
      )}
      {name === null && (
        <Button size="sm" variant="quiet" onClick={() => setName(r.name)}>
          Rename
        </Button>
      )}
      {sure ? (
        <Button size="sm" variant="danger" onClick={() => act(removeServer(r.name), "removed " + r.name)}>
          Remove {r.name}?
        </Button>
      ) : (
        <Button size="sm" variant="quiet" onClick={() => setSure(true)}>
          Remove
        </Button>
      )}
    </div>
  );
}

// Add is one field: a join string (smithy://pair/…), or a daemon URL; it asks for a code only
// when the daemon wants one.
function Add({ onDone, say }: { onDone: () => void; say: Say }) {
  const [join, setJoin] = useState("");
  const [code, setCode] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [peers, setPeers] = useState<{ peers: Peer[]; error?: string } | null>(null);
  useEffect(() => void listPeers().then(setPeers, () => setPeers({ peers: [] })), []);
  const go = async (j: string, c: string) => {
    setBusy(true);
    setErr("");
    try {
      const s = await joinServer(j.trim(), c.trim());
      say("added " + s.name);
      setJoin("");
      setCode(null);
      onDone();
      listPeers().then(setPeers, () => {});
    } catch (e) {
      if (needsCode(e)) {
        setJoin(j);
        setCode("");
      } else setErr(msg(e));
    }
    setBusy(false);
  };
  return (
    <>
      <form class="inline" onSubmit={(e) => (e.preventDefault(), go(join, code ?? ""))}>
        <Input
          size="sm"
          class="srv-join"
          aria-label="Join string or URL"
          placeholder="smithy://pair/… or https://host.ts.net"
          value={join}
          onInput={(e) => setJoin(e.currentTarget.value)}
          spellcheck={false}
          autoComplete="off"
        />
        {code !== null && (
          <Input
            size="sm"
            aria-label="Pairing code"
            placeholder="pairing code"
            value={code}
            onInput={(e) => setCode(e.currentTarget.value)}
            spellcheck={false}
            autoComplete="off"
            autoFocus
          />
        )}
        <Button
          size="sm"
          variant="primary"
          type="submit"
          loading={busy}
          labels={{ loading: "Adding" }}
          disabled={!join.trim() || code === ""}
        >
          Add server
        </Button>
      </form>
      {code !== null && (
        <p class="hint srv-hint">
          That server needs a pairing code: run <code>smithy pair</code> on it, or paste the whole join string{" "}
          <code>smithy remote on</code> prints.
        </p>
      )}
      {err && (
        <div class="srv-hint">
          <Notice variant="danger">
            {unreachable(join, err) || err}
            {!!unreachable(join, err) && (
              <details>
                <summary>Details</summary>
                <code>{err}</code>
              </details>
            )}
          </Notice>
        </div>
      )}
      {!!peers?.peers.length && (
        <div class="srv-peers">
          <span class="t3 small">On your tailnet</span>
          {peers.peers.map((p) => (
            <div class="kv">
              <St s="idle" word="tailscale" />
              <span style="font-weight:500">{p.host}</span>
              <span class="mono t3 srv-line">
                {p.url} · smithy {p.version}
              </span>
              <span class="sp" />
              <Button size="sm" disabled={busy} onClick={() => go(p.url, "")}>
                Add
              </Button>
            </div>
          ))}
        </div>
      )}
    </>
  );
}

// LocalDaemon is the desktop app's say over this machine's daemon: start it when the app opens
// (client.local_daemon) and stop it now. A browser tab never shows it.
function LocalDaemon({ say, first }: { say: Say; first: boolean | undefined }) {
  const invoke = desktopShell(window as never);
  const [on, setOn] = useState<boolean | null>(first ?? null);
  useEffect(() => {
    if (invoke && first === undefined) void fetchLocal().then(setOn);
  }, []);
  if (!invoke) return null;
  const pick = (v: boolean) =>
    setSetting("client.local_daemon", v ? "on" : "off").then(
      () => (setOn(v), say("client.local_daemon " + (v ? "on" : "off"))),
      (e) => say("error: " + msg(e)),
    );
  const stop = () =>
    invoke("stop_daemon").then(
      () => say("local daemon stopped"),
      (e) => say("error: " + msg(e)),
    );
  return (
    <div class="kv srv-row">
      <Toggle
        label="Start smithy on this machine when the app opens"
        checked={on ?? true}
        disabled={on === null}
        onCheckedChange={pick}
      />
      <span class="sp" />
      <Button size="sm" variant="quiet" onClick={stop}>
        Stop local daemon
      </Button>
    </div>
  );
}

export function ServersSection({ onSaved }: { onSaved: Say }) {
  const [tick, setTick] = useState(0);
  const [first] = useState(takePrimed);
  const l = useList(tick, first.list);
  const cur = currentServer();
  const done = () => setTick((n) => n + 1);
  const local = l?.default === "";
  return (
    <div class="srv-page" id="set-servers">
      <h4 class="srv-h4">Servers this device talks to</h4>
      <div class="srv-rows">
        <div class="kv srv-row">
          <St s={cur ? "idle" : "ready"} word={cur ? "" : "on"} />
          <span style="font-weight:500">This machine</span>
          {local && <Badge variant="accent">default</Badge>}
          <span class="mono t3 srv-line">local daemon</span>
          <span class="sp" />
          {cur && (
            <Button size="sm" onClick={() => pickServer("")}>
              Switch
            </Button>
          )}
          {l && !local && (
            <Button
              size="sm"
              variant="quiet"
              onClick={() =>
                makeDefault("local").then(
                  () => (onSaved("this machine is the default"), done()),
                  (e) => onSaved("error: " + msg(e)),
                )
              }
            >
              Make default
            </Button>
          )}
        </div>
        {!cur && <LocalDaemon say={onSaved} first={first.local} />}
        {l?.error && (
          <div class="srv-hint">
            <Notice variant="danger">{l.error}</Notice>
          </div>
        )}
        {l &&
          sortServers(l.servers, l.default).map((r) => (
            <Row key={r.name} r={r} def={l.default} cur={cur} onDone={done} say={onSaved} />
          ))}
      </div>
      <p class="hint srv-foot">
        The default is where a bare <code>smithy</code> opens. Switching changes only this tab.
      </p>
      <h4 class="srv-h4">Add a server</h4>
      <div class="srv-add">
        <Add onDone={done} say={onSaved} />
      </div>
    </div>
  );
}

function Pair({ onDone }: { onDone: () => void }) {
  const [scope, setScope] = useState<"rw" | "ro">("rw");
  const [p, setP] = useState<Pairing | null>(null);
  const [err, setErr] = useState("");
  const make = () =>
    pairDevice(scope).then(
      (x) => (setP(x), setErr(""), onDone()),
      (e) => setErr(msg(e)),
    );
  const n = p?.qr?.length ?? 0;
  return (
    <div class="srv-pair">
      <div class="inline">
        <SegmentedControl
          ariaLabel="Access"
          value={scope}
          onValueChange={(v) => setScope(v as "rw" | "ro")}
          options={[
            { value: "rw", label: "Full access" },
            { value: "ro", label: "Read only" },
          ]}
        />
        <Button size="sm" variant="primary" onClick={make}>
          {p ? "New pairing code" : "Pair a device"}
        </Button>
        {p && <span class="t3 small">one use, until {new Date(p.expires).toLocaleTimeString()}</span>}
      </div>
      {err && (
        <div class="srv-hint">
          <Notice variant="danger">{err}</Notice>
        </div>
      )}
      {p && (
        <div class="srv-code">
          {n > 0 && (
            <svg
              class="srv-qr"
              viewBox={`-4 -4 ${n + 8} ${n + 8}`}
              role="img"
              aria-label="QR code of the join string"
              shape-rendering="crispEdges"
            >
              <rect x="-4" y="-4" width={n + 8} height={n + 8} fill="#fff" />
              <path d={qrPath(p.qr!)} fill="#000" />
            </svg>
          )}
          <div class="srv-code-text">
            {p.join ? (
              <>
                <span class="t3 small">On the other machine, run or paste in Add server:</span>
                <CodeBlock code={"smithy join " + p.join} wrap />
              </>
            ) : (
              <span class="t3 small">
                This daemon is not reachable from other machines yet: run <code>smithy remote on</code>. Then pair with
                this code:
              </span>
            )}
            <span class="mono srv-big">{p.code}</span>
          </div>
        </div>
      )}
    </div>
  );
}

export function DevicesSection({ onSaved }: { onSaved: Say }) {
  const [tick, setTick] = useState(0);
  const [ds, setDs] = useState<Device[] | null>(null);
  const [err, setErr] = useState("");
  const [sure, setSure] = useState("");
  const cur = currentServer();
  useEffect(
    () =>
      void listDevices().then(
        (x) => (setDs(x), setErr("")),
        (e) => setErr(msg(e)),
      ),
    [tick],
  );
  if (cur)
    return (
      <div class="card">
        <p class="hint srv-hint">
          Devices are managed on the machine that holds them: switch back to this machine, or run{" "}
          <code>smithy pair list</code> on {cur}.
        </p>
      </div>
    );
  const revoke = (d: Device) =>
    revokeDevice(d.id).then(
      () => (onSaved("revoked " + d.name), setTick((n) => n + 1)),
      (e) => onSaved("error: " + msg(e)),
    );
  return (
    <div class="card" id="set-devices">
      {err && (
        <div class="srv-hint">
          <Notice variant="danger">{err}</Notice>
        </div>
      )}
      {ds?.map((d) => (
        <div class="kv srv-row" aria-label={`Device ${d.name}`}>
          <St s={d.last_seen ? "ready" : "idle"} word={d.scope === "ro" ? "read only" : "full"} />
          <span style="font-weight:500">{d.name}</span>
          <span class="mono t3 srv-line">
            seen {lastSeen(d.last_seen)}
            {d.last_addr ? " from " + d.last_addr : ""} · paired {new Date(d.created).toLocaleDateString()}
          </span>
          <span class="sp" />
          {sure === d.id ? (
            <Button size="sm" variant="danger" onClick={() => revoke(d)}>
              Revoke {d.name}?
            </Button>
          ) : (
            <Button size="sm" variant="quiet" onClick={() => setSure(d.id)}>
              Revoke
            </Button>
          )}
        </div>
      ))}
      {ds && !ds.length && (
        <div class="dev-empty">
          <p class="dev-lead">No devices are paired yet.</p>
          <p class="t3">
            Pair your phone or another computer to watch and steer your sessions from it: scan a QR code or paste a
            link, and it stays signed in until you revoke it.
          </p>
          <p class="t3">
            <b>Full access</b> can start, stop and answer sessions. <b>Read only</b> can watch but never change
            anything.
          </p>
        </div>
      )}
      <Pair onDone={() => setTick((n) => n + 1)} />
    </div>
  );
}
