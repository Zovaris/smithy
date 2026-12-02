import { describe, expect, it } from "vitest";
import { addText, ask, drop, push, settle, type Item } from "./btw";
import type { BtwAnswer } from "../../lib/api.gen";

const ans = (id: string, answer: string): BtwAnswer => ({ id, session: "s-1", question: "what now?", answer, model: "haiku" });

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
  it("takes the answer from the live topic, ignoring other questions", async () => {
    const t = topic();
    const bodies: unknown[] = [];
    const p = ask("s-1", "what now?", t, async (_path, body) => {
      bodies.push(body);
      setTimeout(() => (t.push(ans("other", "no")), t.push(ans("b-1", "it is testing"))), 0);
      return { id: "b-1", session: "s-1", question: "what now?" };
    });
    expect((await p).answer).toBe("it is testing");
    expect(bodies).toEqual([{ question: "what now?" }]);
    expect(t.subs.size).toBe(0);
  });

  it("keeps an answer that arrives before the reply", async () => {
    const t = topic();
    const a = await ask("s-1", "q", t, async () => {
      t.push(ans("b-2", "fast"));
      return { id: "b-2", session: "s-1", question: "q" };
    });
    expect(a.answer).toBe("fast");
  });

  it("waits on the reply without a socket", async () => {
    let path = "";
    const a = await ask("s 1", "q", undefined, async (p, body) => {
      path = p;
      expect(body).toEqual({ question: "q", wait: true });
      return ans("b-3", "from the reply");
    });
    expect(a.answer).toBe("from the reply");
    expect(path).toBe("/v1/sessions/s%201/btw");
  });

  it("adds the question and answer as one message", () => {
    expect(addText(ans("b", "it is testing"))).toBe("Side question: what now?\n\nAnswer (haiku): it is testing");
  });
});

describe("btw pane", () => {
  it("stacks questions newest last, keeping a few", () => {
    let l: Item[] = [];
    for (let i = 1; i <= 10; i++) l = push(l, { key: i, id: "s-1", q: "q" + i });
    expect(l.map((x) => x.q)).toEqual(["q3", "q4", "q5", "q6", "q7", "q8", "q9", "q10"]);
  });

  it("settles one item and drops another", () => {
    let l = push(push([], { key: 1, id: "s-1", q: "a" }), { key: 2, id: "s-1", q: "b" });
    l = settle(l, 2, { a: ans("x", "yes") });
    expect(l[1].a?.answer).toBe("yes");
    expect(l[0].a).toBeUndefined();
    expect(drop(l, 1).map((x) => x.key)).toEqual([2]);
  });
});
