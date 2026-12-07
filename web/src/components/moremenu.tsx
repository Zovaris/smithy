import { Popover } from "@zovaris/sephiro/popover";
import { Kbd } from "@zovaris/sephiro/kbd";
import "@zovaris/sephiro/css/popover.css";
import "@zovaris/sephiro/css/kbd.css";
import "./moremenu.css";
import { useState } from "preact/hooks";
import { I } from "./icons";
import { ICON } from "./navlink";
import { follow, href, MORE, navActive, type NavItem, type View } from "../lib/router";

// Up and Down move between the menu's rows, Home and End jump to its ends; the Popover closes on Esc.
// focusIn puts the keyboard on the chosen row (else the first) when the menu opens.
const focusIn = (el: HTMLElement | null) => void (el && setTimeout(() => el.contains(document.activeElement) || el.querySelector<HTMLElement>("[aria-checked=true], [role^=menuitem]")?.focus(), 60));

function rove(e: KeyboardEvent) {
  const rows = [...(e.currentTarget as HTMLElement).querySelectorAll<HTMLElement>("[role=menuitem]")];
  const i = rows.indexOf(document.activeElement as HTMLElement);
  const to = e.key === "ArrowDown" ? (i + 1) % rows.length : e.key === "ArrowUp" ? (i - 1 + rows.length) % rows.length
    : e.key === "Home" ? 0 : e.key === "End" ? rows.length - 1 : -1;
  if (to < 0) return;
  e.preventDefault();
  rows[to].focus();
}

// MoreMenu is the sidebar's More row: the pages that are not rows of their own, then the palette.
// With icon it is the full sidebar's floating Pages menu: a 32px icon trigger holding every page.
export default function MoreMenu({ v, onPalette, items = MORE, pending = 0, icon }: { v: View; onPalette: () => void; items?: NavItem[]; pending?: number; icon?: boolean }) {
  const [open, setOpen] = useState(false);
  const here = items.some((i) => navActive(i, v));
  const name = icon ? "Pages" : "More pages";
  return (
    <Popover className={"more-pop" + (icon ? " pages-pop" : "")} open={open} onOpenChange={setOpen} ariaLabel={name}
      trigger={icon ? <span class="more-btn pages-btn" title="Pages (⌥⇧1–9)" aria-label={name}><I n="grid" />{pending > 0 && <span class="dot" />}</span>
        : <span class="more-btn" aria-current={here ? "page" : undefined}><I n="dots" /><span class="nl">More</span></span>}>
      <div class="more-menu" role="menu" aria-label={name} onKeyDown={rove} ref={focusIn}>
        {items.map((i) => (
          <a role="menuitem" href={href(i.view)} aria-current={navActive(i, v) ? "page" : undefined} aria-keyshortcuts={"Alt+Shift+" + i.key}
            onClick={(e) => (setOpen(false), follow(e, i.view))}><I n={ICON[i.id]} />{i.label}{i.id === "decisions" && pending > 0 ? <span class="n">{pending}</span> : <Kbd keys={"⌥⇧" + i.key} />}</a>
        ))}
        <hr />
        <button type="button" role="menuitem" onClick={() => (setOpen(false), onPalette())}><I n="term" />Command palette<Kbd keys="⌘K" /></button>
      </div>
    </Popover>
  );
}
