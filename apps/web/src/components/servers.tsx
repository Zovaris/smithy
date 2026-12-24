// The saved servers (smithy servers) and this daemon, for the bar and Settings > Servers.
import { useEffect, useState } from "preact/hooks";
import { getJSON } from "../lib/client";
import { watch } from "../lib/live";
import { agentName, type Status } from "../lib/store";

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
