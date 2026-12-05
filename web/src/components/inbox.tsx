// The header bell: Sephiro's NotificationInbox over GET /v1/notices, loaded after first paint.
// It reloads when the daemon pushes on the "notices" topic and toasts what is new.
import { useEffect, useRef, useState } from "preact/hooks";
import { NotificationInbox } from "@zovaris/sephiro/notification-inbox";
import "@zovaris/sephiro/css/notification-inbox.css";
import "./inbox.css";
import { currentServer, pickServer } from "../lib/auth";
import { getJSON, postJSON } from "../lib/client";
import { fresh, rows, target, type Notice, type NoticeList } from "../lib/inbox";
import { live, watch } from "../lib/live";
import { notify } from "../lib/notify";

export default function Inbox() {
  const [list, setList] = useState<Notice[]>([]);
  const [open, setOpen] = useState(false);
  const seen = useRef(-1);
  const load = () =>
    getJSON<NoticeList>("/v1/notices")
      .then((l) => {
        const ns = l.notices ?? [];
        fresh(ns, seen.current).forEach((n) => void notify(n.title));
        seen.current = Math.max(seen.current, ns[0]?.id ?? 0);
        setList(ns);
      })
      .catch(() => {});
  useEffect(() => {
    load();
    return watch("notices", load);
  }, []);
  const read = (ids: number[]) => postJSON("/v1/notices/read", { ids }).then(load, () => {});
  const select = (id: string) => {
    const n = list.find((x) => String(x.id) === id);
    if (!n) return;
    setOpen(false);
    void read([n.id]);
    const t = target(n, (s) => !!live().store.sessions[s]);
    if (!t) return;
    if (t.server && t.server !== currentServer()) pickServer(t.server, t.hash);
    else location.hash = t.hash;
  };
  return (
    <NotificationInbox notifications={rows(list)} title="Inbox" triggerLabel={`Inbox, ${list.filter((n) => !n.read).length} unread`}
      emptyLabel="Nothing yet. Decisions, finished or failed sessions and red CI land here." open={open} onOpenChange={setOpen}
      onSelect={select} onMarkAllRead={() => void read([])} className="inbox" />
  );
}
