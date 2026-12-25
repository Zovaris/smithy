import { describe, expect, it, vi } from "vitest";
import { addText, ask, inSession, drop, push, settle, thread, type Item } from "./btw";
import type { BtwAnswer } from "../../lib/api.gen";

const ans = (id: string, answer: string): BtwAnswer => ({
  id,
  session: "s-1",
  question: "what now?",
  answer,
  model: "haiku",
});

function topic() {
  const subs = new Set<(m: { data?: unknown }) => void>();
  return {
    subs,
    push: (d: unknown) => subs.forEach((f) => f({ data: d })),
    on(_t: string, f: (m: { data?: unknown }) => void) {
      subs.add(f);
      return () => subs.delete(f);
    },
  };
}

describe("btw", () => {
  it("shows only on the session it was asked in", () => {
    expect(inSession("#/s/s-1", "s-1")).toBe(true);
    expect(inSession("#/s/s-2", "s-1")).toBe(false);
    for (const h of ["#/board", "#/plans", "#/sessions", "#/s/nope"]) expect(inSession(h, "s-1")).toBe(false);
  });

  it("takes the answer from the live topic, ignoring other questions", async () => {
    const t = topic();
    const bodies: unknown[] = [];
    const p = ask("s-1", "what now?", [], t, async (_path, body) => {
      bodies.push(body);
      setTimeout(() => (t.push(ans("other", "no")), t.push(ans("b-1", "it is testing"))), 0);
      return { id: "b-1", session: "s-1", question: "what now?" };
    });
    expect((await p).answer).toBe("it is testing");
    expect(bodies).toEqual([{ question: "what now?" }]);
    expect(t.subs.size).toBe(0);
  });

  it("says so when the answer never comes", async () => {
    vi.useFakeTimers();
    const t = topic();
    const p = ask("s-1", "q", [], t, async () => ({ id: "b-3", session: "s-1", question: "q" }));
    const said = expect(p).rejects.toThrow("did not arrive");
    await vi.advanceTimersByTimeAsync(4 * 60_000);
    await said;
    expect(t.subs.size).toBe(0);
    vi.useRealTimers();
  });

  it("keeps an answer that arrives before the reply", async () => {
    const t = topic();
    const a = await ask("s-1", "q", [], t, async () => {
      t.push(ans("b-2", "fast"));
      return { id: "b-2", session: "s-1", question: "q" };
    });
    expect(a.answer).toBe("fast");
  });

  it("sends a follow-up with the thread's earlier turns", async () => {
    const t = topic();
    let sent: unknown,
      path = "";
    await ask(
      "s 1",
      "explain that",
      [{ question: "what did we talk about?", answer: "the login bug" }],
      t,
      async (p, body) => {
        sent = body;
        path = p;
        t.push(ans("b-4", "it was a nil check"));
        return { id: "b-4", session: "s 1", question: "explain that" };
      },
    );
    expect(sent).toEqual({
      question: "explain that",
      thread: [{ question: "what did we talk about?", answer: "the login bug" }],
    });
    expect(path).toBe("/v1/sessions/s%201/btw");
  });

  it("adds the question and answer as one message", () => {
    expect(addText(ans("b", "it is testing"))).toBe("Side question: what now?\n\nAnswer (haiku): it is testing");
  });
});

describe("btw pane", () => {
  it("stacks questions newest last, keeping the recent thread", () => {
    let l: Item[] = [];
    for (let i = 1; i <= 30; i++) l = push(l, { key: i, id: "s-1", q: "q" + i });
    expect(l.length).toBe(24);
    expect(l[0].q).toBe("q7");
    expect(l[23].q).toBe("q30");
  });

  it("builds the thread from the answered pairs only", () => {
    let l = push(push(push([], { key: 1, id: "s-1", q: "a" }), { key: 2, id: "s-1", q: "b" }), {
      key: 3,
      id: "s-1",
      q: "c",
    });
    l = settle(settle(l, 1, { a: ans("x", "yes") }), 2, { err: "boom" });
    expect(thread(l)).toEqual([{ question: "a", answer: "yes" }]);
  });

  it("settles one item and drops another", () => {
    let l = push(push([], { key: 1, id: "s-1", q: "a" }), { key: 2, id: "s-1", q: "b" });
    l = settle(l, 2, { a: ans("x", "yes") });
    expect(l[1].a?.answer).toBe("yes");
    expect(l[0].a).toBeUndefined();
    expect(drop(l, 1).map((x) => x.key)).toEqual([2]);
  });
});
