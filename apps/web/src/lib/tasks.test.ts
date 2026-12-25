import { describe, expect, it } from "vitest";
import { latest, type TaskList, waits } from "./tasks";

const l = (dir: string, updated: string, ...st: string[]): TaskList => ({
  dir,
  project: "/p",
  name: dir,
  updated,
  tasks: st.map((status, i) => ({ file: dir + i, nn: String(i), title: "", status, blockers: [] })),
});

describe("latest", () => {
  it("opens the newest list with open work", () => {
    expect(
      latest([
        l("a", "2026-01-01T00:00:00Z", "doing"),
        l("b", "2026-03-01T00:00:00Z", "done"),
        l("c", "2026-02-01T00:00:00Z", "todo"),
      ]),
    ).toBe("c");
  });
  it("falls back to the newest list", () => {
    expect(latest([l("a", "2026-01-01T00:00:00Z", "done"), l("b", "2026-03-01T00:00:00Z")])).toBe("b");
  });
  it("is empty with no lists", () => expect(latest([])).toBe(""));
});

describe("waits", () => {
  const list = l("a", "", "done", "doing", "todo", "todo", "dropped");
  list.tasks.forEach((t, i) => ((t.nn = "0" + (i + 1)), (t.title = "T" + (i + 1))));
  const on = (...blockers: string[]) => waits(list, { ...list.tasks[2], blockers });
  it("names the task it waits for, and only those still open", () => {
    expect(on("01", "2", "05")).toBe("Waits for task 2, T2");
    expect(on("02", "04")).toBe("Waits for tasks 02 and 04");
    expect(on("02", "04", "09")).toBe("Waits for tasks 02, 04 and 09");
    expect(on("09")).toBe("Waits for task 09, which is not in this list");
  });
  it("is empty for a task that can start or already did", () => {
    expect(on()).toBe("");
    expect(on("01", "05")).toBe("");
    expect(waits(list, { ...list.tasks[1], blockers: ["04"] })).toBe("");
  });
});
