import { navigate, useHashLocation } from "wouter-preact/use-hash-location";

// A view is what the center column shows: a session's conversation, the new-session page, or one
// of the overview pages. Automations holds two tabs (lib/canonical).
export type Page =
  | "sessions"
  | "stats"
  | "usage"
  | "board"
  | "plans"
  | "decisions"
  | "setup"
  | "bench"
  | "bots"
  | "automations"
  | "memory"
  | "projects";
export type View = { name: "session"; id: string } | { name: "new" } | { name: Page };

// AUTOMATIONS is the page the Automations item opens (#/automations/<tab>).
export const AUTOMATIONS: Page = "automations";

// The navigation the web and the TUI share (docs/GLOSSARY.md): the same labels, order and groups;
// key is the web's Alt+Shift+<key> jump, 1 to 9 then 0, and - for Bots (Alt+1 and Alt+2 focus the split panes).
export type NavId =
  | "sessions"
  | "decisions"
  | "board"
  | "plans"
  | "stats"
  | "usage"
  | "bench"
  | "bots"
  | "automations"
  | "memory"
  | "settings";
export type NavItem = { id: NavId; label: string; view: View; key: string };
const item = (label: string, page: Page, id = page as NavId): Omit<NavItem, "key"> => ({
  id,
  label,
  view: { name: page },
});
const groups: { label: string; items: Omit<NavItem, "key">[] }[] = [
  {
    label: "Work",
    items: [
      item("Sessions", "sessions"),
      item("Decisions", "decisions"),
      item("Board", "board"),
      item("Plans", "plans"),
    ],
  },
  { label: "Watch", items: [item("Stats", "stats"), item("Usage", "usage"), item("Bench", "bench")] },
  { label: "Automate", items: [item("Bots", "bots"), item("Automations", AUTOMATIONS), item("Memory", "memory")] },
  { label: "Configure", items: [item("Settings", "setup", "settings")] },
];
let n = 0;
export const GROUPS: { label: string; items: NavItem[] }[] = groups.map((g) => ({
  label: g.label,
  items: g.items.map((i) => ({ ...i, key: i.id === "bots" ? "-" : String(++n % 10) })),
}));
export const NAV: NavItem[] = GROUPS.flatMap((g) => g.items);
// The desktop sidebar lists Decisions, Sessions, Bots, Stats and Projects as rows, folds every other
// page under More (each keeps its Alt+Shift key) and puts Settings at its foot.
export const ROWS: NavId[] = ["decisions", "sessions", "bots", "stats"];
export const MORE: NavItem[] = NAV.filter((i) => !ROWS.includes(i.id) && i.id !== "settings");

// PAGES is every routed page and its title: each navigation item's page.
export const PAGES: { id: Page; label: string }[] = [
  ...NAV.map((i) => ({ id: (i.view as { name: Page }).name, label: i.label })),
  { id: "projects", label: "Projects" },
];

// navActive says whether a nav item is the one the view belongs to: Sessions holds its list, a
// session and New session.
export function navActive(i: NavItem, v: View): boolean {
  if (i.id === "sessions") return v.name === "sessions" || v.name === "new" || v.name === "session";
  return i.view.name === v.name;
}

// Old #/workflows, #/cron and #/schedules open Automations; its page reads the tab (lib/canonical).
const ALIAS: Record<string, Page> = {
  settings: "setup",
  agents: "usage",
  workflows: "automations",
  cron: "automations",
  schedules: "automations",
};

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

type VT = { startViewTransition?: (cb: () => Promise<void>) => { finished?: Promise<unknown> } | void };

// Runs a navigation inside a view transition when the browser has one and motion is allowed;
// the callback waits a task so Preact has rendered the new view before the snapshot.
// With ready, it goes on waiting (a quarter second at most: the page is frozen meanwhile) until ready() is truthy: a view whose
// data arrives a moment later is in the snapshot too.
export function transition(
  run: () => void,
  doc: Document & VT = document as Document & VT,
  ready?: () => unknown,
): { finished?: Promise<unknown> } | void {
  if (
    !doc.startViewTransition ||
    matchMedia("(prefers-reduced-motion: reduce)").matches ||
    doc.documentElement?.hasAttribute("data-still")
  )
    return run();
  return doc.startViewTransition(async () => {
    run();
    for (let i = 0; i < 16; i++) {
      await new Promise((r) => setTimeout(r, i && 16));
      if (!ready || ready()) break;
    }
  });
}

// Only page-to-page navigation animates; opening or switching a session is instant.
export const animates = (from: View, to: View) =>
  from.name !== "session" && to.name !== "session" && from.name !== to.name;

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
