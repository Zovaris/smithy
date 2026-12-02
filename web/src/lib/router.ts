import { navigate, useHashLocation } from "wouter-preact/use-hash-location";

// A view is what the center column shows: a session's conversation, the new-session page, or one
// of the overview pages (agents, board, decisions, setup, bench, automations, memory).
// Automations holds two tabs, Workflows and Cron, each with its own address.
export type Page = "agents" | "board" | "decisions" | "setup" | "bench" | "automations" | "memory";
export type Tab = "workflows" | "cron";
export type View = { name: "session"; id: string } | { name: "new" } | { name: Page; tab?: Tab };

export const AUTOMATIONS_PATH = "/automations";
const tabOf = (s?: string): Tab => (s === "cron" ? s : "workflows");

export const PAGES: { id: Page; label: string; key: string }[] = [
  { id: "decisions", label: "Decisions", key: "2" },
  { id: "agents", label: "Agents", key: "3" },
  { id: "board", label: "Board", key: "4" },
  { id: "bench", label: "Bench", key: "5" },
  { id: "setup", label: "Settings", key: "6" },
  { id: "automations", label: "Automations", key: "7" },
  { id: "memory", label: "Memory", key: "8" },
];

// Old links (#/sessions?s=<id>) keep working.
export function route(hash: string): View {
  const h = hash.replace(/^#?\/?/, "");
  const [head, ...rest] = h.split("/");
  const name = head.split("?")[0];
  if (name === "s" && rest[0]) return { name: "session", id: decodeURIComponent(rest.join("/")) };
  if (name === "sessions") {
    const s = new URLSearchParams(h.split("?")[1] ?? "").get("s");
    return s ? { name: "session", id: s } : { name: "new" };
  }
  if (name === "automations" || name === "workflows" || name === "cron") return { name: "automations", tab: tabOf(name === "automations" ? rest[0] : name) };
  const p = PAGES.find((x) => x.id === (name == "settings" ? "setup" : name));
  return p ? { name: p.id } : { name: "new" };
}

export const path = (v: View) => (v.name === "session" ? "/s/" + encodeURIComponent(v.id) : "/" + v.name + ("tab" in v && v.tab ? "/" + v.tab : ""));
export const href = (v: View) => "#" + path(v);

type VT = { startViewTransition?: (cb: () => Promise<void>) => unknown };

// Runs a navigation inside a view transition when the browser has one and motion is allowed;
// the callback waits a task so Preact has rendered the new view before the snapshot.
export function transition(run: () => void, doc: Document & VT = document as Document & VT): void {
  if (!doc.startViewTransition || matchMedia("(prefers-reduced-motion: reduce)").matches) return run();
  doc.startViewTransition(() => (run(), new Promise((r) => setTimeout(r))));
}

// Only page-to-page navigation animates; opening or switching a session is instant.
export const animates = (from: View, to: View) => from.name !== "session" && to.name !== "session" && from.name !== to.name;

export const go = (v: View) => {
  const run = () => navigate(path(v));
  return animates(route(location.hash), v) ? transition(run) : run();
};

// follow is an <a href={href(v)}> click: a plain click navigates in place (with go's transition
// rule); a modified or middle click keeps the browser's own behaviour (new tab, window).
export function follow(e: MouseEvent, v: View) {
  if (e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  e.preventDefault();
  go(v);
}

// wouter's hash location (the server also answers deep paths, but every shared link is #/...).
// viewOf keeps one view object per location, so effects keyed on the view run on navigation only,
// not on every render.
let last: [string, View] | undefined;
export function viewOf(loc: string): View {
  if (last?.[0] !== loc) last = [loc, route(loc)];
  return last[1];
}

export function useView(): View {
  return viewOf(useHashLocation()[0]);
}
