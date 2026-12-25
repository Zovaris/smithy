import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { connect, watcher, type Push } from "./socket";

class Fake {
  static all: Fake[] = [];
  readyState = 0;
  sent: { id: number; method: string; params: Record<string, unknown> }[] = [];
  onopen?: () => void;
  onmessage?: (e: { data: string }) => void;
  onclose?: () => void;
  constructor(public url: string) {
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
  push(m: object) {
    this.onmessage?.({ data: JSON.stringify(m) });
  }
  reply(result: unknown = {}) {
    const last = this.sent[this.sent.length - 1];
    this.push({ id: last.id, result });
  }
}
const last = () => Fake.all[Fake.all.length - 1];
const WS = Fake as unknown as typeof WebSocket;

describe("live socket", () => {
  beforeEach(() => {
    Fake.all = [];
    vi.useFakeTimers();
  });
  afterEach(() => vi.useRealTimers());

  it("subscribes on open and delivers pushes per topic", () => {
    const s = connect("ws://x/v1/live", { WS });
    const got: Push[] = [];
    s.on("events", (m) => got.push(m));
    last().open();
    expect(last().sent[0]).toMatchObject({ method: "subscribe", params: { topics: ["events"], since: { events: 0 } } });
    last().push({ topic: "events", seq: 1, epoch: "e1", data: { kind: "x" } });
    last().push({ topic: "other", seq: 1, data: 1 });
    expect(got.map((m) => m.data)).toEqual([{ kind: "x" }]);
  });

  it("resumes from the last seq and epoch after a reconnect", () => {
    const s = connect("ws://x/v1/live", { WS });
    s.on("events", () => {});
    last().open();
    last().push({ topic: "events", seq: 7, epoch: "e1", data: 1 });
    last().close();
    vi.advanceTimersByTime(20000);
    expect(Fake.all.length).toBe(2);
    last().open();
    expect(last().sent[0].params).toEqual({ topics: ["events"], since: { events: 7 }, epoch: "e1", compact: true });
  });

  it("retries a lost connection every 2s at most, so it is live again soon after a daemon restart", () => {
    connect("ws://x/v1/live", { WS });
    last().open();
    last().close();
    for (let i = 0; i < 8; i++) {
      const n = Fake.all.length;
      vi.advanceTimersByTime(2000);
      expect(Fake.all.length).toBe(n + 1);
      last().close();
    }
  });

  it("says when a subscribe's backlog has all arrived (its reply comes after the batches)", async () => {
    const synced = vi.fn();
    const s = connect("ws://x/v1/live", { WS, onSynced: synced });
    s.on("events", () => {});
    last().open();
    last().push({ topic: "events", method: "batch", seq: 200, data: [] });
    await Promise.resolve();
    expect(synced).not.toHaveBeenCalled();
    last().reply({ seq: { events: 200 } });
    await vi.advanceTimersByTimeAsync(0);
    expect(synced).toHaveBeenCalledTimes(1);
  });

  it("does not say the backlog arrived when the connection is lost in the middle of it", async () => {
    const synced = vi.fn();
    const s = connect("ws://x/v1/live", { WS, onSynced: synced });
    s.on("events", () => {});
    last().open();
    last().push({ topic: "events", method: "batch", seq: 200, data: [] });
    last().close();
    await vi.advanceTimersByTimeAsync(0);
    expect(synced).not.toHaveBeenCalled();
  });

  it("keeps one connection when it is told to try again while a ticket is still on its way", async () => {
    const tickets: ((u: string) => void)[] = [];
    const s = connect(() => new Promise<string>((ok) => tickets.push(ok)), { WS });
    s.now();
    expect(tickets).toHaveLength(2);
    tickets.forEach((ok) => ok("ws://x/v1/live"));
    await vi.advanceTimersByTimeAsync(0);
    expect(Fake.all).toHaveLength(1);
  });

  it("counts what came after a topic's last listener left as not had", () => {
    const s = connect("ws://x/v1/live", { WS });
    const off = s.on("job/1", () => {});
    last().open();
    off();
    last().push({ topic: "job/1", seq: 3, epoch: "e1", data: 1 });
    s.on("job/1", () => {});
    expect(last().sent.pop()).toMatchObject({ params: { since: { "job/1": 0 } } });
  });

  it("asks for each topic from the daemon it last heard it from", () => {
    const s = connect("ws://x/v1/live", { WS });
    s.on("events", () => {});
    s.on("jobs", () => {});
    last().open();
    last().push({ topic: "events", seq: 7, epoch: "old", data: 1 });
    last().push({ topic: "jobs", seq: 4, epoch: "old", data: 1 });
    last().close();
    vi.advanceTimersByTime(2000);
    last().open();
    // The new daemon's events arrive, and the connection drops before what it has for jobs.
    last().push({ topic: "events", seq: 9, epoch: "new", data: 1 });
    last().close();
    vi.advanceTimersByTime(2000);
    last().open();
    expect(last().sent.map((m) => m.params)).toEqual([
      { topics: ["events"], since: { events: 9 }, epoch: "new", compact: true },
      { topics: ["jobs"], since: { jobs: 4 }, epoch: "old", compact: true },
    ]);
  });

  it("resolves and rejects typed calls", async () => {
    const s = connect("ws://x/v1/live", { WS });
    last().open();
    const p = s.call("subscribe", { topics: ["a"] });
    last().reply({ epoch: "e", seq: { a: 3 } });
    await expect(p).resolves.toEqual({ epoch: "e", seq: { a: 3 } });
    const q = s.call("ping", {});
    last().push({ id: last().sent[1].id, error: { code: -32601, message: "nope" } });
    await expect(q).rejects.toThrow("nope");
    const r = s.call("ping", {});
    last().close();
    await expect(r).rejects.toThrow("closed");
    s.close();
  });

  it("unsubscribes when the last listener leaves", () => {
    const s = connect("ws://x/v1/live", { WS });
    last().open();
    const off1 = s.on("t", () => {});
    const off2 = s.on("t", () => {});
    off1();
    expect(last().sent.filter((m) => m.method === "unsubscribe")).toHaveLength(0);
    off2();
    expect(last().sent.pop()).toMatchObject({ method: "unsubscribe", params: { topics: ["t"] } });
  });

  it("reports down after three failed opens and stops after close", () => {
    const down = vi.fn();
    const s = connect("ws://x/v1/live", { WS, onDown: down });
    for (let i = 0; i < 3; i++) {
      last().close();
      vi.advanceTimersByTime(20000);
    }
    expect(down).toHaveBeenCalledTimes(1);
    const n = Fake.all.length;
    s.close();
    vi.advanceTimersByTime(60000);
    expect(Fake.all.length).toBe(n);
  });

  it("asks a URL function for a fresh URL on every open and retries when it fails", async () => {
    let n = 0;
    const url = vi.fn(() =>
      ++n === 2 ? Promise.reject(new Error("no ticket")) : Promise.resolve(`ws://x/v1/live?ticket=t${n}`),
    );
    const s = connect(url, { WS });
    await vi.advanceTimersByTimeAsync(0);
    expect(last().url).toBe("ws://x/v1/live?ticket=t1");
    last().close();
    await vi.advanceTimersByTimeAsync(20000);
    await vi.advanceTimersByTimeAsync(20000);
    expect(url.mock.calls.length).toBeGreaterThanOrEqual(3);
    expect(Fake.all.map((f) => f.url)).toEqual(["ws://x/v1/live?ticket=t1", ...Fake.all.slice(1).map((f) => f.url)]);
    expect(Fake.all.slice(1).every((f) => f.url !== "ws://x/v1/live?ticket=t1")).toBe(true);
    const k = Fake.all.length;
    s.close();
    await vi.advanceTimersByTimeAsync(60000);
    expect(Fake.all.length).toBe(k);
  });

  it("watches a topic live only and coalesces a burst into one call", () => {
    const s = connect("ws://x/v1/live", { WS });
    last().open();
    const f = vi.fn();
    const w: { t: string; f: () => void; off?: () => void } = { t: "tend", f };
    watcher(s)(w);
    expect(last().sent.pop()).toMatchObject({ method: "subscribe", params: { topics: ["tend"], since: {} } });
    for (let i = 1; i <= 3; i++) last().push({ topic: "tend", seq: i, data: {} });
    vi.advanceTimersByTime(200);
    expect(f).toHaveBeenCalledTimes(1);
    w.off!();
    last().push({ topic: "tend", seq: 4, data: {} });
    vi.advanceTimersByTime(200);
    expect(f).toHaveBeenCalledTimes(1);
  });
});
