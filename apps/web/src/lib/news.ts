// The notices of the daemon (GET /v1/notices), one shared list: the bar's inbox draws it, and what is
// new shows as a notice on screen, with its sound, unless it is about the session you are looking at.
import { useEffect, useState } from "preact/hooks";
import type { Icon } from "../kit/ui";
import { currentServer, pickServer } from "./auth";
import { getJSON, postJSON } from "./client";
import { fresh, link, type Notice, type NoticeList, target, watching } from "./inbox";
import { live, watch } from "./live";
import { fails, tell } from "./notify";

let list: Notice[] = [];
let seen = -1;
const subs = new Set<(l: Notice[]) => void>();

export const newsIcon = (kind: string): Icon =>
  /fail|red|error|limit/.test(kind)
    ? "warn"
    : /merge/.test(kind)
      ? "merge"
      : /decision|ask/.test(kind)
        ? "chat"
        : "check";
const bad = (kind: string) => /fail|red|error|limit/.test(kind);

// A click on the desktop app's notification names the notice it was about.
addEventListener("smithy:notice", (e) => {
  const open = () => {
    const n = list.find((n) => n.id === (e as CustomEvent<number>).detail);
    if (n) openNews(n);
    return !!n;
  };
  if (!open()) void loadNews().then(open);
});

/** openNews goes where a notice points and marks it read. */
export function openNews(n: Notice): void {
  void readNews([n.id]);
  const t = target(n, (s) => !!live().store.sessions[s]);
  if (!t) {
    if (link(n)) window.open(link(n), "_blank", "noopener");
    return;
  }
  if (t.server && t.server !== currentServer()) pickServer(t.server, t.hash);
  else location.hash = t.hash;
}

/** readNews marks notices read; none given is all of them. */
export const readNews = (ids: number[]) =>
  postJSON("/v1/notices/read", { ids }).then(loadNews, fails("Could not mark as read"));

export async function loadNews(): Promise<void> {
  const l = await getJSON<NoticeList>("/v1/notices").catch(() => null);
  if (!l) return;
  const ns = l.notices ?? [];
  const here = document.visibilityState === "visible" && document.hasFocus();
  const news = fresh(ns, seen);
  const quiet = news.filter((n) => watching(n, location.hash, here));
  for (const n of news) {
    if (quiet.includes(n)) continue;
    const s = n.session ? live().store.sessions[n.session] : undefined;
    tell({
      k: bad(n.kind) ? "fail" : "news",
      t: n.title,
      d: n.text?.split("\n")[0],
      bot: s?.bot,
      agent: s?.agent,
      tile: s?.bot || s?.id,
      icon: newsIcon(n.kind),
      act: ["Open", () => openNews(n)],
      ms: 7000,
    });
    dispatchEvent(new CustomEvent("smithy:news", { detail: n }));
  }
  seen = Math.max(seen, ns[0]?.id ?? 0);
  list = ns;
  subs.forEach((f) => f(ns));
  if (quiet.length) void postJSON("/v1/notices/read", { ids: quiet.map((n) => n.id) }).then(loadNews, () => {});
}

/** seeNews marks read what came for the session you now look at, while you were elsewhere. */
function seeNews(): void {
  const here = document.visibilityState === "visible" && document.hasFocus();
  const ids = list.filter((n) => !n.read && watching(n, location.hash, here)).map((n) => n.id);
  if (ids.length) void postJSON("/v1/notices/read", { ids }).then(loadNews, () => {});
}
if (typeof window !== "undefined") for (const e of ["hashchange", "focus"]) addEventListener(e, seeNews);

export function useNews(): Notice[] {
  const [l, set] = useState(list);
  useEffect(() => {
    subs.add(set);
    if (subs.size === 1) void loadNews();
    else set(list);
    const off = watch("notices", () => void loadNews());
    return () => (subs.delete(set), off());
  }, []);
  return l;
}
