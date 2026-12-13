import type { ComponentChildren } from "preact";
import { useEffect, useRef, useState } from "preact/hooks";
import { IconButton } from "@zovaris/sephiro/icon-button";
import { Kbd } from "@zovaris/sephiro/kbd";
import { Resizable } from "@zovaris/sephiro/resizable";
import "@zovaris/sephiro/css/resizable.css";
import "@zovaris/sephiro/css/context-menu.css";
import "./split.css";
import { I } from "../../components/icons";
import { keys } from "../../lib/keys";
import { St } from "../../components/ui";
import Missing from "../chat/missing";
import { useLive } from "../../lib/live";
import { pref, setPref } from "../../lib/prefs";
import { clampSize, focus, dropped, other, show, WIDE, without } from "../../lib/split";

type Props = { ids: string[]; f: number; setF: (i: number) => void; pane: (id: string) => ComponentChildren };

function useWide(): boolean {
  const [w, set] = useState(() => matchMedia(WIDE).matches);
  useEffect(() => {
    const m = matchMedia(WIDE);
    const on = () => set(m.matches);
    m.addEventListener("change", on);
    return () => m.removeEventListener("change", on);
  }, []);
  return w;
}

const typeIn = (el: Element | null | undefined) => el?.querySelector<HTMLTextAreaElement>("textarea")?.focus();

// Panes shows the session view: one conversation, or two side by side on a wide screen. Focus
// follows a click (or ⌥1 / ⌥2) and decides what the header and side panel show. A sidebar
// session opens in the other pane from its context menu, by dragging it in, or from the palette.
export default function Panes({ ids, f, setF, pane }: Props) {
  const l = useLive();
  const wide = useWide();
  const two = wide && ids.length > 1;
  const at = two ? f : ids.indexOf(ids[f] ?? ids[0]);
  focus.i = at;
  const box = useRef<HTMLDivElement>(null);
  const [menu, setMenu] = useState<{ x: number; y: number; id: string } | null>(null);
  const [drop, setDrop] = useState(-1);
  const [size, setSize] = useState(() => clampSize(pref("split", "50")));

  useEffect(() => {
    if (!two) return;
    const on = (e: KeyboardEvent) => {
      if (e.shiftKey || !e.altKey || e.ctrlKey || e.metaKey || (e.code !== "Digit1" && e.code !== "Digit2")) return;
      e.preventDefault();
      e.stopImmediatePropagation();
      const i = e.code === "Digit1" ? 0 : 1;
      setF(i);
      typeIn(box.current?.querySelectorAll(".pane")[i]);
    };
    addEventListener("keydown", on, true);
    return () => removeEventListener("keydown", on, true);
  }, [two]);

  useEffect(() => {
    if (!wide) return;
    const on = (e: MouseEvent) => {
      const a = (e.target as Element).closest?.<HTMLAnchorElement>(".side a.sess");
      const id = a && dropped(a.href);
      if (!id || ids.includes(id)) return;
      e.preventDefault();
      setMenu({ x: Math.min(e.clientX, innerWidth - 220), y: Math.min(e.clientY, innerHeight - 60), id });
    };
    addEventListener("contextmenu", on);
    return () => removeEventListener("contextmenu", on);
  }, [wide, ids.join("+")]);

  useEffect(() => {
    if (!menu) return;
    const close = (e: Event) =>
      ((e as KeyboardEvent).key === undefined || (e as KeyboardEvent).key === "Escape") && setMenu(null);
    addEventListener("keydown", close);
    addEventListener("pointerdown", close);
    document.querySelector<HTMLElement>(".split-menu .sph-menu__item")?.focus();
    return () => (removeEventListener("keydown", close), removeEventListener("pointerdown", close));
  }, [menu]);

  const close = (i: number) => (setF(0), show(without(ids, i)));
  const side = (e: DragEvent) =>
    two ? (e.clientX - box.current!.getBoundingClientRect().left < (box.current!.clientWidth * size) / 100 ? 0 : 1) : 1;
  const over = (e: DragEvent) => {
    if (!wide || !e.dataTransfer?.types.includes("text/uri-list")) return;
    e.preventDefault();
    setDrop(side(e));
  };
  const onDrop = (e: DragEvent) => {
    const id = dropped(e.dataTransfer?.getData("text/uri-list") ?? "");
    setDrop(-1);
    if (!id || !wide) return;
    e.preventDefault();
    const n = two ? [...ids] : [ids[0], id];
    n[side(e)] = id;
    show(n[0] === n[1] ? [id] : n);
  };

  const one = (id: string, i: number) => {
    const s = l.store.sessions[id];
    return (
      <section
        class={"pane" + (two && i === at ? " on" : "")}
        aria-label={s?.title ?? "Session"}
        onPointerDown={() => setF(i)}
        onFocusIn={() => setF(i)}
      >
        {two && (
          <div class="pane-bar">
            <Kbd keys={keys("alt+" + (i + 1))} variant="ghost" />
            <span class="t">{s?.title ?? id}</span>
            {s && <St s={s.status} />}
            <IconButton
              size="sm"
              label={"Close " + (s?.title ?? "pane")}
              title="Close pane"
              onClick={() => close(i)}
              icon={<I n="x" sm />}
            />
          </div>
        )}
        {(s && pane(id)) || <Missing loaded={!!l.store.last} />}
      </section>
    );
  };

  return (
    <div
      class={"panes" + (drop >= 0 ? " drop-" + drop : "")}
      ref={box}
      onDragOver={over}
      onDragLeave={(e) => !box.current?.contains(e.relatedTarget as Node) && setDrop(-1)}
      onDrop={onDrop}
    >
      {two ? (
        <Resizable
          panes={ids.map(one)}
          sizes={[size, 100 - size]}
          min={20}
          handleLabel="Resize panes"
          onSizesChange={(z) => (setSize(z[0]), setPref("split", String(Math.round(z[0]))))}
        />
      ) : (
        one(ids[at] ?? ids[0], 0)
      )}
      {drop >= 0 && (
        <div class="drop-hint" aria-hidden="true">
          {two ? "Open here" : "Open in split"}
        </div>
      )}
      {menu && (
        <div
          class="sph-menu__content sph-context-menu__content split-menu"
          role="menu"
          style={{ left: menu.x, top: menu.y }}
          onPointerDown={(e) => e.stopPropagation()}
        >
          <button class="sph-menu__item" role="menuitem" onClick={() => (show(other(ids, at, menu.id)), setMenu(null))}>
            <span class="sph-menu__item-label">Open in split</span>
          </button>
        </div>
      )}
    </div>
  );
}
