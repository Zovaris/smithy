import "./plain.css";
// The header bell: Sephiro's NotificationInbox over GET /v1/notices, loaded after first paint.
// It reloads when the daemon pushes on the "notices" topic and toasts what is new.
import { useEffect, useState } from "preact/hooks";
import { NotificationInbox } from "@zovaris/sephiro/notification-inbox";
import "@zovaris/sephiro/css/notification-inbox.css";
import "./inbox.css";
import { currentServer, pickServer } from "../lib/auth";
import { getJSON, postJSON } from "../lib/client";
import { fresh, link, rows, target, watching, type Notice, type NoticeList } from "../lib/inbox";
import { live, watch } from "../lib/live";
import { fails, notify } from "../lib/notify";

// seen is the newest notice id already shown, shared by the bell in the phone header and the
// one in the desktop bar so a notice toasts once; -1 until the first load.
let seen = -1;

export default function Inbox() {
  const [list, setList] = useState<Notice[]>([]);
  const [open, setOpen] = useState(false);
  const load = () =>
    getJSON<NoticeList>("/v1/notices")
      .then((l) => {
        const ns = l.notices ?? [];
        const here = document.visibilityState === "visible" && document.hasFocus();
        const news = fresh(ns, seen);
        const quiet = news.filter((n) => watching(n, location.hash, here));
        news
          .filter((n) => !quiet.includes(n))
          .forEach((n) => void notify(n.text ? n.title + ": " + n.text.split("\n")[0] : n.title));
        if (quiet.length) void postJSON("/v1/notices/read", { ids: quiet.map((n) => n.id) }).then(load, () => {});
        seen = Math.max(seen, ns[0]?.id ?? 0);
        setList(ns);
      })
      .catch(() => {});
  useEffect(() => {
    load();
    return watch("notices", load);
  }, []);
  const read = (ids: number[]) => postJSON("/v1/notices/read", { ids }).then(load, fails("Could not mark as read"));
  const select = (id: string) => {
    const n = list.find((x) => String(x.id) === id);
    if (!n) return;
    setOpen(false);
    void read([n.id]);
    const t = target(n, (s) => !!live().store.sessions[s]);
    if (!t) {
      if (link(n)) window.open(link(n), "_blank", "noopener");
      return;
    }
    if (t.server && t.server !== currentServer()) pickServer(t.server, t.hash);
    else location.hash = t.hash;
  };
  return (
    <NotificationInbox
      notifications={rows(list)}
      title="Inbox"
      triggerLabel={`Inbox, ${list.filter((n) => !n.read).length} unread`}
      emptyLabel="Nothing yet. Decisions, finished or failed sessions and red CI land here."
      open={open}
      onOpenChange={setOpen}
      onSelect={select}
      onMarkAllRead={() => void read([])}
      className="inbox"
    />
  );
}
