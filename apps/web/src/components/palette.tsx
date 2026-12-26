// The search (⌘K): what waits on you, your bots and sessions, every page and every command.
import type { JSX } from "preact";
import { useEffect, useId, useRef, useState } from "preact/hooks";
import { Harness, I, type Icon, Who } from "../kit/kit";
import { botPath, useBots } from "../lib/bots";
import { ACTIONS } from "../lib/commands";
import { keys } from "../lib/keys";
import { live } from "../lib/live";
import { go, NAV } from "../lib/router";
import { current, focus, other, show, WIDE, without } from "../lib/split";
import { ago, open, type Sess, sessions, STATUS_WORD } from "../lib/store";
import { THEMES } from "../lib/theme";
import { PAGES } from "../shell/pages";
import { shortPR, split } from "./ui";
import "./palette.css";

type Item = {
  id: string;
  group: string;
  label: string;
  hint?: string;
  key?: string;
  pic: JSX.Element;
  run: () => void;
};
const ic = (n: Icon) => (
  <span class="ic">
    <I n={n} z={16} />
  </span>
);
const pic = (s?: Sess) => (s ? <Who bot={s.bot} agent={s.agent} z={28} /> : ic("chat"));
// Commands with a page or a row of their own here.
const SKIP = ["new", "set", "unset", "answer", "theme"];

// items is everything the search finds, in the order it shows them.
export function items(
  onAction: (a: string) => void,
  theme = "steel",
  hash = location.hash,
  wide = matchMedia(WIDE).matches,
  bots: { name: string; about?: string }[] = [],
): Item[] {
  const l = live();
  const ids = wide ? current(hash) : [];
  const ss = sessions(l.store).filter((s) => !s.archived);
  const key = (p: string) => {
    const k = NAV.find((n) => n.view.name === p)?.key;
    return k && keys("alt+shift+" + k);
  };
  return [
    ...open(l.store).map((d) => {
      const s = l.store.sessions[d.session];
      return {
        id: "d:" + d.id,
        group: "Waiting on you",
        label: split(d.question).code || shortPR(d.question.split("\n")[0]),
        hint: s?.bot ? undefined : s?.title,
        pic: pic(s),
        run: () => (d.session ? go({ name: "session", id: d.session }) : go({ name: "decisions" })),
      };
    }),
    {
      id: "a:new",
      group: "Do",
      label: "New session",
      key: keys("alt+N"),
      pic: ic("plus"),
      run: () => go({ name: "new" }),
    },
    { id: "a:newbot", group: "Do", label: "New bot", pic: ic("bot"), run: () => go({ name: "newbot" }) },
    { id: "t:toggle", group: "Do", label: "Light or dark", pic: ic("sun"), run: () => onAction("theme:toggle") },
    {
      id: "l:left",
      group: "Do",
      label: "Keep the code sessions open",
      key: keys("alt+["),
      pic: ic("pin"),
      run: () => onAction("panel:left"),
    },
    {
      id: "l:right",
      group: "Do",
      label: "Show or hide the side panel",
      key: keys("alt+]"),
      pic: ic("panel"),
      run: () => onAction("panel:right"),
    },
    ...(ids.length > 1
      ? [
          {
            id: "x:split",
            group: "Split",
            label: "Close this side",
            pic: ic("x"),
            run: () => show(without(ids, focus.i)),
          },
        ]
      : []),
    ...bots.map((b) => ({
      id: "b:" + b.name,
      group: "Bots",
      label: b.name,
      hint: b.about,
      pic: <Who bot={b.name} z={28} />,
      run: () => void (location.hash = "#" + botPath(b.name)),
    })),
    ...ss.map((s) => ({
      id: "s:" + s.id,
      group: "Sessions",
      label: s.title || "New session",
      hint: s.status === "done" ? ago(s.active || s.updated) : STATUS_WORD[s.status],
      pic: s.bot ? <Who bot={s.bot} z={28} /> : <Harness a={s.agent} z={28} />,
      run: () => go({ name: "session", id: s.id }),
    })),
    ...PAGES.map(([p, label, n]) => ({
      id: "p:" + p,
      group: "Go to",
      label,
      key: key(p),
      pic: ic(n),
      run: () => go({ name: p }),
    })),
    ...ACTIONS.filter(
      (a) => !SKIP.includes(a.name) && !PAGES.some(([p, t]) => p === a.name || t.toLowerCase() === a.name),
    ).map((a) => ({
      id: "a:" + a.name,
      group: "Commands",
      label: a.hint.replace(/^\w/, (c) => c.toUpperCase()),
      hint: "/" + a.name,
      pic: ic("slash"),
      run: () => onAction(a.name),
    })),
    ...THEMES.map((t) => ({
      id: "t:" + t.name,
      group: "Colours",
      label: t.name[0].toUpperCase() + t.name.slice(1),
      hint: t.name === theme ? "In use" : t.hint,
      pic: ic(t.name === theme ? "check" : "palette"),
      run: () => onAction("theme:" + t.name),
    })),
    ...(ids.length
      ? ss
          .filter((s) => !ids.includes(s.id))
          .map((s) => ({
            id: "o:" + s.id,
            group: "Split",
            label: "Beside this one: " + (s.bot || s.title),
            hint: STATUS_WORD[s.status],
            pic: ic("split"),
            run: () => show(other(ids, focus.i, s.id)),
          }))
      : []),
  ];
}

// With nothing written, each group shows its first few.
const FEW: Record<string, number> = { "Waiting on you": 4, Bots: 5, Sessions: 5, Commands: 0, Colours: 0, Split: 1 };
/** find is what matches q: every word of it, in the label, the hint or the group; names that start with it first. */
export function find(all: Item[], q: string): Item[] {
  const words = q.toLowerCase().split(/\s+/).filter(Boolean);
  if (!words.length) {
    const n: Record<string, number> = {};
    return all.filter((x) => (n[x.group] = (n[x.group] ?? 0) + 1) <= (FEW[x.group] ?? 99));
  }
  const hit = all.filter((x) => {
    const t = `${x.label} ${x.hint ?? ""} ${x.group}`.toLowerCase();
    return words.every((w) => t.includes(w));
  });
  const top = (x: Item) => Number(x.label.toLowerCase().startsWith(words[0]));
  const groups = [...new Set(hit.map((x) => x.group))].sort(
    (a, b) =>
      Math.max(...hit.filter((x) => x.group === b).map(top)) - Math.max(...hit.filter((x) => x.group === a).map(top)),
  );
  return groups.flatMap((g) => hit.filter((x) => x.group === g).sort((a, b) => top(b) - top(a))).slice(0, 60);
}

type P = { onOpenChange: (o: boolean) => void; onAction: (a: string) => void; theme?: string };
export default function Palette({ onOpenChange, onAction, theme }: P) {
  const { list } = useBots();
  const [q, setQ] = useState("");
  const [i, setI] = useState(0);
  const box = useRef<HTMLDivElement>(null);
  const inp = useRef<HTMLInputElement>(null);
  const id = useId();
  const l = find(items(onAction, theme, undefined, undefined, list?.bots), q);
  const close = () => onOpenChange(false);
  const run = (x?: Item) => {
    if (!x) return;
    close();
    x.run();
  };
  useEffect(() => {
    const was = document.activeElement as HTMLElement | null;
    inp.current?.focus();
    return () => {
      // What it opened may have the focus already.
      const now = document.activeElement;
      if (was?.isConnected && (!now || now === document.body)) was.focus({ preventScroll: true });
    };
  }, []);
  useEffect(() => box.current?.querySelector(".on")?.scrollIntoView({ block: "nearest" }), [i, q]);
  const key = (e: KeyboardEvent) => {
    const step = e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : 0;
    if (e.key === "Escape") close();
    else if (step) setI((i + step + l.length) % (l.length || 1));
    else if (e.key === "Enter" && !e.isComposing) run(l[i]);
    else if (e.key !== "Tab") return;
    e.preventDefault();
    e.stopPropagation();
  };
  return (
    <div class="veil" onPointerDown={(e) => e.target === e.currentTarget && close()}>
      <div class="pal" role="dialog" aria-modal="true" aria-label="Search" ref={box}>
        <label>
          <I n="search" />
          <input
            ref={inp}
            role="combobox"
            aria-expanded="true"
            aria-controls={id}
            aria-activedescendant={l[i] && id + i}
            aria-label="Search bots, sessions, pages and commands"
            placeholder="Search bots, sessions, pages and commands"
            spellcheck={false}
            value={q}
            onInput={(e) => {
              setQ(e.currentTarget.value);
              setI(0);
            }}
            onKeyDown={key}
          />
        </label>
        <div class="ls" role="listbox" id={id} aria-label="Results">
          {l.map((x, n) => (
            <>
              {l[n - 1]?.group !== x.group && (
                <h3 key={"g" + x.group} role="presentation">
                  {x.group}
                </h3>
              )}
              <button
                key={x.id}
                type="button"
                id={id + n}
                role="option"
                aria-selected={n === i}
                tabIndex={-1}
                class={n === i ? "on" : ""}
                onPointerMove={() => n !== i && setI(n)}
                onClick={() => run(x)}
              >
                {x.pic}
                <span class="cut">{x.label}</span>
                {x.hint && <span class="palh cut">{x.hint}</span>}
                {x.key && <kbd>{x.key}</kbd>}
              </button>
            </>
          ))}
          {!l.length && <p class="nil">Nothing matches.</p>}
        </div>
      </div>
    </div>
  );
}
