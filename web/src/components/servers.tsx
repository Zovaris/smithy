// The server switcher: this machine plus every saved server (smithy servers) as sidebar groups,
// each with a status dot and how it is reached (SSH, tailnet, cloudflare), opening to its
// projects. Picking one points this tab's API at it through the daemon's /v1/servers proxy; the
// choice lasts for the tab. A server still being reached spins, an offline one is muted with a
// retry, and neither holds up the others. ServersHome is the same list on the home page.
import { useEffect, useState } from "preact/hooks";
import { currentServer, pickServer } from "../lib/auth";
import { getJSON } from "../lib/client";
import { watch } from "../lib/live";
import { Icon } from "@zovaris/sephiro/icon";
import { agentName, ago, type Status } from "../lib/store";
import { connectingLabel, transportOf } from "../lib/servers";
import type { ProjectList } from "../lib/projects";
import { St } from "./ui";
import "./servers.css";

export type ServerRow = {
  name: string;
  url: string;
  online: boolean;
  version?: string;
  agents: string[];
  sessions: { id: string; title: string; status: Status; agent: string; updated?: string }[];
  error?: string;
};

export function statusLine(s: ServerRow): string {
  if (!s.online) return "offline";
  const agents = s.agents.length ? s.agents.map(agentName).join(", ") : "no ready agent";
  return `${s.version ?? ""} · ${agents}`;
}

// useServers is the saved servers, null until the daemon first answered; retry asks again.
export function useServers(): [ServerRow[] | null, () => void] {
  const [rows, set] = useState<ServerRow[] | null>(null);
  const [tick, setTick] = useState(0);
  useEffect(() => {
    let on = true;
    const load = () =>
      getJSON<{ servers: ServerRow[] }>("/v1/servers")
        .then((x) => on && set(x.servers ?? []))
        .catch(() => on && set((r) => r ?? []));
    load();
    const off = watch("servers", load);
    return () => ((on = false), off());
  }, [tick]);
  return [rows, () => setTick((n) => n + 1)];
}

// projectsOf is a server's projects: this machine's own when the tab is on it, a saved server's
// through the proxy. null while loading, [] when it cannot say.
function useProjects(name: string, on: boolean) {
  const [list, set] = useState<ProjectList["projects"] | null>(null);
  useEffect(() => {
    if (!on) return;
    const path = name ? `/v1/servers/${encodeURIComponent(name)}/v1/projects` : "/v1/projects";
    getJSON<ProjectList>(path).then((l) => set(l.projects ?? []), () => set([]));
  }, [name, on]);
  return list;
}

function open(server: string, dir?: string) {
  try {
    if (dir) localStorage.setItem("smithy.dir", dir);
  } catch {
    /* no storage: the project is picked again */
  }
  pickServer(server, "#/new");
}

function Projects({ name, here }: { name: string; here: boolean }) {
  const ps = useProjects(name, true);
  if (!here && name === "") return <span class="srv-note">Switch to this machine to see its projects</span>;
  if (ps === null) return <span class="srv-note"><span class="st run" />Reading projects…</span>;
  if (!ps.length) return <span class="srv-note">No projects yet</span>;
  return (
    <>
      {ps.map((p) => (
        <button class="sess srv-proj" onClick={() => open(name, p.dir)} title={p.dir}>
          <span class="t"><Icon name="folder" size={14} />{p.name}</span>
        </button>
      ))}
    </>
  );
}

// Group is one server: a header that switches to it, a toggle that shows its projects.
function Group({ name, url, online, here, loading, onRetry }: { name: string; url: string; online: boolean; here: boolean; loading: boolean; onRetry: () => void }) {
  const [openList, setOpen] = useState(here);
  const via = name ? transportOf(url) : "";
  const label = name || "This machine";
  const st = loading ? "working" : online ? "ready" : "missing";
  return (
    <div class={"grp srv-grp" + (online || loading ? "" : " off")} aria-label={`Server ${label}`}>
      <div class="srv-head">
        <button class="srv-tog" aria-expanded={openList} aria-label={(openList ? "Hide" : "Show") + ` projects on ${label}`} onClick={() => setOpen(!openList)} disabled={!online || loading}>
          <Icon name="down" size={14} />
        </button>
        <button class="srv-name" onClick={() => !here && open(name)} disabled={here || !online || loading} aria-current={here ? "true" : undefined} title={url || "this machine's daemon"}>
          <St s={st} word="" />
          <span class="t">{label}</span>
          {via && <span class="srv-via">{via}</span>}
        </button>
      </div>
      {loading && <span class="srv-note"><span class="st run" />{connectingLabel(via)}</span>}
      {!loading && !online && (
        <span class="srv-note">
          offline<button class="srv-retry" onClick={onRetry}>Retry</button>
        </span>
      )}
      {openList && online && !loading && <Projects name={name} here={here} />}
    </div>
  );
}

// Servers is the sidebar's server groups. With no saved server it shows nothing, as before.
export function Servers({ rows }: { rows: [ServerRow[] | null, () => void] }) {
  const [list, retry] = rows;
  return <Groups list={list} retry={retry} />;
}

// Groups is this machine then each saved server; a retried one spins until the daemon answers.
function Groups({ list, retry }: { list: ServerRow[] | null; retry: () => void }) {
  const cur = currentServer();
  const [busy, setBusy] = useState("");
  useEffect(() => setBusy(""), [list]);
  if (list !== null && !list.length) return null;
  return (
    <div class="srv-list" aria-label="Servers">
      <h5 class="srv-h">Servers</h5>
      <Group name="" url="" online here={cur === ""} loading={false} onRetry={retry} />
      {list === null ? (
        <span class="srv-note"><span class="st run" />{connectingLabel("")}</span>
      ) : (
        list.map((r) => <Group name={r.name} url={r.url} online={r.online} here={r.name === cur} loading={busy === r.name} onRetry={() => (setBusy(r.name), retry())} />)
      )}
    </div>
  );
}

// ServersHome is the home page's view over every server: each one's projects and the newest
// sessions across all of them. It shows only when servers are saved.
export function ServersHome() {
  const [list, retry] = useServers();
  if (!list?.length) return null;
  const recent = list
    .filter((r) => r.online)
    .flatMap((r) => r.sessions.map((s) => ({ ...s, server: r.name })))
    .sort((a, b) => (b.updated ?? "").localeCompare(a.updated ?? ""))
    .slice(0, 8);
  return (
    <div class="srv-home">
      <h3 class="srv-home-h">Servers</h3>
      <div class="card srv-cards">
        <Groups list={list} retry={retry} />
      </div>
      {!!recent.length && (
        <>
          <h3 class="srv-home-h">Recent on every server</h3>
          <div class="card">
            {recent.map((s) => (
              <button class="sess" onClick={() => pickServer(s.server, `#/s/${encodeURIComponent(s.id)}`)}>
                <span class="t">{s.title || s.id}</span>
                <span class="s"><St s={s.status} /><span>{s.server} · {agentName(s.agent)}{s.updated ? " · " + ago(s.updated) : ""}</span></span>
              </button>
            ))}
          </div>
        </>
      )}
    </div>
  );
}
