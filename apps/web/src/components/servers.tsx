// The servers tree: this machine (named by its host) and every saved server (smithy servers),
// each with a status dot and how it is reached (SSH, tailnet, cloudflare), opening to its
// projects and each project's sessions. Opening a server lists without switching; picking a
// project or a session points this tab's API at that server through the daemon's /v1/servers
// proxy. A saved server that is this daemon shows once. A server still being reached spins, an
// offline one is muted with a retry, and neither holds up the others.
import { useEffect, useState } from "preact/hooks";
import { authHeaders, currentServer, getTarget, pickServer } from "../lib/auth";
import { getJSON } from "../lib/client";
import { watch } from "../lib/live";
import { transport } from "../lib/transport";
import { Icon } from "@zovaris/sephiro/icon";
import { agentName, type Sess, type Status } from "../lib/store";
import { connectingLabel, transportOf } from "../lib/servers";
import type { ProjectList } from "../lib/projects";
import { St } from "./ui";
import "./servers.css";

export type ServerRow = {
  name: string;
  id?: string;
  url: string;
  online: boolean;
  version?: string;
  agents: string[];
  sessions: { id: string; title: string; status: Status; agent: string }[];
  error?: string;
};
type List = { servers: ServerRow[]; self?: { id?: string; host?: string } };

export function statusLine(s: ServerRow): string {
  if (!s.online) return "offline";
  const agents = s.agents.length ? s.agents.map(agentName).join(", ") : "no ready agent";
  return `${s.version ?? ""} · ${agents}`;
}

// useServers is the saved servers and this daemon, null until it first answered; retry asks again.
export function useServers(): [List | null, () => void] {
  const [l, set] = useState<List | null>(null);
  const [tick, setTick] = useState(0);
  useEffect(() => {
    let on = true;
    const load = () =>
      getJSON<List>("/v1/servers")
        .then((x) => on && set({ servers: x.servers ?? [], self: x.self }))
        .catch(() => on && set((r) => r ?? { servers: [] }));
    load();
    const off = watch("servers", load);
    return () => ((on = false), off());
  }, [tick]);
  return [l, () => setTick((n) => n + 1)];
}

// read is a GET on a server: this machine's daemon straight (not through the tab's picked
// server), a saved one through the /v1/servers proxy.
async function read<T>(server: string, path: string): Promise<T> {
  if (server) return getJSON<T>(`/v1/servers/${encodeURIComponent(server)}${path}`);
  const t = getTarget();
  const r = await transport().fetch(t.base + path, { headers: authHeaders(t.token) });
  if (!r.ok) throw new Error(`HTTP ${r.status}`);
  return r.json() as Promise<T>;
}

type Tree = { projects: ProjectList["projects"]; sessions: Sess[] };

function useTree(server: string, on: boolean): Tree | null | "error" {
  const [t, set] = useState<Tree | null | "error">(null);
  useEffect(() => {
    if (!on) return;
    Promise.all([
      read<ProjectList>(server, "/v1/projects"),
      read<{ sessions: Sess[] }>(server, "/v1/sessions?limit=50"),
    ]).then(
      ([p, s]) => set({ projects: p.projects ?? [], sessions: (s.sessions ?? []).filter((x) => !x.archived) }),
      () => set("error"),
    );
  }, [server, on]);
  return t;
}

function go(server: string, hash: string, dir?: string) {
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

function Projects({ server }: { server: string }) {
  const t = useTree(server, true);
  if (t === null)
    return (
      <span class="srv-note">
        <span class="st run" />
        Reading projects…
      </span>
    );
  if (t === "error") return <span class="srv-note">Could not read its projects</span>;
  if (!t.projects.length) return <span class="srv-note">No projects yet</span>;
  const cur = location.hash.startsWith("#/s/") ? decodeURIComponent(location.hash.slice(4)) : "";
  return (
    <>
      {t.projects.map((p) => (
        <div class="srv-proj">
          <button class="srv-row" onClick={() => go(server, "#/new", p.dir)} title={p.dir}>
            <Icon name="folder" size={14} />
            <span class="t">{p.name}</span>
          </button>
          {t.sessions
            .filter((s) => s.dir === p.dir)
            .slice(0, 8)
            .map((s) => (
              <button
                class="srv-row srv-sess"
                onClick={() => go(server, `#/s/${encodeURIComponent(s.id)}`)}
                aria-current={server === currentServer() && s.id === cur ? "page" : undefined}
                title={s.title || s.id}
              >
                <St s={s.status} word="" />
                <span class="t">{s.title || s.id}</span>
              </button>
            ))}
        </div>
      ))}
    </>
  );
}

function Group({
  name,
  label,
  url,
  online,
  here,
  loading,
  onRetry,
}: {
  name: string;
  label: string;
  url: string;
  online: boolean;
  here: boolean;
  loading: boolean;
  onRetry: () => void;
}) {
  const [open, setOpen] = useState(here);
  const via = name ? transportOf(url) : "";
  const st = loading ? "working" : online ? "ready" : "missing";
  return (
    <div class={"srv-grp" + (online || loading ? "" : " off")} aria-label={`Server ${label}`}>
      <button
        class="srv-name"
        aria-expanded={open}
        aria-current={here ? "true" : undefined}
        onClick={() => setOpen(!open)}
        disabled={!online || loading}
        title={url || label}
      >
        <Icon name="down" size={14} />
        <St s={st} word="" />
        <span class="t">{label}</span>
        {via && <span class="srv-via">{via}</span>}
      </button>
      {loading && (
        <span class="srv-note">
          <span class="st run" />
          {connectingLabel(via)}
        </span>
      )}
      {!loading && !online && (
        <span class="srv-note">
          offline
          <button class="srv-retry" onClick={onRetry}>
            Retry
          </button>
        </span>
      )}
      {open && online && !loading && <Projects server={name} />}
    </div>
  );
}

// Servers is the sidebar tree. With no saved server it shows nothing and the session list stays
// as it was; with one, the tree replaces that list.
export function Servers({ rows }: { rows: [List | null, () => void] }) {
  const [l, retry] = rows;
  const cur = currentServer();
  const [busy, setBusy] = useState("");
  useEffect(() => setBusy(""), [l]);
  const others = (l?.servers ?? []).filter((r) => !(r.id && r.id === l?.self?.id));
  if (l !== null && !others.length) return null;
  return (
    <div class="srv-list" aria-label="Servers">
      <h5 class="srv-h">Servers</h5>
      <Group
        name=""
        label={l?.self?.host?.split(".")[0] || "This machine"}
        url=""
        online
        here={cur === ""}
        loading={false}
        onRetry={retry}
      />
      {l === null ? (
        <span class="srv-note">
          <span class="st run" />
          {connectingLabel("")}
        </span>
      ) : (
        others.map((r) => (
          <Group
            name={r.name}
            label={r.name}
            url={r.url}
            online={r.online}
            here={r.name === cur}
            loading={busy === r.name}
            onRetry={() => (setBusy(r.name), retry())}
          />
        ))
      )}
    </div>
  );
}
