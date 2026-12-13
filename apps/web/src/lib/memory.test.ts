import { afterEach, describe, expect, it, vi } from "vitest";

const calls: { path: string; init?: RequestInit }[] = [];
let reply: unknown = {};
vi.mock("./auth", () => ({
  api: async (path: string, init?: RequestInit) => {
    calls.push({ path, init });
    return { ok: true, status: 200, json: async () => reply };
  },
}));

const m = await import("./memory");

afterEach(() => {
  calls.length = 0;
  reply = {};
});

describe("memory", () => {
  it("builds the list query from the filter, leaving out what is all", () => {
    expect(m.listPath({ project: "", scope: "", q: "" })).toBe("/v1/memory");
    expect(m.listPath({ project: "p-1", scope: "project", q: "  pnpm lock " })).toBe(
      "/v1/memory?project=p-1&scope=project&q=pnpm+lock",
    );
  });
  it("treats null lists from the daemon as empty", async () => {
    reply = { memories: null, proposals: null, projects: null };
    expect(await m.loadMemory({ project: "", scope: "user", q: "" })).toEqual({
      memories: [],
      proposals: [],
      projects: [],
      pinnedOver: false,
    });
    expect(calls[0].path).toBe("/v1/memory?scope=user");
  });
  it("sends writes as JSON to the right route", async () => {
    await m.approveMemory(7);
    await m.rejectMemory(8);
    await m.editMemory(9, "Uses pnpm", "tooling");
    await m.forgetMemory(10);
    await m.importMemory("# user", "");
    await m.pinMemory(11, true);
    await m.pinMemory(11, false);
    expect(calls.map((c) => [c.init?.method, c.path])).toEqual([
      ["POST", "/v1/memory/7/approve"],
      ["POST", "/v1/memory/8/reject"],
      ["PUT", "/v1/memory/9"],
      ["DELETE", "/v1/memory/10"],
      ["POST", "/v1/memory/import"],
      ["POST", "/v1/memory/11/pin"],
      ["POST", "/v1/memory/11/unpin"],
    ]);
    expect(calls[0].init?.body).toBe("{}");
    expect(new Headers(calls[0].init?.headers).get("Content-Type")).toBe("application/json");
    expect(JSON.parse(String(calls[2].init?.body))).toEqual({ body: "Uses pnpm", tags: "tooling" });
    expect(JSON.parse(String(calls[4].init?.body))).toEqual({ markdown: "# user" });
  });
  it("surfaces the daemon's error", async () => {
    vi.resetModules();
    vi.doMock("./auth", () => ({
      api: async () => ({ ok: false, status: 400, json: async () => ({ error: "body is empty" }) }),
    }));
    const x = await import("./memory");
    await expect(x.addMemory({ scope: "user", topic_key: "", body: "", tags: "" })).rejects.toThrow("body is empty");
    vi.doUnmock("./auth");
  });
  it("formats tags, project names, ages and the header line", () => {
    expect(m.tagList("a, b  c")).toEqual(["a", "b", "c"]);
    expect(m.tagList(undefined)).toEqual([]);
    expect(m.projectName("/Users/x/Codes/skills/")).toBe("skills");
    const now = Date.parse("2026-12-01T12:00:00Z");
    expect(m.ago(undefined, now)).toBe("never");
    expect(m.ago("2026-12-01T11:59:30Z", now)).toBe("just now");
    expect(m.ago("2026-12-01T09:00:00Z", now)).toBe("3h ago");
    expect(m.ago("2026-11-28T12:00:00Z", now)).toBe("3d ago");
    expect(m.summary(0, 0, "")).toBe("No memories yet.");
    expect(m.summary(1, 2, "")).toBe("1 memory. 2 proposed by agents, waiting for you.");
    expect(m.summary(3, 0, "pnpm")).toBe('3 matches for "pnpm".');
  });
});
