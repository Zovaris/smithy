import { beforeEach, describe, expect, it, vi } from "vitest";

const moveTask = vi.hoisted(() => vi.fn(() => Promise.resolve({})));
vi.mock("./tasks", async (real) => ({ ...(await real<typeof import("./tasks")>()), moveTask }));
vi.mock("./notify", () => ({ tell: vi.fn(), fails: () => () => {} }));

import { draftOf, setDraft } from "./chatstate";
import { pref } from "./prefs";
import { started, startTask } from "./starttask";

const task = (nn: string) => ({ file: `/p/docs/${nn}-a.md`, nn, title: "Login", status: "todo", blockers: [] });

describe("starting a task", () => {
  beforeEach(() => {
    const kept = new Map<string, string>();
    vi.stubGlobal("localStorage", {
      getItem: (k: string) => kept.get(k) ?? null,
      setItem: (k: string, v: string) => void kept.set(k, v),
    });
    setDraft("home", { text: "" });
    moveTask.mockClear();
  });
  it("writes the task as the message of a new session in its project, over nothing you typed", () => {
    setDraft("home", { text: "my own words" });
    startTask(task("01"), "/p");
    startTask(task("02"), "/p");
    expect(draftOf("home").text).toBe("Do task 02, Login. It is written in docs/02-a.md\n\nmy own words");
    expect([pref("dir", ""), pref("to", "")]).toEqual(["/p", "code"]);
  });
  it("moves the card once, and only when a session was made about it", async () => {
    startTask(task("01"), "/p");
    await started("something else");
    expect(moveTask).not.toHaveBeenCalled();
    await started(draftOf("home").text);
    await started(draftOf("home").text);
    expect(moveTask.mock.calls).toEqual([["/p/docs/01-a.md", "doing"]]);
  });
});
