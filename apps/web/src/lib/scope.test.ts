import { beforeEach, describe, expect, it } from "vitest";
import { current, decisionHere, scopeAll, scoped, setCurrent, setScopeAll } from "./scope";

const mem = new Map<string, string>();
beforeEach(() => {
  mem.clear();
  globalThis.localStorage = {
    getItem: (k: string) => mem.get(k) ?? null,
    setItem: (k: string, v: string) => void mem.set(k, v),
  } as Storage;
});

describe("scope", () => {
  it("reads every project until a project is current", () => {
    expect(scoped("/v1/stats")).toBe("/v1/stats");
    setCurrent("/w/a b");
    expect(current()).toBe("/w/a b");
    expect(scoped("/v1/stats")).toBe("/v1/stats?dir=%2Fw%2Fa%20b");
    expect(scoped("/v1/usage?session=x")).toBe("/v1/usage?session=x&dir=%2Fw%2Fa%20b");
  });
  it("all projects drops the filter", () => {
    setCurrent("/w/a");
    setScopeAll(true);
    expect(scopeAll()).toBe(true);
    expect(scoped("/v1/plans")).toBe("/v1/plans");
  });
  it("a decision belongs here when its session works inside the project, or it has no session", () => {
    const ss = { s1: { dir: "/w/a/sub" }, s2: { dir: "/w/b" } };
    expect(decisionHere("/w/a", ss, "s1")).toBe(true);
    expect(decisionHere("/w/a", ss, "s2")).toBe(false);
    expect(decisionHere("/w/a", ss, "")).toBe(true);
  });
});
