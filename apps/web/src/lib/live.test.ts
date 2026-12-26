import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { setTransport } from "./transport";

// What the page does with the live channel's events: a history is shown whole or not at all, and a
// hidden page, which gets no frames, still learns who waits.
class Fake {
  static all: Fake[] = [];
  onopen?: () => void;
  onmessage?: (e: { data: string }) => void;
  onclose?: () => void;
  readyState = 0;
  sent: { id: number }[] = [];
  constructor() {
    Fake.all.push(this);
  }
  send(s: string) {
    this.sent.push(JSON.parse(s));
  }
  close() {
    this.readyState = 3;
    this.onclose?.();
  }
  open() {
    this.readyState = 1;
    this.onopen?.();
  }
  push(m: unknown) {
    this.onmessage?.({ data: JSON.stringify(m) });
  }
}
const ev = (seq: number, kind: string, data: unknown) => ({
  seq,
  time: "2026-01-01T00:00:00Z",
  kind,
  session: "s-1",
  data,
});
const began = ev(1, "session_started", { id: "s-1", agent: "x", dir: "/p", title: "One", status: "working" });
const text = (seq: number, t: string) => ev(seq, "session_text", { text: t });
const batch = (seq: number, data: unknown[]) => ({ topic: "events", method: "batch", seq, epoch: "e", data });
let frames: (() => void)[] = [];

async function page() {
  vi.resetModules();
  const l = await import("./live");
  (await import("./transport")).setTransport({
    WebSocket: Fake as unknown as typeof WebSocket,
    fetch: (async () => new Response("{}")) as typeof fetch,
  });
  l.start();
  await vi.waitFor(() => expect(Fake.all.length).toBe(1));
  return l;
}
const last = () => Fake.all.at(-1)!;
const said = (l: { live: () => { store: { convo: Record<string, unknown[]> } } }) =>
  JSON.stringify(l.live().store.convo["s-1"]?.at(-1) ?? "").match(/"text":"([^"]*)"/)?.[1];

describe("live events", () => {
  beforeEach(() => {
    Fake.all = [];
    frames = [];
    vi.stubGlobal("location", { href: "http://x/" });
    vi.stubGlobal("requestAnimationFrame", (f: () => void) => frames.push(f));
    vi.stubGlobal("cancelAnimationFrame", () => (frames = []));
  });
  afterEach(() => (setTransport(null), vi.unstubAllGlobals(), vi.useRealTimers()));

  it("drops a history cut off half way, and shows the one that comes whole", async () => {
    const l = await page();
    last().open();
    last().push(batch(0, [began, text(4, "half")]));
    expect(l.live().store.last).toBe(0);
    last().close();
    await vi.waitFor(() => expect(Fake.all.length).toBe(2), { timeout: 3000 });
    last().open();
    last().push(batch(6, [began, text(6, "half and the rest")]));
    last().push({ id: last().sent[0].id, result: {} });
    await vi.waitFor(() => expect(l.live().synced).toBe(true));
    expect(said(l)).toBe("half and the rest");
  });

  it("in a hidden page folds a question soon, and the words of an answer when you look", async () => {
    vi.stubGlobal("document", { hidden: true });
    const l = await page();
    last().open();
    last().push(batch(1, [began]));
    last().push({ id: last().sent[0].id, result: {} });
    await vi.waitFor(() => expect(l.live().synced).toBe(true));
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    last().push({ topic: "events", seq: 2, epoch: "e", data: text(2, "words") });
    vi.advanceTimersByTime(5000);
    expect(l.live().store.last).toBe(1);
    last().push({ topic: "events", seq: 3, epoch: "e", data: ev(3, "session_status", { status: "needs_you" }) });
    vi.advanceTimersByTime(1000);
    expect(l.live().store.sessions["s-1"].status).toBe("needs_you");
    expect(said(l)).toBe("words");
  });
});
