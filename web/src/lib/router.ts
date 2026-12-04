import { navigate, useHashLocation } from "wouter-preact/use-hash-location";

// A view is what the center column shows: a session's conversation, the new-session page, or one
// of the overview pages. Automations holds two tabs (lib/canonical).
export type Page = "sessions" | "stats" | "usage" | "board" | "decisions" | "setup" | "bench" | "automations" | "memory";
export type View = { name: "session"; id: string } | { name: "new" } | { name: Page };

// PAGES is every routed page and its title.
export const PAGES: { id: Page; label: string }[] = [
  { id: "sessions", label: "Sessions" },
  { id: "decisions", label: "Decisions" },
  { id: "board", label: "Board" },
  { id: "stats", label: "Stats" },
  { id: "usage", label: "Usage" },
  { id: "bench", label: "Bench" },
  { id: "automations", label: "Automations" },
  { id: "memory", label: "Memory" },
  { id: "setup", label: "Settings" },
];

// AUTOMATIONS is the page the Automations item opens (#/automations/<tab>).
export const AUTOMATIONS: Page = "automations";

// The navigation the web and the TUI share (docs/GLOSSARY.md): the same labels, order and groups;
// key is the web's Alt+Shift+<key> jump (Alt+1 and Alt+2 focus the split panes).
export type NavId = "sessions" | "decisions" | "board" | "stats" | "usage" | "bench" | "automations" | "memory" | "settings";
export type NavItem = { id: NavId; label: string; view: View; key: string };
const item = (id: NavId, label: string, view: View): Omit<NavItem, "key"> => ({ id, label, view });
const groups: { label: string; items: Omit<NavItem, "key">[] }[] = [
  { label: "Work", items: [item("sessions", "Sessions", { name: "sessions" }), item("decisions", "Decisions", { name: "decisions" }), item("board", "Board", { name: "board" })] },
  { label: "Watch", items: [item("stats", "Stats", { name: "stats" }), item("usage", "Usage", { name: "usage" }), item("bench", "Bench", { name: "bench" })] },
  { label: "Automate", items: [item("automations", "Automations", { name: AUTOMATIONS }), item("memory", "Memory", { name: "memory" })] },
  { label: "Configure", items: [item("settings", "Settings", { name: "setup" })] },
];
let n = 0;
export const GROUPS: { label: string; items: NavItem[] }[] = groups.map((g) => ({ label: g.label, items: g.items.map((i) => ({ ...i, key: String(++n) })) }));
export const NAV: NavItem[] = GROUPS.flatMap((g) => g.items);

// navActive says whether a nav item is the one the view belongs to: Sessions holds its list, a
// session and New session.
export function navActive(i: NavItem, v: View): boolean {
  if (i.id === "sessions") return v.name === "sessions" || v.name === "new" || v.name === "session";
  return i.view.name === v.name;
}

// Old #/workflows, #/cron and #/schedules open Automations; its page reads the tab (lib/canonical).
const ALIAS: Record<string, Page> = { settings: "setup", agents: "usage", workflows: "automations", cron: "automations", schedules: "automations" };

// Old links (#/sessions?s=<id>) keep working; a bare #/sessions is the Sessions list.
export function route(hash: string): View {
  const h = hash.replace(/^#?\/?/, "");
  const [head, ...rest] = h.split("/");
  const name = head.split("?")[0];
  if (name === "s" && rest[0]) return { name: "session", id: decodeURIComponent(rest.join("/")) };
  if (name === "sessions") {
    const s = new URLSearchParams(h.split("?")[1] ?? "").get("s");
    return s ? { name: "session", id: s } : { name: "sessions" };
  }
  const p = PAGES.find((x) => x.id === (ALIAS[name] ?? name));
  return p ? { name: p.id } : { name: "new" };
}

export const path = (v: View) => (v.name === "session" ? "/s/" + encodeURIComponent(v.id) : "/" + v.name);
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
