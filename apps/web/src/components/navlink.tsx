import { keys } from "../lib/keys";
import { I, type ShellIcon } from "./icons";
import { follow, href, navActive, type NavId, type NavItem, type View } from "../lib/router";

export const ICON: Record<NavId, ShellIcon> = {
  sessions: "msg",
  decisions: "inbox",
  board: "grid",
  plans: "plan",
  stats: "chart",
  usage: "clock",
  bench: "gauge",
  bots: "bot",
  automations: "bolt",
  memory: "book",
  settings: "gear",
};

// NavLink is one navigation item: its icon and its label, always visible. In the sidebar (side) a
// row also carries its count (the decisions waiting, in the waiting colour; n for any other) and
// its key, which shows on hover or focus; it is marked on its own page only, as the open session or
// bot and New session have rows of their own there.
export function NavLink({
  i,
  v,
  pending,
  n = 0,
  side,
}: {
  i: NavItem;
  v: View;
  pending: number;
  n?: number;
  side?: boolean;
}) {
  const wait = i.id === "decisions" && pending > 0;
  return (
    <a
      href={href(i.view)}
      onClick={(e) => follow(e, i.view)}
      aria-current={(side ? i.view.name === v.name : navActive(i, v)) ? "page" : undefined}
      aria-keyshortcuts={"Alt+Shift+" + i.key}
    >
      <I n={ICON[i.id]} />
      <span class="nl">{i.label}</span>
      {(wait || n > 0) && <span class={"n" + (wait ? " wait" : "")}>{wait ? pending : n}</span>}
      {side && (
        <span class="k" aria-hidden="true">
          {keys("alt+shift+" + i.key)}
        </span>
      )}
    </a>
  );
}
