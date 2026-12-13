import "./tabbar.css";
import { I } from "./icons";
import { ICON, NavLink } from "./navlink";
import { GROUPS, NAV, navActive, type NavId, type View } from "../lib/router";

// TABS are the phone's bottom bar; More opens the rest of the navigation.
const TABS: NavId[] = ["sessions", "decisions", "board", "usage"];

// Tabs is the phone's bottom bar: Sessions opens the session list, More the rest of the pages.
export function Tabs({
  v,
  pending,
  onSessions,
  onMore,
}: {
  v: View;
  pending: number;
  onSessions: () => void;
  onMore: () => void;
}) {
  const tabs = NAV.filter((i) => TABS.includes(i.id));
  const more = !tabs.some((i) => navActive(i, v));
  return (
    <nav class="tabbar" aria-label="Pages">
      {tabs.map((i) =>
        i.id === "sessions" ? (
          <button type="button" aria-current={navActive(i, v) ? "page" : undefined} onClick={onSessions}>
            <I n={ICON[i.id]} />
            <span>{i.label}</span>
          </button>
        ) : (
          <NavLink i={i} v={v} pending={pending} />
        ),
      )}
      <button type="button" aria-current={more ? "page" : undefined} aria-haspopup="dialog" onClick={onMore}>
        <I n="dots" />
        <span>More</span>
      </button>
    </nav>
  );
}

// More is the phone's sheet with the pages the tab bar leaves out, in their groups.
export function More({ v, pending, onClose }: { v: View; pending: number; onClose: () => void }) {
  return (
    <>
      <div class="scrim" onClick={onClose} />
      <nav
        class="more sheet"
        aria-label="More pages"
        onClick={(e) => (e.target as HTMLElement).closest("a") && onClose()}
      >
        <div class="grab" />
        {GROUPS.map((g) => {
          const rest = g.items.filter((i) => !TABS.includes(i.id));
          return (
            !!rest.length && (
              <div class="navg" role="group" aria-label={g.label}>
                <h5>{g.label}</h5>
                {rest.map((i) => (
                  <NavLink i={i} v={v} pending={pending} />
                ))}
              </div>
            )
          );
        })}
      </nav>
    </>
  );
}
