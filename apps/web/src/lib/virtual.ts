import {
  defaultRangeExtractor,
  elementScroll,
  observeElementOffset,
  observeElementRect,
  Virtualizer,
  type VirtualizerOptions,
  type VirtualItem,
} from "@tanstack/virtual-core";
import type { RefObject } from "preact";
import { useLayoutEffect, useReducer, useState } from "preact/hooks";

// Lists shorter than this render every row in the page flow: no positioning, find-in-page and Tab
// reach every row. Longer ones render the rows in view plus a few (ListOpts.overscan).
export const VIRTUAL_FROM = 150;

export type ListOpts = {
  count: number;
  // The element that scrolls, and the list's own box inside it (the rows' offsets start there).
  scroller: RefObject<HTMLElement | null>;
  list: RefObject<HTMLElement | null>;
  estimate: (i: number) => number;
  key?: (i: number) => string | number;
  gap?: number;
  overscan?: number;
  // Rows rendered even when out of view: the current session, so it keeps focus and aria-current.
  keep?: number[];
  // Starts at the last row (a chat opens at its newest message).
  end?: boolean;
};

export type Rows =
  { on: false } | { on: true; items: VirtualItem[]; size: number; v: Virtualizer<HTMLElement, HTMLElement> };

// options maps ListOpts to virtual-core's; split out so it can be tested without a browser.
export function options(
  o: ListOpts,
  margin: number,
  onChange: () => void,
): VirtualizerOptions<HTMLElement, HTMLElement> {
  const keep = (o.keep ?? []).filter((i) => i >= 0 && i < o.count);
  return {
    count: o.count,
    enabled: o.count >= VIRTUAL_FROM,
    getScrollElement: () => o.scroller.current,
    estimateSize: o.estimate,
    getItemKey: o.key ?? ((i) => i),
    gap: o.gap ?? 0,
    overscan: o.overscan ?? 6,
    scrollMargin: margin,
    initialOffset: o.end ? () => margin + o.count * o.estimate(o.count - 1) : 0,
    rangeExtractor: keep.length
      ? (r) => [...new Set([...defaultRangeExtractor(r), ...keep])].sort((a, b) => a - b)
      : defaultRangeExtractor,
    scrollToFn: elementScroll,
    observeElementRect,
    observeElementOffset,
    onChange,
  };
}

// at places a row in the list box (position:relative, the full height); a column flexbox, so a
// row keeps its align-self (your messages sit on the right).
export const at = (it: VirtualItem, margin: number) =>
  `position:absolute;top:0;left:0;width:100%;display:flex;flex-direction:column;transform:translateY(${it.start - margin}px)`;

// useRows renders a long list's visible rows. Each row needs data-index={item.index} and
// ref={v.measureElement} so its real height (code blocks, tool output, a streaming reply) replaces
// the estimate; the list element gets style height:{size}px;position:relative.
export function useRows(o: ListOpts): Rows {
  const [, bump] = useReducer((n: number) => n + 1, 0);
  const tick = () => bump(0);
  const [margin, setMargin] = useState(0);
  const [v] = useState(() => new Virtualizer(options(o, margin, tick)));
  v.setOptions(options(o, margin, tick));
  useLayoutEffect(() => v._didMount(), []);
  useLayoutEffect(() => {
    v._willUpdate();
    const s = o.scroller.current,
      l = o.list.current;
    if (!s || !l) return;
    const m = Math.round(l.getBoundingClientRect().top - s.getBoundingClientRect().top + s.scrollTop);
    if (m !== margin) setMargin(m);
  });
  if (o.count < VIRTUAL_FROM) return { on: false };
  return { on: true, items: v.getVirtualItems(), size: v.getTotalSize(), v };
}

// atBottom says a chat follows new output: the reader is within 48px of the end. Scrolling up
// stops following; scrolling back down resumes it.
export const atBottom = (b: { scrollHeight: number; scrollTop: number; clientHeight: number }) =>
  b.scrollHeight - b.scrollTop - b.clientHeight < 48;
