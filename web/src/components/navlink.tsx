import { I, type ShellIcon } from "./icons";
import { follow, href, navActive, type NavId, type NavItem, type View } from "../lib/router";

export const ICON: Record<NavId, ShellIcon> = { sessions: "msg", decisions: "inbox", board: "grid", usage: "chart", bench: "gauge", automations: "bolt", memory: "book", settings: "gear" };

// NavLink is one navigation item: its icon and its label, always visible.
export function NavLink({ i, v, pending }: { i: NavItem; v: View; pending: number }) {
  return (
    <a href={href(i.view)} onClick={(e) => follow(e, i.view)} aria-current={navActive(i, v) ? "page" : undefined} aria-keyshortcuts={"Alt+" + i.key}
      title={i.label + " (⌥" + i.key + ")"}>
      <I n={ICON[i.id]} /><span class="nl">{i.label}</span>
      {i.id === "decisions" && pending > 0 && <span class="n">{pending}</span>}
    </a>
  );
}
