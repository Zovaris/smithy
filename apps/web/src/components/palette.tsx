import "./plain.css";
import { CommandPalette, type CommandItem } from "@zovaris/sephiro/command-palette";
import "@zovaris/sephiro/css/command-palette.css";
import { ACTIONS } from "../lib/commands";
import { live } from "../lib/live";
import { go, NAV, PAGES } from "../lib/router";
import { open, sessions, STATUS_WORD, type Dec, type Sess } from "../lib/store";
import { THEMES } from "../lib/theme";
import { botPath, useBots } from "../lib/bots";
import { split } from "./ui";
import { current, focus, other, show, WIDE, without } from "../lib/split";

type Item = CommandItem & { run: () => void };

// decisionHint names the session first, so two equal questions can be told apart.
export const decisionHint = (d: Dec, ss: Sess[]) =>
  [ss.find((s) => s.id === d.session)?.title, ...d.options].filter(Boolean).join(" · ");

// items mirrors the TUI palette: what waits on you, actions, pages, sessions.
export function items(
  onAction: (a: string) => void,
  theme = "steel",
  hash = location.hash,
  wide = matchMedia(WIDE).matches,
  bots: { name: string; about?: string }[] = [],
): Item[] {
  const l = live();
  const ids = wide ? current(hash) : [];
  return [
    ...open(l.store).map((d) => ({
      id: "d:" + d.id,
      group: "Waiting on you",
      icon: "?",
      label: split(d.question).code || d.question,
      hint: decisionHint(d, sessions(l.store)),
      run: () => (d.session ? go({ name: "session", id: d.session }) : go({ name: "decisions" })),
    })),
    ...bots.map((b) => ({
      id: "b:" + b.name,
      group: "Bots",
      icon: "@",
      label: "Talk to " + b.name,
      hint: b.about,
      run: () => void (location.hash = "#" + botPath(b.name)),
    })),
    ...ACTIONS.filter(
      (a) =>
        !PAGES.some((p) => p.id === a.name) &&
        !["agents", "automations", "sessions", "settings", "set", "unset", "answer"].includes(a.name),
    ).map((a) => ({
      id: "a:" + a.name,
      group: "Actions",
      icon: "/",
      label: a.hint.replace(/^\w/, (c) => c.toUpperCase()),
      hint: "/" + a.name,
      run: () => onAction(a.name),
    })),
    {
      id: "t:toggle",
      group: "Theme",
      icon: "◐",
      label: "Theme: light or dark",
      hint: "/theme light|dark",
      run: () => onAction("theme:toggle"),
    },
    ...THEMES.map((t) => ({
      id: "t:" + t.name,
      group: "Theme",
      icon: t.name === theme ? "●" : "○",
      label: "Theme: " + t.name,
      hint: t.hint,
      run: () => onAction("theme:" + t.name),
    })),
    {
      id: "l:left",
      group: "Layout",
      icon: "▏",
      label: "Show or hide the sidebar",
      shortcut: ["alt", "["],
      run: () => onAction("panel:left"),
    },
    {
      id: "l:right",
      group: "Layout",
      icon: "▕",
      label: "Show or hide the side panel",
      shortcut: ["alt", "]"],
      run: () => onAction("panel:right"),
    },
    ...NAV.map((p) => ({
      id: "p:" + p.id,
      group: "Go to",
      icon: "→",
      label: p.label,
      shortcut: ["alt", "shift", p.key],
      run: () => go(p.view),
    })),
    ...sessions(l.store).map((s) => ({
      id: "s:" + s.id,
      group: "Sessions",
      icon: "·",
      label: s.title,
      hint: STATUS_WORD[s.status],
      run: () => go({ name: "session", id: s.id }),
    })),
    ...(ids.length > 1
      ? [
          {
            id: "x:split",
            group: "Split",
            icon: "×",
            label: "Close the focused pane",
            run: () => show(without(ids, focus.i)),
          },
        ]
      : []),
    ...(ids.length
      ? sessions(l.store)
          .filter((s) => !ids.includes(s.id))
          .map((s) => ({
            id: "o:" + s.id,
            group: "Split",
            icon: "◫",
            label: "Open in split: " + s.title,
            hint: STATUS_WORD[s.status],
            run: () => show(other(ids, focus.i, s.id)),
          }))
      : []),
  ];
}

export default function Palette({
  open: isOpen,
  onOpenChange,
  onAction,
  theme,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
  onAction: (a: string) => void;
  theme?: string;
}) {
  const { list } = useBots();
  const all = items(onAction, theme, undefined, undefined, list?.bots);
  return (
    <CommandPalette
      open={isOpen}
      onOpenChange={onOpenChange}
      items={all}
      hotkey={false}
      placeholder="Search actions, themes, pages and sessions"
      ariaLabel="Command palette"
      onSelect={(it) => {
        all.find((x) => x.id === it.id)?.run();
        onOpenChange(false);
      }}
    />
  );
}
