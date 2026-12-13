import { describe, expect, it } from "vitest";
import { Virtualizer } from "@tanstack/virtual-core";
import { at, atBottom, options, VIRTUAL_FROM, type ListOpts } from "./virtual";

// A list in a 600px-tall scroller, driven without a browser: the scroll offset is set by hand and
// a row's measured height comes in through resizeItem, as measureElement reports it.
function list(o: Partial<ListOpts> & { count: number }, margin = 0) {
  const el = {} as HTMLElement;
  let offset: (n: number, s: boolean) => void = () => {};
  const base = options(
    { scroller: { current: el }, list: { current: el }, estimate: () => 50, ...o },
    margin,
    () => {},
  );
  const v = new Virtualizer<HTMLElement, HTMLElement>({
    ...base,
    initialRect: { width: 800, height: 600 },
    observeElementRect: (_, cb) => cb({ width: 800, height: 600 }),
    observeElementOffset: (_, cb) => {
      offset = cb;
    },
    scrollToFn: () => {},
  });
  v._didMount();
  v._willUpdate();
  return {
    v,
    scroll: (n: number) => {
      offset(n, false);
    },
  };
}

describe("virtual lists", () => {
  it("short lists stay in the page flow", () => {
    expect(options({ count: VIRTUAL_FROM - 1 } as ListOpts, 0, () => {}).enabled).toBe(false);
    expect(options({ count: VIRTUAL_FROM } as ListOpts, 0, () => {}).enabled).toBe(true);
  });
  it("renders only the rows in view plus the overscan", () => {
    const { v } = list({ count: 5000, overscan: 4 });
    const idx = v.getVirtualItems().map((i) => i.index);
    expect(idx[0]).toBe(0);
    expect(idx.length).toBeLessThanOrEqual(600 / 50 + 4 + 1);
    expect(v.getTotalSize()).toBe(5000 * 50);
  });
  it("keeps the gap between rows and counts it in the height", () => {
    const { v } = list({ count: 200, gap: 24 });
    const [a, b] = v.getVirtualItems();
    expect(b.start - a.end).toBe(24);
    expect(v.getTotalSize()).toBe(200 * 50 + 199 * 24);
  });
  it("a measured row moves every row after it", () => {
    const { v } = list({ count: 1000, gap: 24 });
    v.resizeItem(0, 400);
    const [a, b] = v.getVirtualItems();
    expect(a.size).toBe(400);
    expect(b.start).toBe(424);
    expect(v.getTotalSize()).toBe(400 + 999 * 50 + 999 * 24);
  });
  it("a growing row (a streaming reply) grows the list", () => {
    const { v } = list({ count: 300, end: true });
    const before = v.getTotalSize();
    v.resizeItem(299, 50 + 120);
    expect(v.getTotalSize()).toBe(before + 120);
  });
  it("a chat opens at its newest row", () => {
    const { v } = list({ count: 5000, end: true });
    const idx = v.getVirtualItems().map((i) => i.index);
    expect(idx).toContain(4999);
    expect(idx).not.toContain(0);
  });
  it("keeps the current row rendered while it is out of view", () => {
    const { v, scroll } = list({ count: 10000, keep: [9000] });
    expect(v.getVirtualItems().map((i) => i.index)).toContain(9000);
    scroll(200 * 50);
    const idx = v.getVirtualItems().map((i) => i.index);
    expect(idx).toContain(9000);
    expect(idx).toContain(205);
    expect(idx).toEqual([...idx].sort((a, b) => a - b));
  });
  it("offsets rows by the content above the list in the scroller", () => {
    const { v } = list({ count: 500 }, 120);
    const first = v.getVirtualItems()[0];
    expect(first.start).toBe(120);
    expect(at(first, 120)).toContain("translateY(0px)");
    expect(v.getTotalSize()).toBe(500 * 50);
  });
});

describe("stick to bottom", () => {
  it("follows new output only while the reader is at the bottom", () => {
    expect(atBottom({ scrollHeight: 5000, scrollTop: 4400, clientHeight: 600 })).toBe(true);
    expect(atBottom({ scrollHeight: 5000, scrollTop: 4360, clientHeight: 600 })).toBe(true);
    expect(atBottom({ scrollHeight: 5000, scrollTop: 4000, clientHeight: 600 })).toBe(false);
  });
});
